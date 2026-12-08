package storage

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/testutil/perfguard"
)

func legacyPrivateAccessAtomsInsert(table string, hasPM bool) string {
	return `INSERT INTO ` + table + `
SELECT e.source_kind,e.source_id,e.target_ref,` + resourceaccess.StoredAtomBodySQL("e.target_ref", "e.ref_external", true) + `
FROM resource_access_edges e WHERE e.rowid BETWEEN ? AND ? AND (` + legacyPrivateAccessUnrebuildable(hasPM) + `)
ON CONFLICT DO NOTHING`
}

func provenanceExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), query, args...)
	scopeMust(t, err)
}

func privateAccessProvenanceFixture(t *testing.T, hasPM bool) (*sql.DB, *perfguard.Capture) {
	t.Helper()
	db, capture, err := perfguard.Open(filepath.Join(t.TempDir(), "provenance.sqlite"))
	scopeMust(t, err)
	t.Cleanup(func() { scopeMust(t, db.Close()) })
	provenanceExec(t, db, `
CREATE TABLE resource_access_edges(
 edge_id INTEGER PRIMARY KEY,source_kind TEXT NOT NULL,source_id TEXT NOT NULL,
 target_ref TEXT NOT NULL COLLATE NOCASE,ref_external INTEGER NOT NULL DEFAULT 0,
 UNIQUE(source_kind,source_id,target_ref)
);
CREATE TABLE resource_access_atom_bodies(atom_key BLOB PRIMARY KEY,body BLOB NOT NULL) WITHOUT ROWID;
CREATE TABLE resource_access_admission_keys(
 key_id INTEGER PRIMARY KEY,origin,origin_id,kind,id,ref,navigation,atom,published,
 UNIQUE(origin,origin_id,kind,id,ref,navigation,atom,published)
);
CREATE TABLE resource_access_tombstones(kind,id,ref,owner);
CREATE TABLE series_points(series,labels,ts,state,PRIMARY KEY(series,labels,ts));
CREATE TABLE series_daily(series,labels,day,last_state,PRIMARY KEY(series,labels,day));
CREATE TABLE series_live_daily(series,labels,day,last_state,PRIMARY KEY(series,labels,day));
CREATE TABLE expected_atoms(
 source_kind TEXT NOT NULL,source_id TEXT NOT NULL,stored_ref TEXT NOT NULL COLLATE NOCASE,atom BLOB NOT NULL,
 PRIMARY KEY(source_kind,source_id,stored_ref)
) WITHOUT ROWID;`)
	provenanceExec(t, db, privateAccessProvenanceSchema)
	provenanceExec(t, db, `INSERT INTO ra_private_migration(version) VALUES(166)`)
	sources := append(append([]resourceaccess.OwnershipSource{}, resourceaccess.OwnershipSources...), resourceaccess.FilterOwnershipSources()...)
	for _, source := range sources {
		columns := append([]string{source.ID + " TEXT PRIMARY KEY"}, source.Columns...)
		switch source.Kind {
		case "document_revision", "card_revision":
			columns = append(columns, "document_id TEXT")
		case "event":
			columns = append(columns, "type TEXT")
		}
		provenanceExec(t, db, "CREATE TABLE "+source.Table+"("+strings.Join(columns, ",")+")")
	}
	provenanceExec(t, db, `
CREATE INDEX doc_revision_document ON document_revisions(document_id,revision_id);
CREATE INDEX doc_revision_artifact ON document_revisions(artifact_id);
CREATE INDEX card_revision_artifact ON card_revisions(artifact_id);`)
	if hasPM {
		provenanceExec(t, db, `CREATE TABLE pm_records(kind,id,PRIMARY KEY(kind,id)); CREATE INDEX pm_by_id ON pm_records(id)`)
	}
	return db, capture
}

func provenanceBatchForTest(t *testing.T, db *sql.DB, limit int) bool {
	t.Helper()
	return provenanceCachedBatchForTest(t, db, limit, &privateAccessProvenanceCache{})
}

func provenanceCachedBatchForTest(t *testing.T, db *sql.DB, limit int, cache *privateAccessProvenanceCache) bool {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	scopeMust(t, err)
	defer tx.Rollback()
	done, err := privateAccessProvenanceBatch(ctx, tx, limit, cache)
	scopeMust(t, err)
	scopeMust(t, tx.Commit())
	return done
}

func provenanceAtoms(t *testing.T, db *sql.DB, table string) [][4]string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), `SELECT source_kind,source_id,stored_ref,atom FROM `+table+
		` ORDER BY source_kind,source_id,stored_ref COLLATE BINARY`)
	scopeMust(t, err)
	defer rows.Close()
	var atoms [][4]string
	for rows.Next() {
		var row [4]string
		scopeMust(t, rows.Scan(&row[0], &row[1], &row[2], &row[3]))
		atoms = append(atoms, row)
	}
	scopeMust(t, rows.Err())
	return atoms
}

func TestPrivateAccessProvenanceLegacyEquivalence(t *testing.T) {
	for _, hasPM := range []bool{false, true} {
		t.Run(fmt.Sprintf("pm=%t", hasPM), func(t *testing.T) {
			t.Setenv("ANX_STORAGE_COMPRESSION", "on")
			db, _ := privateAccessProvenanceFixture(t, hasPM)
			long := "card:" + strings.Repeat("legacy-note/", 60)
			packed := "card:" + strings.Repeat("packed-note/", 60)
			inlineSentinel := resourceaccess.AtomBodyPrefix + strings.Repeat("a", 64)
			provenanceExec(t, db, `
INSERT INTO artifacts(id,refs_json,metadata_json,content_refs_json,trash_reason) VALUES
 ('live',json_array('DoC:MiXeD','document:mixed',?,?,CAST(x'66006f' AS TEXT)),'["current-meta"]','["still-indexed"]','[1,2]'),
 ('history-only','["exclusive"]',NULL,NULL,NULL),
 ('shared','["shared-atom"]',NULL,NULL,NULL),
 ('card-backed','["card-backed-atom"]',NULL,NULL,NULL);
INSERT INTO document_revisions(revision_id,document_id,artifact_id,refs_json) VALUES
 ('rev-01','doc','history-only','["revision-atom"]'),('rev-02','doc','shared','[]'),
 ('rev-03','doc','card-backed','[]'),('rev-04','another-doc','shared','[]');
INSERT INTO card_revisions(revision_id,artifact_id) VALUES('current-revision','card-backed');
INSERT INTO events(id,type,payload_json) VALUES('known-event','run_recorded','{"subject_ref":"card:loop-card"}');
INSERT INTO cards(id) VALUES('loop-card');
INSERT INTO brief_initiatives(plan_provenance_id,plan_provenance_json) VALUES('plan','["live-progress"]');
INSERT INTO series_daily VALUES('retained','[]',9,'["daily-atom"]');
INSERT INTO series_live_daily VALUES('retained','[]',9,'["live-daily-atom"]');`, long, packed)
			if hasPM {
				provenanceExec(t, db, `INSERT INTO pm_records VALUES('task','current-pm'),('plan','current-pm')`)
			}
			provenanceExec(t, db, `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<9)
INSERT INTO series_points SELECT 'retained','[]',i,json_array('sample-'||i) FROM n;
WITH RECURSIVE n(i) AS (VALUES(5) UNION ALL SELECT i+1 FROM n WHERE i<9)
INSERT INTO document_revisions(revision_id,document_id,artifact_id,refs_json)
SELECT 'rev-0'||i,'doc','missing-artifact',json_array('rev-atom-'||i) FROM n;
INSERT INTO document_revisions(revision_id,document_id,refs_json) VALUES ('rev-10','doc','["ninth-revision"]');`)
			provenanceExec(t, db, `INSERT INTO resource_access_atom_bodies VALUES(unhex(?),CAST(? AS BLOB)),(unhex(?),anx_storage_pack_atom(CAST(? AS BLOB)))`,
				resourceaccess.AtomKey(long), long, resourceaccess.AtomKey(packed), packed)
			provenanceExec(t, db, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref,ref_external) VALUES
 ('artifact','live','old-card-revision-prose',0),
 ('artifact','live','DOCUMENT:MiXeD',0),('artifact','live','current-meta',0),
 ('artifact','live','still-indexed',0),('artifact','live','[1,2]',0),('artifact','live',CAST(x'66006f' AS TEXT),0),
 ('artifact','live',?,1),('artifact','live',?,1),('artifact','gone',?,1),('artifact','gone',?,1),('artifact','gone',?,0),
 ('document_history','doc','exclusive',0),('document_history','doc','shared-atom',0),
 ('document_history','doc','card-backed-atom',0),('document_history','doc','revision-atom',0),
 ('document_history','doc','ninth-revision',0),('document_revision','rev-01','legacy-revision-ref',0),
 ('card_revision','current-revision','old-revision-ref',0),('card_revision','gone','removed-revision-ref',0),
 ('series','["retained","[]"]','sample-1',0),('series','["retained","[]"]','sample-9',0),
 ('series','["retained","[]"]','daily-atom',0),('series','["retained","[]"]','live-daily-atom',0),
 ('series','["retained","[]"]','pruned-state',0),('series','["gone","[]"]','pruned-stream',0),
 ('pm','current-pm','pm-body',0),('pm','missing-pm','pruned-pm-body',0),
 ('brief_progress','plan','live-progress',0),('brief_progress','plan','old-progress',0),
 ('brief_loop','loop-facts/loop-card','event:known-event',0),
 ('brief_loop','loop-facts/another-card','event:known-event',0),
 ('brief_loop','loop-facts/loop-card','event:removed-event',0),
 ('event','known-event','irrelevant-to-existence',0),('event','gone','retained-event',0),
 ('unknown-kind','sourceless',CAST(x'66006f' AS TEXT),0)`,
				resourceaccess.AtomBodyPrefix+resourceaccess.AtomKey(long), resourceaccess.AtomBodyPrefix+resourceaccess.AtomKey(packed),
				resourceaccess.AtomBodyPrefix+resourceaccess.AtomKey(long),
				resourceaccess.AtomBodyPrefix+resourceaccess.AtomKey(packed), inlineSentinel)
			// Exercise an actual upgrade with the old predicate already committed
			// through rowid 4, including an artifact spanning the boundary.
			provenanceExec(t, db, legacyPrivateAccessAtomsInsert("expected_atoms", hasPM), 1, 10000)
			provenanceExec(t, db, legacyPrivateAccessAtomsInsert("ra_private_provenance_atoms", hasPM), 1, 4)
			provenanceExec(t, db, `UPDATE ra_private_migration SET cursor=4`)
			var cache privateAccessProvenanceCache
			for pages := 0; !provenanceCachedBatchForTest(t, db, 3, &cache); pages++ {
				if pages >= 20 {
					t.Fatal("provenance did not advance across the phase boundaries")
				}
			}
			if got, want := provenanceAtoms(t, db, "ra_private_provenance_atoms"), provenanceAtoms(t, db, "expected_atoms"); !reflect.DeepEqual(got, want) {
				t.Fatalf("resumed provenance differs from the old predicate\ngot  %q\nwant %q", got, want)
			}
		})
	}
}

func TestPrivateAccessProvenanceRandomizedEquivalence(t *testing.T) {
	db, _ := privateAccessProvenanceFixture(t, true)
	rng := rand.New(rand.NewSource(166))
	const sourceCount = 20
	for i := range sourceCount {
		id := fmt.Sprint(i)
		provenanceExec(t, db, `INSERT INTO artifacts(id,refs_json) VALUES(?,json_array('Doc:Alpha-'||?,'card:live-'||?,'same'))`, id, id, id)
		provenanceExec(t, db, `INSERT INTO series_points VALUES(?,'[]',1,json_array('tail-'||?))`, id, id)
		provenanceExec(t, db, `INSERT INTO document_revisions(revision_id,document_id,artifact_id,refs_json)
VALUES(?,?,?,json_array('tail-'||?))`, id, id, id, id)
		if i%2 == 0 {
			provenanceExec(t, db, `INSERT INTO events(id) VALUES(?); INSERT INTO pm_records VALUES('task',?)`, id, id)
		}
	}
	kinds := []string{"artifact", "series", "document_history", "card_revision", "event", "pm", "unknown"}
	for edge := 1; edge <= 3500; edge++ {
		kind, id := kinds[rng.Intn(len(kinds))], fmt.Sprint(rng.Intn(sourceCount+3))
		refs := []string{"DOCUMENT:ALPHA-" + id, "card:live-" + id, "same", "tail-" + id, fmt.Sprint(edge)}
		body := refs[rng.Intn(len(refs))]
		external := rng.Intn(5) == 0
		if external {
			key := resourceaccess.AtomKey(body)
			provenanceExec(t, db, `INSERT OR IGNORE INTO resource_access_atom_bodies VALUES(unhex(?),CAST(? AS BLOB))`, key, body)
			body = resourceaccess.AtomBodyPrefix + key
		}
		if kind == "series" {
			id = fmt.Sprintf(`[%q,"[]"]`, id)
		}
		provenanceExec(t, db, `INSERT INTO resource_access_edges VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING`, edge*3, kind, id, body, external)
	}
	provenanceExec(t, db, `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<384)
INSERT INTO resource_access_edges(edge_id,source_kind,source_id,target_ref)
SELECT 11000+i,'artifact','wide-random','wide-atom-'||i FROM n;
INSERT INTO artifacts(id,refs_json)
SELECT 'wide-random',json_group_array(target_ref) FROM resource_access_edges
 WHERE source_id='wide-random' AND edge_id%7<>0;`)
	provenanceExec(t, db, legacyPrivateAccessAtomsInsert("expected_atoms", true), 1, 12000)
	var cache privateAccessProvenanceCache
	for !provenanceCachedBatchForTest(t, db, rng.Intn(90)+1, &cache) {
	}
	got, want := provenanceAtoms(t, db, "ra_private_provenance_atoms"), provenanceAtoms(t, db, "expected_atoms")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("randomized provenance differs from the old predicate (got %d atoms, want %d)", len(got), len(want))
	}
}

func TestPrivateAccessProvenanceRefreshesSourceAcrossPages(t *testing.T) {
	db, _ := privateAccessProvenanceFixture(t, false)
	provenanceExec(t, db, `INSERT INTO artifacts(id,refs_json) VALUES('artifact','["first","second"]');
INSERT INTO resource_access_edges(edge_id,source_kind,source_id,target_ref) VALUES
 (1,'artifact','artifact','first'),(3,'artifact','artifact','second'),(5,'artifact','artifact','third');`)
	var cache privateAccessProvenanceCache
	provenanceCachedBatchForTest(t, db, 1, &cache)
	// The next page must see the changed input even though it belongs to
	// the same source, and it must resume after the previously processed row.
	provenanceExec(t, db, `UPDATE artifacts SET refs_json='["third"]' WHERE id='artifact'`)
	provenanceCachedBatchForTest(t, db, 2, &cache)
	want := [][4]string{{"artifact", "artifact", "second", "second"}}
	if got := provenanceAtoms(t, db, "ra_private_provenance_atoms"); !reflect.DeepEqual(got, want) {
		t.Fatalf("provenance after source change = %q, want %q", got, want)
	}
}

func TestPrivateAccessProvenanceFanoutWork(t *testing.T) {
	db, capture := privateAccessProvenanceFixture(t, false)
	provenanceExec(t, db, `
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<20000)
INSERT INTO resource_access_edges(edge_id,source_kind,source_id,target_ref)
SELECT i,'artifact','wide','atom-'||i FROM n;
INSERT INTO artifacts(id,refs_json)
SELECT 'wide',json_group_array(target_ref) FROM resource_access_edges WHERE edge_id%13<>0;`)
	measure := func(limit int) uint64 {
		provenanceExec(t, db, `UPDATE ra_private_migration SET cursor=NULL`)
		capture.Start()
		if provenanceBatchForTest(t, db, limit) {
			t.Fatal("finished after a single edge page")
		}
		capture.Stop()
		scopeMust(t, capture.WorkError())
		return capture.Work().VMSteps
	}
	one, page := measure(1), measure(privateAccessChunk)
	t.Logf("20k-edge source: %d VM steps for one edge, %d for %d edges", one, page, privateAccessChunk)
	// Growing the page may add edge lookups and inserts. It must not rerun
	// any of the 18k+ canonical atom key calculations for the same source.
	if page > 25_000 || page > one+15_000 {
		t.Fatalf("phase-zero work grew with the product of page size and source fanout: one=%d page=%d", one, page)
	}

	// Use the same 20k-edge source alongside 180k edges from other source
	// families, both present and missing. The fixed offline ceiling makes
	// the measured step budget independent of machine and filesystem speed.
	provenanceExec(t, db, `
WITH RECURSIVE n(i) AS (VALUES(20001) UNION ALL SELECT i+1 FROM n WHERE i<200000)
INSERT INTO resource_access_edges(edge_id,source_kind,source_id,target_ref)
SELECT i,CASE (i/400)%5 WHEN 0 THEN 'artifact' WHEN 1 THEN 'series' WHEN 2 THEN 'document_history'
 WHEN 3 THEN 'card_revision' ELSE 'event' END,
 CASE WHEN (i/400)%5=1 THEN json_array(CAST(i/400 AS TEXT),'[]') ELSE CAST(i/400 AS TEXT) END,
 'atom-'||i FROM n;
INSERT INTO artifacts(id,refs_json)
SELECT source_id,json_group_array(target_ref) FROM resource_access_edges
 WHERE source_kind='artifact' AND source_id<>'wide' AND edge_id%13<>0 GROUP BY source_id;
INSERT INTO series_points
SELECT json_extract(source_id,'$[0]'),'[]',1,json_group_array(target_ref) FROM resource_access_edges
 WHERE source_kind='series' AND edge_id%13<>0 GROUP BY source_id;
INSERT INTO document_revisions(document_id,revision_id,refs_json)
SELECT source_id,'revision-'||source_id,json_group_array(target_ref) FROM resource_access_edges
 WHERE source_kind='document_history' AND edge_id%13<>0 GROUP BY source_id;
INSERT INTO card_revisions(revision_id) SELECT DISTINCT source_id FROM resource_access_edges WHERE source_kind='card_revision';
INSERT INTO events(id) SELECT DISTINCT source_id FROM resource_access_edges WHERE source_kind='event' AND CAST(source_id AS INTEGER)%2=0;
DELETE FROM ra_private_provenance_atoms;
UPDATE ra_private_migration SET cursor=NULL;`)
	capture.Start()
	var cache privateAccessProvenanceCache
	for pages := 0; !provenanceCachedBatchForTest(t, db, 2048, &cache); pages++ {
		if pages > 110 {
			t.Fatal("200k-edge provenance did not finish within the page budget")
		}
	}
	capture.Stop()
	scopeMust(t, capture.WorkError())
	steps := capture.Work().VMSteps
	t.Logf("200k-edge provenance: %d VM steps", steps)
	if steps > 20_000_000 {
		t.Fatalf("200k-edge provenance used %d VM steps, budget 20M", steps)
	}
	var retained int
	scopeMust(t, db.QueryRowContext(context.Background(), `SELECT count(*) FROM ra_private_provenance_atoms`).Scan(&retained))
	if retained < 10_000 {
		t.Fatalf("wide fixture unexpectedly retained just %d atoms", retained)
	}
}

func TestPrivateAccessProvenanceWakeupsAndTombstonesUseKeyRange(t *testing.T) {
	db, capture := privateAccessProvenanceFixture(t, false)
	// Put most historical wakeups outside the requested key range.
	provenanceExec(t, db, `
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<10000)
INSERT INTO resource_access_admission_keys
 SELECT i*3,CASE WHEN i=2 THEN 'identity' ELSE 'historical_wakeup' END,
        'origin-'||i,'wakeup','wakeup-'||i,'ref-'||i,0,x'00',0 FROM n;
INSERT INTO resource_access_tombstones(rowid,kind,id,ref,owner) VALUES
 (3,'card','card-1','ref-1','owner'),(30000,'card','card-2','ref-2','owner');
DELETE FROM ra_private_provenance_wakeups;
DELETE FROM ra_private_provenance_tombstones;
UPDATE ra_private_migration SET phase=1,cursor=NULL;`)
	for _, page := range []struct {
		phase, count int
		table        string
	}{
		{1, 15, "ra_private_provenance_wakeups"},
		{2, 1, "ra_private_provenance_tombstones"},
	} {
		provenanceExec(t, db, `UPDATE ra_private_migration SET phase=?,cursor=NULL`, page.phase)
		limit := 16
		if page.phase == 2 {
			limit = 1
		}
		capture.Start()
		provenanceBatchForTest(t, db, limit)
		capture.Stop()
		scopeMust(t, capture.WorkError())
		if steps := capture.Work().VMSteps; steps > 2000 {
			t.Fatalf("phase %d scanned beyond its key range: %d VM steps", page.phase, steps)
		}
		var rows int
		scopeMust(t, db.QueryRowContext(context.Background(), `SELECT count(*) FROM `+page.table).Scan(&rows))
		if rows != page.count {
			t.Fatalf("phase %d copied %d rows, want %d", page.phase, rows, page.count)
		}
	}
}
