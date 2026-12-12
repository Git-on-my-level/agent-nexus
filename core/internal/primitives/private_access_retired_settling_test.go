package primitives

import (
	"context"
	"errors"
	"slices"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
)

// settlingRead is the outcome a stranger may observe on a retired workspace
// while a scan is pending: the read is refused, or the row is hidden. It must
// never be served as public.
func settlingRead(t *testing.T, f *privateAccessSmokeFixture, actor, id string) (visible bool, refused bool) {
	t.Helper()
	ids, err := f.rows(f.reader(actor), `SELECT id FROM events WHERE id=?`, id)
	if errors.Is(err, resourceaccess.ErrPrivateAccessSettling) {
		return false, true
	}
	if err != nil {
		t.Fatalf("read %s as %s: %v", id, actor, err)
	}
	return slices.Contains(ids, id), false
}

func pendingScan(t *testing.T, ws *storage.Workspace) bool {
	t.Helper()
	var pending bool
	if err := ws.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_pending_scan)`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	return pending
}

func retiredSettlingFixture(t *testing.T, name string) (*privateAccessSmokeFixture, *storage.Workspace) {
	t.Helper()
	f := newPrivateAccessSmokeFixture(t)
	f.exec(`UPDATE ra_private_control SET mode='on'`)
	f.dropped = true
	ws := f.droppedCopy(name)
	f.ws, f.store = ws, NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	return f, ws
}

// A retired workspace has no legacy reader. While a pm_actor_id added to a
// thread queues the re-match of its older events, and while a stage-0
// rebuild has cleared the closure, a stranger must not read the private
// event as public: the read fails closed until the scan drains.
func TestRetiredPrivateAccessReadsFailClosedWhileScanPending(t *testing.T) {
	f, ws := retiredSettlingFixture(t, "settling")
	ctx := context.Background()
	owner := WithPrivateAccessIndex(ctx)

	board, err := f.store.CreateBoard(owner, "owner", map[string]any{"title": "Later private"})
	f.must(err)
	thread := board["thread_id"].(string)
	f.exec(`INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json)
VALUES('settling-event','settling-event','custom','2026-01-02T00:00:00Z','owner',?,'[]','{}')`, thread)
	privateAccessDrain(t, ws)
	if visible, refused := settlingRead(t, f, "stranger", "settling-event"); !visible || refused {
		t.Fatalf("public event before pm_actor_id: visible=%v refused=%v", visible, refused)
	}

	_, err = f.store.PatchThread(owner, "owner", thread, map[string]any{"pm_actor_id": "owner"}, nil)
	f.must(err)
	if !pendingScan(t, ws) {
		t.Fatal("pm_actor_id did not queue a re-match scan")
	}
	visible, refused := settlingRead(t, f, "stranger", "settling-event")
	if visible {
		t.Fatal("stranger read the newly private event as public while its re-match scan was pending")
	}
	if !refused {
		t.Fatal("retired unsettled read was not refused with ErrPrivateAccessSettling")
	}
	if _, err := f.store.GetEvent(f.reader("stranger"), "settling-event"); err == nil {
		t.Fatal("GetEvent served a private event while the scan was pending")
	}

	privateAccessDrain(t, ws)
	if visible, refused := settlingRead(t, f, "stranger", "settling-event"); visible || refused {
		t.Fatalf("settled stranger: visible=%v refused=%v, want hidden", visible, refused)
	}
	if visible, refused := settlingRead(t, f, "owner", "settling-event"); !visible || refused {
		t.Fatalf("settled owner: visible=%v refused=%v, want visible", visible, refused)
	}

	// A stage-0 rebuild clears the closure before reseeding it. Simulate
	// the cleared state mid-rebuild: no reader may treat it as public.
	f.exec(`UPDATE ra_private_independent SET stage=0,input_name=NULL,cursor1=NULL,cursor2=NULL,revision=revision+1,scan_revision=revision+1;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,0) ON CONFLICT(singleton) DO UPDATE SET phase=0;
DELETE FROM ra_private_closure;`)
	for _, id := range []string{"settling-event", "smoke-private"} {
		if visible, _ := settlingRead(t, f, "stranger", id); visible {
			t.Fatalf("stranger read %s as public during a stage-0 rebuild", id)
		}
	}
	privateAccessDrain(t, ws)
	for _, id := range []string{"settling-event", "smoke-private"} {
		if visible, refused := settlingRead(t, f, "stranger", id); visible || refused {
			t.Fatalf("after rebuild %s: visible=%v refused=%v, want hidden", id, visible, refused)
		}
	}
}

// An irreversible purge must not run on a retired workspace while a re-match
// pass is queued: the pass may not yet have reached a protected descendant.
func TestRetiredPrivateAccessPurgeRefusedWhileScanPending(t *testing.T) {
	f, ws := retiredSettlingFixture(t, "purge-settling")
	owner := WithPrivateAccessIndex(context.Background())
	boardID := f.privateBoard["id"].(string)
	_, err := f.store.TrashBoard(owner, "owner", boardID, "settling")
	f.must(err)
	privateAccessDrain(t, ws)
	f.exec(`INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2) ON CONFLICT DO NOTHING`)

	if err := f.store.PurgeBoard(owner, boardID); !errors.Is(err, resourceaccess.ErrPrivateAccessSettling) {
		t.Fatalf("purge with a pending scan = %v, want ErrPrivateAccessSettling", err)
	}
	var exists bool
	f.must(ws.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM boards WHERE id=?)`, boardID).Scan(&exists))
	if !exists {
		t.Fatal("refused purge deleted the board")
	}
	privateAccessDrain(t, ws)
	if err := f.store.PurgeBoard(owner, boardID); err != nil {
		t.Fatalf("purge once settled: %v", err)
	}
	var tombstones int
	f.must(ws.DB().QueryRow(`SELECT count(*) FROM ra_private_provenance_tombstones WHERE kind='card' AND id=?`, f.privateCard).Scan(&tombstones))
	if tombstones == 0 {
		t.Fatal("settled purge kept no tombstone for the board's private card")
	}
}
