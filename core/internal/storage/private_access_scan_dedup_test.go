package storage

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/testutil/perfguard"
)

// A long document history is matched once per scan pass. Paging its
// revisions re-ran the whole-history matcher on every page, which made one
// document with thousands of revisions hold the writer for hours.
func TestPrivateAccessIndependentScanMatchesDocumentHistoryOnce(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t)
	const revisions = 50
	for i := 1; i <= revisions; i++ {
		revisionRefs, artifactRefs := "[]", "[]"
		switch i {
		case 40: // Late revisions carry the only private references.
			revisionRefs = `["thread:private-thread"]`
		case 45:
			artifactRefs = `["thread:private-thread"]`
		}
		independentExec(t, ws.DB(), `INSERT INTO artifacts(id,kind,created_at,created_by,content_type,content_hash,refs_json,metadata_json,content_refs_json)
VALUES(?,'doc','2026-01-01T00:00:00Z','owner','text/plain','h',?,'{}','[]')`, fmt.Sprintf("big-art-%d", i), artifactRefs)
		independentExec(t, ws.DB(), `INSERT INTO document_revisions(revision_id,document_id,revision_number,artifact_id,refs_json,created_at,created_by)
VALUES(?,'doc-big',?,?,?,'2026-01-01T00:00:00Z','owner')`, fmt.Sprintf("big-rev-%d", i), i, fmt.Sprintf("big-art-%d", i), revisionRefs)
	}
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	if err := ws.PreparePrivateAccessIndependent(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		tx, err := ws.DB().BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		done, err := scanPrivateAccessIndependent(ctx, tx, 5)
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		if i > 100000 {
			t.Fatal("scan did not finish")
		}
	}
	requireIndependentParity(t, ws)
	closure := independentRows(t, ws.DB(), independentClosureSQL)
	if !slices.Contains(closure, resourceaccess.DocumentHistoryKind+"|doc-big|owner|0") {
		t.Fatalf("history with a private reference on revision 40 is not restricted: %v", closure)
	}

	// Only the page holding the first revision emits the document.
	var firstRow, lastRow int64
	if err := ws.DB().QueryRow(`SELECT min(rowid),max(rowid) FROM document_revisions WHERE document_id='doc-big'`).Scan(&firstRow, &lastRow); err != nil {
		t.Fatal(err)
	}
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, kind := range []string{resourceaccess.DocumentHistoryKind, "document"} {
		input := privateAccessMatchInput{kind: kind, key: "document_id"}
		query := privateAccessScanInputQuery("document_revisions", input, "page.rowid>?2 AND page.rowid<=?1")
		emitted := func(low, high int64) []string {
			ids, err := privateAccessScanStrings(ctx, tx, query, high, low)
			if err != nil {
				t.Fatal(err)
			}
			return ids
		}
		if got := emitted(firstRow, lastRow); len(got) != 0 {
			t.Fatalf("%s: later revision pages re-evaluated %v", kind, got)
		}
		if got := emitted(firstRow-1, firstRow); !slices.Equal(got, []string{"doc-big"}) {
			t.Fatalf("%s: first revision page emitted %v", kind, got)
		}
		plan := explainPrivateAccessScan(t, tx, query, lastRow, firstRow)
		joined := strings.Join(plan, "\n")
		if !strings.Contains(joined, "SEARCH first USING COVERING INDEX idx_document_revisions_document_id_revision_number (document_id=?)") {
			t.Fatalf("%s: first revision is not an index seek:\n%s", kind, joined)
		}
		if strings.Contains(joined, "SCAN first") || strings.Contains(joined, "SCAN sibling") {
			t.Fatalf("%s: revision guard scans the table:\n%s", kind, joined)
		}
	}
	// The artifact half of the history is reached through its revisions.
	for _, table := range privateAccessMatchTables(false) {
		for _, input := range table.inputs {
			skipped := privateAccessScanSkipsInput(table.name, input)
			if skipped != (table.name == "artifacts" && input.kind == resourceaccess.DocumentHistoryKind) {
				t.Fatalf("scan skips %s.%s/%s: %v", table.name, input.key, input.kind, skipped)
			}
		}
	}
}

func explainPrivateAccessScan(t *testing.T, tx *sql.Tx, query string, args ...any) []string {
	t.Helper()
	rows, err := tx.Query(`EXPLAIN QUERY PLAN `+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var details []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		details = append(details, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return details
}

func TestPrivateAccessDocumentHistoryAppend(t *testing.T) {
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	// Simulate an upgrade. The fingerprint mismatch must reinstall the
	// revision trigger before the first append on an existing workspace.
	independentExec(t, ws.DB(), `DROP TRIGGER ra_private_match_document_revisions_insert;
UPDATE ra_private_independent SET matcher_fingerprint='old'`)
	if err := ws.InitializePrivateAccessIndex(context.Background()); err != nil {
		t.Fatal(err)
	}
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	db, capture, err := perfguard.Open(sqliteDSN(ws.Layout().DatabasePath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const series = `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<242) `
	independentExec(t, db, series+`INSERT INTO artifacts(id,kind,created_at,created_by,content_type,content_hash,refs_json,metadata_json,content_refs_json)
SELECT 'art-'||i,'doc','now','owner','text/plain','h','[]','{}','["thread:public-thread"]' FROM n`)
	const insert = `INSERT INTO document_revisions(revision_id,document_id,revision_number,artifact_id,refs_json,created_at,created_by) `
	measure := func(n int) uint64 {
		t.Helper()
		capture.Start()
		independentExec(t, db, insert+`VALUES('rev-'||?1,'long',?1,'art-'||?1,'[]','now','owner')`, n)
		capture.Stop()
		if err := capture.WorkError(); err != nil {
			t.Fatal(err)
		}
		return capture.Work().VMSteps
	}
	measure(1)
	short := measure(2)
	independentExec(t, db, series+insert+`SELECT 'rev-'||i,'long',i,'art-'||i,'[]','now','owner' FROM n WHERE i BETWEEN 3 AND 241`)
	long := measure(242)
	t.Logf("revision 2 vs 242: %d vs %d VM steps", short, long)
	if short == 0 || long > 2*short {
		t.Errorf("append work grew with revision count: %d -> %d", short, long)
	}

	independentExec(t, db, `INSERT INTO artifacts(id,kind,created_at,created_by,content_type,content_hash,refs_json,metadata_json,content_refs_json)
VALUES('exclusive','doc','now','owner','text/plain','h','[]','{}','["thread:private-thread"]'),
('shared','doc','now','owner','text/plain','h','[]','{}','["thread:private-thread"]')`)
	independentExec(t, db, insert+`VALUES
('r1','via-artifact',1,'exclusive','[]','now','owner'),
('r2','via-ref',1,'shared','["thread:private-thread"]','now','owner'),
('r3','other',1,'shared','[]','now','owner'),
('r4','direct',1,'a4','["thread:private-thread"]','now','owner'),
('r5','direct',2,'a5','["thread:private-thread"]','now','owner'),
('r6','direct',3,'a6','[]','now','owner')`)
	want := []string{"document_history|direct|owner|0", "document_history|via-artifact|owner|0", "document_history|via-ref|owner|0"}
	if got := independentRows(t, db, independentClosureSQL+` WHERE kind='document_history'`); !slices.Equal(got, want) {
		t.Fatalf("synchronous history: %v, want %v", got, want)
	}
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	requireIndependentParity(t, ws)
	before := independentRows(t, db, independentClosureSQL)
	// Recompute from canonical rows, including both documents that now
	// share an artifact, and compare every ownership label.
	independentExec(t, db, `UPDATE ra_private_independent SET stage=0,input_name=NULL,cursor1=NULL,cursor2=NULL;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,0)`)
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	if after := independentRows(t, db, independentClosureSQL); !slices.Equal(before, after) {
		t.Fatalf("append closure differs from independent scan: %v vs %v", before, after)
	}
}
