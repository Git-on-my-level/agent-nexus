package storage

import (
	"cmp"
	"context"
	"fmt"
	"testing"

	"agent-nexus-core/internal/testutil/perfguard"
)

func TestPrivateAccessIndependentScanWorkAndProgress(t *testing.T) {
	const pageSize = 256
	var baseline uint64
	for _, size := range []int{1024, 100_000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			ctx := context.Background()
			ws := scopeFixture(t)
			_, err := ws.DB().Exec(`
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO actors(id,display_name,created_at) VALUES('private-note','See thread:private','now');
INSERT INTO ref_edges(id,source_type,source_id,target_type,target_id,edge_type,created_at)
VALUES('private-edge','event','navigation-only','thread','PRIVATE','ref','now');`)
			scopeMust(t, err)
			scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
			drainPrivateAccessMatcher(t, ws, true)
			seedPrivateAccessScanScale(t, ws, size)
			scopeMust(t, ws.preparePrivateAccessScratch(ctx))
			db, capture, err := perfguard.Open(sqliteDSN(ws.Layout().DatabasePath))
			scopeMust(t, err)
			defer db.Close()
			measured := &Workspace{db: db, offline: true}
			const cursorSQL = `SELECT stage,scan_revision,input,cursor1,cursor2,
(SELECT count(*) FROM ra_private_retired_targets)+(SELECT count(*) FROM ra_private_retired_targets r
CROSS JOIN ra_private_matches m ON (m.target_kind,m.target_id)=(r.kind,r.id))
FROM ra_private_independent`
			type position struct {
				stage, revision, input int
				first, last            any
				retired                int
			}
			loadCursor := func() (p position) {
				scopeMust(t, db.QueryRow(cursorSQL).Scan(&p.stage, &p.revision, &p.input, &p.first, &p.last, &p.retired))
				return p
			}
			var maxNavigation, total uint64
			var batches int
			before := loadCursor()
			limit := 3 * (2*size/pageSize + len(privateAccessScanTables) + 20)
			for ; batches < limit; batches++ {
				capture.Start()
				done, err := measured.maintainPrivateAccessScan(ctx, pageSize)
				capture.Stop()
				scopeMust(t, err)
				scopeMust(t, capture.WorkError())
				work := capture.Work()
				total += work.VMSteps
				if before.stage == privateAccessScanSources && before.input < len(privateAccessScanTables) &&
					privateAccessScanTables[before.input].name == "ref_edges" {
					maxNavigation = max(maxNavigation, work.VMSteps)
				}
				if done {
					break
				}
				after := loadCursor()
				order := cmp.Or(cmp.Compare(after.stage, before.stage), cmp.Compare(after.revision, before.revision),
					cmp.Compare(after.input, before.input))
				switch {
				case order > 0:
				case order < 0:
					t.Fatalf("scan moved backward: %+v -> %+v", before, after)
				case after.retired < before.retired:
				default:
					switch first := after.first.(type) {
					case int64:
						last, _ := before.first.(int64)
						if before.first != nil && first <= last {
							t.Fatalf("rowid did not advance: %+v -> %+v", before, after)
						}
					case string:
						last, _ := before.first.(string)
						if first < last || first == last && fmt.Sprint(after.last) <= fmt.Sprint(before.last) {
							t.Fatalf("key did not advance: %+v -> %+v", before, after)
						}
					default:
						t.Fatalf("unexpected cursor type: %+v", after)
					}
				}
				before = after
			}
			t.Logf("rows=%d batches=%d VM=%d max navigation VM/batch=%d", size*2, batches+1, total, maxNavigation)
			if batches == limit || total > 450*uint64(size*2)+2_000_000 {
				t.Fatalf("scan exceeded bounded work: batches=%d VM=%d", batches, total)
			}
			if baseline == 0 {
				baseline = maxNavigation
			} else if maxNavigation > 2*baseline+4096 {
				t.Fatalf("unrelated navigation rows grew batch VM from %d to %d", baseline, maxNavigation)
			}
			var errCount int
			scopeMust(t, db.QueryRow(`SELECT
(SELECT count(*) FROM ra_private_closure WHERE (kind,id,owner)=('event','navigation-only','owner'))<>1
OR (SELECT count(*) FROM ra_private_closure WHERE (kind,id,owner)=('filter/actors','private-note','owner'))<>1
OR EXISTS(SELECT 1 FROM ra_private_closure WHERE id='public-000001')`).Scan(&errCount))
			if errCount != 0 {
				t.Fatal("source scan did not preserve restricted and public decisions")
			}
		})
	}
}

func seedPrivateAccessScanScale(t *testing.T, ws *Workspace, size int) {
	t.Helper()
	_, err := ws.DB().Exec(`
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
INSERT INTO actors(id,display_name,created_at)
SELECT printf('public-%06d',i),'Public note','now' FROM n;
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
INSERT INTO ref_edges(id,source_type,source_id,target_type,target_id,edge_type,created_at)
SELECT printf('ref-%06d',i),'event','navigation-only','thread',printf('public-%06d',i),'ref','now' FROM n;
`, size, size)
	scopeMust(t, err)
}

func TestPrivateAccessScanMatchesRetainedHistoryWithoutDocumentRow(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	_, err := ws.DB().Exec(`
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO document_revisions(revision_id,document_id,revision_number,artifact_id,created_at,created_by)
VALUES('orphan-revision','orphan-document',1,'missing-artifact','now','owner');`)
	scopeMust(t, err)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	_, err = ws.DB().Exec(`INSERT INTO ra_private_provenance_atoms VALUES
('document_history','orphan-document','thread:private',CAST('thread:private' AS BLOB))`)
	scopeMust(t, err)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	drainPrivateAccessMatcher(t, ws, false)
	var labels int
	scopeMust(t, ws.DB().QueryRow(`SELECT count(*) FROM ra_private_closure
WHERE kind='document' AND id='orphan-document' AND owner='owner'`).Scan(&labels))
	if labels != 1 {
		t.Fatal("document history lost the retained document's access label")
	}
}
