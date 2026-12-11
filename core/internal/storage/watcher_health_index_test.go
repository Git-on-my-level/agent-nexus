package storage

import (
	"context"
	"strings"
	"testing"
)

// A workspace already past migration 136 gains indexes added to watcher
// health after that migration, at boot, with no numbered migration.
func TestWatcherHealthRecipientIndexInstalledOnBootForExistingWorkspace(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	w, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err = w.DB().QueryRowContext(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version < 136 {
		t.Fatal(version, err)
	}
	// Simulate a workspace created before the index existed.
	if _, err = w.DB().ExecContext(ctx, `DROP INDEX idx_watcher_health_recipient_ask`); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	w, err = InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var present bool
	if err = w.DB().QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='index' AND name='idx_watcher_health_recipient_ask')`).Scan(&present); err != nil || !present {
		t.Fatal("recipient index not installed at boot", err)
	}
	rows, err := w.DB().QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT card_id,ask_id FROM watcher_health WHERE recipient=? AND card_id<>'' AND ask_id<>''`, "actor")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err = rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(detail, "idx_watcher_health_recipient_ask") {
			t.Fatal("recovery link lookup does not use the recipient index:", detail)
		}
	}
}
