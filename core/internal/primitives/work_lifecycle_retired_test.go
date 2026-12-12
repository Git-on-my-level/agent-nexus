package primitives

import (
	"context"
	"slices"
	"testing"

	"agent-nexus-core/internal/storage"
)

// After the legacy ledger is dropped, lifecycle positions are maintained by
// the work_lifecycle_* replacements over the independent closure.
func TestHiddenWorkPageOnRetiredWorkspace(t *testing.T) {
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
	private, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": "Private archived"})
	if err != nil {
		t.Fatal(err)
	}
	public, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": "Public archived"})
	if err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE threads SET body_json='{"pm_actor_id":"owner"}' WHERE id=?`, private["thread_id"])
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	exec(`UPDATE ra_private_control SET mode='compare'`)
	if err := ws.PreparePrivateAccessIndependent(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	exec(`UPDATE ra_private_control SET mode='on'`)
	if _, err := storage.RetirePrivateAccessLegacyForTest(ctx, ws); err != nil {
		t.Fatal(err)
	}
	// Archive after the drop so only the replacement triggers route them.
	exec(`UPDATE cards SET archived_at='now' WHERE id IN (?,?)`, private["id"], public["id"])
	privateAccessDrain(t, ws)
	page := func(actor string) []string {
		t.Helper()
		refs, _, _, err := s.hiddenWorkPage(WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: actor}), "", 20, nil)
		if err != nil {
			t.Fatal(err)
		}
		return refs
	}
	privateRef, publicRef := "card:"+workString(private["id"]), "card:"+workString(public["id"])
	if owner := page("owner"); !slices.Contains(owner, privateRef) || !slices.Contains(owner, publicRef) {
		t.Fatalf("owner page = %v", owner)
	}
	if stranger := page("stranger"); slices.Contains(stranger, privateRef) || !slices.Contains(stranger, publicRef) {
		t.Fatalf("stranger page = %v", stranger)
	}
}
