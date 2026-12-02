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
