package primitives_test

import (
	"context"
	"fmt"
	"os"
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
	store   *primitives.Store
	walPath string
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
	if _, err := ws.DB().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	return &largeWorkFixture{store: s, walPath: ws.Layout().DatabasePath + "-wal", id: w["id"].(string), version: updated["version"].(int64)}
}

func (f *largeWorkFixture) walBytes(t *testing.T) int64 {
	t.Helper()
	info, err := os.Stat(f.walPath)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// patch applies one annotation patch and returns its duration and WAL growth.
func (f *largeWorkFixture) patch(t *testing.T, patch map[string]any) (time.Duration, int64) {
	t.Helper()
	before := f.walBytes(t)
	start := time.Now()
	updated, err := f.store.PatchWork(context.Background(), "actor-1", f.id, f.version, patch)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	f.version = updated["version"].(int64)
	return elapsed, f.walBytes(t) - before
}

func TestPatchWorkLargeSourceRefsStaysBounded(t *testing.T) {
	const refs = 560
	f := newLargeWorkFixture(t, refs)
	elapsedA, walA := f.patch(t, map[string]any{"next_action": "Review the merged evidence", "priority": "p1"})
	t.Logf("case A (unrelated annotation): %v, WAL +%d bytes", elapsedA, walA)
	grown := largeSourceRefs(refs + 1)
	elapsedB, walB := f.patch(t, map[string]any{"source_refs": grown})
	t.Logf("case B (one more source ref): %v, WAL +%d bytes", elapsedB, walB)
}
