package primitives

import (
	"context"
	"strings"
	"testing"

	"agent-nexus-core/internal/testutil/perfguard"
)

// Work writes run their authorization checks inside the SQLite writer. A
// reader with denied roots must not rebuild the recursive denied-ownership
// closure for every statement: it is pinned per authority epoch.
func TestWorkWritesPinDenialClosurePerEpoch(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	base := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	// Another principal's private board gives the reader denied roots.
	private, err := base.CreateBoard(ctx, "other", map[string]any{"title": "Private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = base.PatchThread(ctx, "other", workString(private["thread_id"]), map[string]any{"pm_actor_id": "other"}, nil); err != nil {
		t.Fatal(err)
	}
	board, err := base.CreateBoard(ctx, "owner", map[string]any{"title": "Loops"})
	if err != nil {
		t.Fatal(err)
	}
	db, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := NewTestStore(db, ws.Layout().ArtifactContentDir)
	scoped := WithAccessScope(ctx, AccessScope{ActorID: "owner"})
	closures := func(stmts []perfguard.Statement) int {
		n := 0
		for _, st := range stmts {
			if strings.Contains(st.SQL, "main.resource_access_tombstones WHERE owner") && strings.Contains(st.SQL, "WITH RECURSIVE") {
				n++
			}
		}
		return n
	}
	capture.Start()
	created, err := s.CreateWork(scoped, "owner", workString(board["id"]), map[string]any{"title": "Loop", "cadence": map[string]any{"every_seconds": 3600}, "blockers": []any{"Waiting on review"}})
	stmts, _, _ := capture.Stop()
	if err != nil {
		t.Fatal(err)
	}
	// Measured before pinning: 22 closures on create, 14 on patch.
	if n := closures(stmts); n > 8 {
		t.Fatalf("create rebuilt the denial closure %d times", n)
	}
	id := workString(created["id"])
	_, version, _, _, _, err := s.workMetadata(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	capture.Start()
	_, err = s.PatchWork(scoped, "owner", id, version, map[string]any{"next_action": "Review the rollout"})
	stmts, _, _ = capture.Stop()
	if err != nil {
		t.Fatal(err)
	}
	if n := closures(stmts); n > 8 {
		t.Fatalf("patch rebuilt the denial closure %d times", n)
	}
	// A private ref is still rejected inside the pinned transaction.
	_, version, _, _, _, _ = s.workMetadata(ctx, id)
	if _, err = s.PatchWork(scoped, "owner", id, version, map[string]any{"next_action": "See thread:" + workString(private["thread_id"])}); err == nil {
		t.Fatal("patch referencing a private thread was accepted")
	}
}
