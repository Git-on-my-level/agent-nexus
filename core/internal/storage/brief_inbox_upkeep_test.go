package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestBriefInboxUpkeepMigrationBackfillsOnlyCurrentInboxProposal(t *testing.T) {
	ctx := context.Background()
	db := buildHistoryDatabase(t, filepath.Join(t.TempDir(), "workspace.db"), 178, migrations, 0, nil)
	defer db.Close()
	if _, err := db.ExecContext(ctx, `INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
		VALUES ('old','old','human_attention_requested','2026-01-01T00:00:00Z','requester','[]','{"payload":{"kind":"ask","title":"First proposal"}}'),
		('new','new','human_attention_requested','2026-01-02T00:00:00Z','requester','[]','{"payload":{"kind":"ask","title":"New proposal","inbox_thread_id":"old"}}'),
		('closed','closed','human_attention_requested','2026-01-03T00:00:00Z','requester','[]','{"payload":{"kind":"ask","title":"Closed thread"}}');
		UPDATE inbox_thread_state SET mailbox='done' WHERE thread_id='closed'`); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if err := applyMigration(ctx, db, briefInboxUpkeepMigration); err != nil {
			t.Fatal(err)
		}
		var count int
		var ask string
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(MAX(ask_id),'') FROM brief_asks WHERE inbox_open=1`).Scan(&count, &ask); err != nil {
			t.Fatal(err)
		}
		if count != 1 || ask != "new" {
			t.Fatalf("upkeep backfill marked %d asks, max id %q, want only the current inbox proposal", count, ask)
		}
	}
	check()
	// Replay with both stale positive and stale negative membership.
	if _, err := db.ExecContext(ctx, `UPDATE brief_asks SET inbox_open=1-inbox_open;
		DELETE FROM schema_migrations WHERE version=?`, briefInboxUpkeepMigration.Version); err != nil {
		t.Fatal(err)
	}
	check()
}
