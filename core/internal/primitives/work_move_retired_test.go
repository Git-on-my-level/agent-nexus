package primitives

import (
	"context"
	"testing"

	"agent-nexus-core/internal/storage"
)

// A move's response is read inside the write transaction (and inside the
// replay receipt's transaction for keyed requests). On a workspace whose
// legacy ledger is retired, that summary read must prove the private reader
// in the transaction's own snapshot instead of compiling the legacy SQL,
// which names tables the retirement dropped (SQLITE_ERROR "no such table").
func TestMoveWorkOnRetiredWorkspace(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := ws.DB().Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	create := func(title string) map[string]any {
		t.Helper()
		card, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": title})
		if err != nil {
			t.Fatal(err)
		}
		return card
	}
	goal, parent, child := create("Stale goal"), create("Parent"), create("Child")
	private := create("Private")
	exec(`UPDATE threads SET body_json='{"pm_actor_id":"owner"}' WHERE id=?`, private["thread_id"])
	if _, err = s.MoveWork(ctx, "owner", workString(goal["id"]), MoveWorkInput{Root: true, Reason: "Outcome"}); err != nil {
		t.Fatal(err)
	}
	if err = ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	exec(`UPDATE ra_private_control SET mode='compare'`)
	if err = ws.PreparePrivateAccessIndependent(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	exec(`UPDATE ra_private_control SET mode='on'`)
	if _, err = storage.RetirePrivateAccessLegacyForTest(ctx, ws); err != nil {
		t.Fatal(err)
	}

	agent := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "agent"})
	// The CLI always sends a request key, so the move runs inside the replay
	// receipt's write transaction as well as its own.
	replay, err := s.ExecuteWithReplay(agent, "work.move:"+workString(goal["id"]), "agent", "retire-once", "hash", 200, func(ctx context.Context) (map[string]any, error) {
		return s.MoveWork(ctx, "agent", workString(goal["id"]), MoveWorkInput{Unsorted: true, Reason: "Approved demotion"})
	})
	if err != nil {
		t.Fatalf("retire to Unsorted on a retired workspace: %v", err)
	}
	work := replay.Response["work"].(map[string]any)
	if work["is_initiative"] == true || work["needs_home"] != true || replay.Response["initiative_budget"] == nil {
		t.Fatalf("retire response = %v", replay.Response)
	}
	if _, err = s.MoveWork(agent, "agent", workString(child["id"]), MoveWorkInput{Under: workString(parent["id"])}); err != nil {
		t.Fatalf("move under a parent on a retired workspace: %v", err)
	}
	if _, err = s.GroupWork(agent, "agent", workString(parent["id"]), workString(goal["id"]), ""); err != nil {
		t.Fatalf("group on a retired workspace: %v", err)
	}
}
