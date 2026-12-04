package primitives

import (
	"context"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
)

func TestPrivateAccessSeedCursorDoesNotProveEqualVertex(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `
INSERT INTO events(id,handle,type,ts,actor_id) VALUES
('a','a','custom','2026-01-01T00:00:00Z','owner'),
('b','b','custom','2026-01-01T00:00:00Z','owner'),
('c','c','custom','2026-01-01T00:00:00Z','owner');
INSERT INTO resource_access_admission_owners VALUES
(2,'event','a',0,'owner',1),(2,'event','b',0,'owner',1),
(2,'event','b',0,'second-owner',1),(2,'event','c',0,'owner',1);
DELETE FROM ra_private_closure WHERE id='c' OR owner='second-owner';
DELETE FROM ra_private_change_log;
UPDATE ra_private_pending_scan SET phase=1,last_kind='event',last_id='b',last_unconditional=0,last_owner='owner';
UPDATE ra_private_control SET mode='on'`)
	db := resourceaccess.NewDB(ws.DB())
	request := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "owner"})
	check := func(want string) {
		t.Helper()
		var got string
		if err := db.QueryRowContext(request, `SELECT COALESCE(group_concat(id),'') FROM (SELECT id FROM events ORDER BY id)`).Scan(&got); err != nil || got != want {
			t.Fatalf("visible events=%q want=%q: %v", got, want, err)
		}
	}
	check("a")
	privateAccessDrain(t, ws)
	assertPrivateAccessLabels(t, ws)
	check("a,c")
}

func TestReceiptStreamPendingScanKeepsReleasedThreadDenial(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	// Simulate an in-flight scan with a canonical private root whose derived
	// labels are still missing. A label miss must not admit the thread.
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('unseeded','unseeded','now','owner','{"pm_actor_id":"owner"}');
DELETE FROM resource_access_admission_owners WHERE ledger=2 AND kind='thread' AND id='unseeded';
DELETE FROM ra_private_closure WHERE kind='thread' AND id='unseeded';
UPDATE ra_private_independent SET enabled=1;
UPDATE ra_private_control SET mode='on';`)
	store := NewTestStore(ws.DB(), "")
	request := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "stranger"})
	cursor := ReceiptStreamCursor{VisibilityKnown: true, VisibilityEpoch: -1}
	page, err := store.ListReceiptStreamPage(request, "unseeded", cursor)
	if err != nil || !page.AccessChanged || !page.ThreadDenied {
		t.Fatalf("receipt thread admission during seeding: changed=%t denied=%t err=%v", page.AccessChanged, page.ThreadDenied, err)
	}
}
