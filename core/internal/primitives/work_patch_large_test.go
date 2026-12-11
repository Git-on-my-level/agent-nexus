package primitives_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

// largeSourceRefs builds source_refs shaped like a long-lived external work
// item: many evidence entries, each with aliases and a long title.
func largeSourceRefs(n int) []any {
	refs := make([]any, 0, n)
	for i := range n {
		aliases := make([]any, 0, 8)
		for j := range 8 {
			aliases = append(aliases, fmt.Sprintf("org/repo-%d#%d-alias-%d", i%17, i, j))
		}
		refs = append(refs, map[string]any{
			"authority": "github", "connection_id": "conn-1", "native_id": fmt.Sprintf("org/repo-%d#%d", i%17, i),
			"url":        fmt.Sprintf("https://github.com/org/repo-%d/pull/%d", i%17, i),
			"identifier": fmt.Sprintf("REPO-%d", i), "status": "merged", "observed_at": "2026-12-01T10:00:00Z",
			"title":   strings.Repeat(fmt.Sprintf("evidence %d ", i), 90),
			"aliases": aliases,
		})
	}
	return refs
}

type largeWorkFixture struct {
	db      *sql.DB
	store   *primitives.Store
	id      string
	version int64
}

func newLargeWorkFixture(t *testing.T, refs int) *largeWorkFixture {
	t.Helper()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	s := primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	b, err := s.CreateBoard(ctx, "actor-1", map[string]any{"title": "Portfolio"})
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.CreateWork(ctx, "actor-1", b["id"].(string), map[string]any{"title": "Large evidence"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.PatchWork(ctx, "actor-1", w["id"].(string), w["version"].(int64), map[string]any{"source_refs": largeSourceRefs(refs)})
	if err != nil {
		t.Fatal(err)
	}
	return &largeWorkFixture{db: ws.DB(), store: s, id: w["id"].(string), version: updated["version"].(int64)}
}

// walBytes reports the WAL bytes written since the last reset. Frames are
// counted from a passive checkpoint, so an automatic checkpoint during the
// write cannot hide them the way it rewinds the file.
func (f *largeWorkFixture) walBytes(t *testing.T) int64 {
	t.Helper()
	var busy, frames, done, pageSize int64
	if err := f.db.QueryRow(`PRAGMA wal_checkpoint(PASSIVE)`).Scan(&busy, &frames, &done); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`PRAGMA page_size`).Scan(&pageSize); err != nil {
		t.Fatal(err)
	}
	return frames * (pageSize + 24)
}

func (f *largeWorkFixture) resetWAL(t *testing.T) {
	t.Helper()
	if _, err := f.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
}

// patch applies one annotation patch and returns its duration and WAL growth.
func (f *largeWorkFixture) patch(t *testing.T, patch map[string]any) (time.Duration, int64) {
	t.Helper()
	f.resetWAL(t)
	start := time.Now()
	updated, err := f.store.PatchWork(context.Background(), "actor-1", f.id, f.version, patch)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	f.version = updated["version"].(int64)
	return elapsed, f.walBytes(t)
}

// A card with hundreds of source refs must take a bounded, local write for
// every annotation patch. Positional evidence slots used to rewrite every
// evidence record, lookup key and authorization contribution when one entry
// was inserted ahead of others (and unchanged long atoms lost their edges on
// any evidence update), holding the writer for most of an hour in production.
func TestPatchWorkLargeSourceRefsStaysBounded(t *testing.T) {
	const refs = 560
	f := newLargeWorkFixture(t, refs)
	base := largeSourceRefs(refs)
	prepended := append([]any{map[string]any{"authority": "github", "connection_id": "conn-1", "native_id": "org/new#1", "url": "https://github.com/org/new/pull/1"}}, base...)
	slots := f.evidenceIDs(t)
	for _, tc := range []struct {
		name  string
		patch map[string]any
	}{
		{"case A unrelated annotations", map[string]any{"next_action": "Review the merged evidence", "priority": "p1", "due_at": "2027-01-15T00:00:00Z"}},
		{"case B append one source ref", map[string]any{"source_refs": largeSourceRefs(refs + 1)}},
		{"case B prepend one source ref", map[string]any{"source_refs": prepended}},
		{"remove the first source ref", map[string]any{"source_refs": base[1:]}},
	} {
		edgesBefore, keysBefore := f.maxID(t, "resource_access_edges", "rowid"), f.maxID(t, "work_evidence_index", "id")
		elapsed, wal := f.patch(t, tc.patch)
		edges, keys := f.maxID(t, "resource_access_edges", "rowid")-edgesBefore, f.maxID(t, "work_evidence_index", "id")-keysBefore
		t.Logf("%s: %v, WAL %d bytes, %d new edge rows, %d new lookup keys", tc.name, elapsed, wal, edges, keys)
		// One entry has about a dozen lookup keys, and the event and new
		// atoms a few hundred edges. Rewriting the list would add thousands.
		if keys > 50 || edges > 1500 {
			t.Errorf("%s rewrote unchanged evidence: %d lookup keys, %d edges", tc.name, keys, edges)
		}
		// The row (about 1 MB with the source_refs list stored once), its
		// event and the new atoms' index pages; a cascade writes hundreds of MB.
		if wal > 32<<20 {
			t.Errorf("%s appended %d WAL bytes", tc.name, wal)
		}
		if elapsed > 10*time.Second {
			t.Errorf("%s took %v", tc.name, elapsed)
		}
		// While the retained evidence refs equal source_refs they are stored
		// once (a removal legitimately retains the removed identity).
		if tc.name != "remove the first source ref" {
			if got := f.rowCount(t, `SELECT length(metadata_json)-length(json_extract(metadata_json,'$.source_refs')) FROM work_metadata WHERE card_id=?`); got > 64<<10 {
				t.Fatalf("%s: metadata stores %d bytes besides source_refs: the retained evidence refs are duplicated", tc.name, got)
			}
		}
	}
	after := f.evidenceIDs(t)
	for slot, id := range slots {
		if slot == largeSlot(base[0]) {
			continue // removed by the last patch
		}
		if after[slot] != id {
			t.Fatalf("evidence record %s changed id %d -> %d", slot, id, after[slot])
		}
	}
	// Stable evidence identities keep their records across reorders.
	if n := f.rowCount(t, `SELECT count(*) FROM work_evidence_records WHERE card_id=? AND slot GLOB 'refs:*'`); n != 0 {
		t.Fatalf("%d source_refs records still use positional slots", n)
	}
	if n := f.rowCount(t, `SELECT count(*) FROM work_evidence_records WHERE card_id=? AND slot GLOB 'ref:*'`); n != refs-1 {
		t.Fatalf("identity records = %d, want %d", n, refs-1)
	}
}

func (f *largeWorkFixture) rowCount(t *testing.T, query string) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(query, f.id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *largeWorkFixture) maxID(t *testing.T, table, column string) int64 {
	t.Helper()
	var n sql.NullInt64
	if err := f.db.QueryRow(`SELECT max(` + column + `) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n.Int64
}

func (f *largeWorkFixture) evidenceIDs(t *testing.T) map[string]int64 {
	t.Helper()
	rows, err := f.db.Query(`SELECT slot,id FROM work_evidence_records WHERE card_id=?`, f.id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var slot string
		var id int64
		if err := rows.Scan(&slot, &id); err != nil {
			t.Fatal(err)
		}
		out[slot] = id
	}
	return out
}

func largeSlot(entry any) string {
	m := entry.(map[string]any)
	return fmt.Sprintf(`ref:["%s","%s","%s"]`, m["authority"], m["connection_id"], m["native_id"])
}

// An evidence update that keeps a long atom (over 256 bytes, stored as a body
// sentinel) must keep that atom's edge instead of deleting what it re-proposed.
func TestEvidenceUpdateKeepsLongAtomEdges(t *testing.T) {
	f := newLargeWorkFixture(t, 3)
	edges := func() (int, int) {
		var n, external int
		if err := f.db.QueryRow(`SELECT count(*),COALESCE(sum(ref_external),0) FROM resource_access_edges WHERE source_kind='work_evidence_record'
 AND source_id IN (SELECT id FROM work_evidence_records WHERE card_id=?)`, f.id).Scan(&n, &external); err != nil {
			t.Fatal(err)
		}
		return n, external
	}
	before, external := edges()
	if external == 0 {
		t.Fatal("fixture has no externalized long atoms")
	}
	observed := largeSourceRefs(3)
	for _, entry := range observed {
		entry.(map[string]any)["observed_at"] = "2026-12-02T08:00:00Z"
	}
	f.patch(t, map[string]any{"source_refs": observed})
	if after, afterExternal := edges(); after != before || afterExternal != external {
		t.Fatalf("evidence edges %d (%d long) -> %d (%d long)", before, external, after, afterExternal)
	}
}
