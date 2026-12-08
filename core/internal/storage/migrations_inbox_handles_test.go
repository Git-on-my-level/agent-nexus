package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"agent-nexus-core/internal/handles"
)

func TestInboxHandleMigrationResumesAndReservesSpelling(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fixture.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		createMigrationsTableSQL,
		`CREATE TABLE derived_inbox_items(id TEXT PRIMARY KEY)`,
		`CREATE TABLE brief_asks(ask_id TEXT PRIMARY KEY,inbox_item_id TEXT)`,
		`CREATE TABLE access_requests(id TEXT PRIMARY KEY,inbox_item_id TEXT)`,
		`CREATE TABLE human_attention_response_claims(request_event_id TEXT PRIMARY KEY,inbox_item_id TEXT)`,
		`CREATE TABLE human_attention_batch_response_claims(batch_id TEXT PRIMARY KEY,inbox_item_id TEXT)`,
		`CREATE TABLE events(id TEXT PRIMARY KEY,type TEXT)`,
		`INSERT INTO events VALUES('answer','human_attention_responded'),('note','message_posted')`,
		`INSERT INTO brief_asks VALUES('historic-ask','inbox:ask:old-thread:old-ask:old-ask')`,
		`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<525)
		 INSERT INTO derived_inbox_items SELECT printf('inbox:review:thread:%04d:event', i) FROM n`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	// Resume after a committed partial page, before the ledger is finalized.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if done, err := backfillInboxHandles(ctx, tx); done || err != nil {
		tx.Rollback()
		t.Fatalf("first chunk = %v, %v", done, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	checkCount := func(want int) {
		t.Helper()
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM inbox_handles`).Scan(&count); err != nil || count != want {
			t.Fatalf("got %d reservations, want %d, err %v", count, want, err)
		}
	}
	checkCount(256)
	for range 2 {
		if err := applyMigration(ctx, db, inboxHandleMigration); err != nil {
			t.Fatal(err)
		}
		checkCount(527)
	}
	get := func(id string) string {
		t.Helper()
		var handle string
		if err := db.QueryRow(`SELECT handle FROM inbox_handles WHERE inbox_id=?`, id).Scan(&handle); err != nil {
			t.Fatal(err)
		}
		return handle
	}
	if got, want := get("completed:answer"), handles.InboxCandidate("completed:answer", 0); got != want {
		t.Fatalf("completed handle = %q, want %q", got, want)
	}

	legacy := "inbox:review:thread:0001:event"
	old := get(legacy)
	if _, err := db.Exec(`DELETE FROM derived_inbox_items WHERE id=?`, legacy); err != nil {
		t.Fatal(err)
	}
	checkCount(527)
	if _, err := db.Exec(`INSERT INTO derived_inbox_items VALUES(?)`, legacy); err != nil {
		t.Fatal(err)
	}
	if got := get(legacy); got != old {
		t.Fatalf("rebuilt item changed handle to %q from %q", got, old)
	}

	// Seed a reserved collision and confirm that a later write cannot claim it.
	newID := "inbox:ask:new-thread:new-ask:new-ask"
	collision := handles.InboxCandidate(newID, 0)
	if _, err := db.Exec(`INSERT INTO inbox_handles VALUES('retired-item',?)`, collision); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO brief_asks VALUES('new-ask',?)`, newID); err != nil {
		t.Fatal(err)
	}
	if got, want := get(newID), handles.InboxCandidate(newID, 1); got != want {
		t.Fatalf("collision allocation = %q, want %q", got, want)
	}
	if _, err := db.Exec(`INSERT INTO inbox_handles VALUES('other',?)`, collision); err == nil {
		t.Fatal("a reserved handle was reused")
	}
	checkCount(529)
}

func TestInboxHandleMigrationUpgradesExistingWorkspace(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	// Build the real predecessor schema, including 170 when it is registered.
	db := mainHistoryDatabase(t, root, 170)
	prior, err := loadAppliedVersions(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if !prior[cardDecisionVersion] || prior[inboxHandleVersion] {
		t.Fatalf("unexpected predecessor ledger: decision index=%t, inbox handles=%t", prior[cardDecisionVersion], prior[inboxHandleVersion])
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO events(id,type,ts,actor_id)
		VALUES('historical-answer','human_attention_responded','2026-12-05T00:00:00Z','system')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	ws, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	applied, err := loadAppliedVersions(ctx, ws.DB())
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != len(prior)+1 || !applied[inboxHandleVersion] {
		t.Fatal("workspace upgrade should apply only the inbox-handle migration")
	}
	for version := range prior {
		var appliedAt string
		if err := ws.DB().QueryRowContext(ctx, "SELECT applied_at FROM schema_migrations WHERE version=?", version).Scan(&appliedAt); err != nil || appliedAt != "historical-main" {
			t.Fatalf("prior migration %d was changed: applied_at=%q, err=%v", version, appliedAt, err)
		}
	}

	const item = "completed:historical-answer"
	var handle string
	if err := ws.DB().QueryRowContext(ctx, "SELECT handle FROM inbox_handles WHERE inbox_id=?", item).Scan(&handle); err != nil || handle != handles.InboxCandidate(item, 0) {
		t.Fatalf("historical answer handle = %q, %v", handle, err)
	}
}
