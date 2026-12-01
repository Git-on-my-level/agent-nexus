package storage

import (
	"context"
	"testing"
)

func TestAccessRequestMigration164Replays(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := mainHistoryDatabase(t, t.TempDir(), 163)
	t.Cleanup(func() { _ = db.Close() })
	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO agents(id,username,actor_id,created_at,updated_at) VALUES('agent','requester','actor','now','now')`)
	exec(`INSERT INTO events(id,type,ts,actor_id) VALUES
		('pending-event','human_attention_requested','now','actor'),
		('denied-event','human_attention_requested','now','actor')`)
	exec(`INSERT INTO access_requests(id,principal_id,actor_id,username,grant_name,reason,status,created_at,decided_at,decided_by,request_event_id,inbox_item_id) VALUES
		('pending','agent','actor','requester','auth-admin','pending reason','pending','2026-01-23T12:34:56.123Z','','','pending-event','pending-inbox'),
		('denied','agent','actor','requester','asks.triage','denied reason','denied','2026-01-23T12:34:56.123Z','2026-01-25T00:00:00Z','reviewer','denied-event','denied-inbox')`)

	check := func(t *testing.T) {
		t.Helper()
		for _, want := range []struct{ id, grants, status, decidedAt, decidedBy string }{
			{"pending", `["access.admin"]`, "pending", "", ""},
			{"denied", `["asks.triage"]`, "denied", "2026-01-25T00:00:00Z", "reviewer"},
		} {
			var principal, actor, username, grants, reason, status, created, expires, decidedAt, decidedBy, event, inbox string
			err := db.QueryRowContext(ctx, `SELECT principal_id,actor_id,username,grants_json,reason,status,created_at,expires_at,decided_at,decided_by,request_event_id,inbox_item_id FROM access_requests WHERE id=?`, want.id).
				Scan(&principal, &actor, &username, &grants, &reason, &status, &created, &expires, &decidedAt, &decidedBy, &event, &inbox)
			if err != nil {
				t.Fatal(err)
			}
			if principal != "agent" || actor != "actor" || username != "requester" || grants != want.grants || reason != want.id+" reason" || status != want.status ||
				created != "2026-01-23T12:34:56.123Z" || expires != "2026-02-06T12:34:56Z" || decidedAt != want.decidedAt || decidedBy != want.decidedBy || event != want.id+"-event" || inbox != want.id+"-inbox" {
				t.Fatalf("%s changed after migration: %q", want.id, []string{principal, actor, username, grants, reason, status, created, expires, decidedAt, decidedBy, event, inbox})
			}
		}
		var count int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE name='access_requests_v164'`).Scan(&count); err != nil || count != 0 {
			t.Fatalf("migration scratch table count = %d, err = %v", count, err)
		}
	}
	for _, stage := range []string{"legacy", "replay"} {
		t.Run(stage, func(t *testing.T) {
			if _, err := db.ExecContext(ctx, `CREATE TABLE access_requests_v164(id TEXT PRIMARY KEY)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version=164`); err != nil {
				t.Fatal(err)
			}
			if err := applyMigrations(ctx, db); err != nil {
				t.Fatal(err)
			}
			check(t)
		})
	}
}
