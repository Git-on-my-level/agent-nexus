package storage

import (
	"context"
	"testing"
)

func TestAskPolicyMigrationIdempotent(t *testing.T) {
	ctx := context.Background()
	ws, err := InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	_, err = ws.DB().ExecContext(ctx, `INSERT INTO ask_policy(version,status,rules_json,digest,created_by,created_at)
		VALUES(1,'active','{}','digest','human','2026-12-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := installAskPolicy(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var rev, versions int
	err = ws.DB().QueryRowContext(ctx, `SELECT version,(SELECT count(*) FROM ask_policy) FROM ask_policy_revision WHERE singleton=1`).Scan(&rev, &versions)
	if err != nil || rev != 1 || versions != 1 {
		t.Fatalf("rev=%d versions=%d err=%v", rev, versions, err)
	}
	if _, err = ws.DB().ExecContext(ctx, `UPDATE ask_policy SET notes_md='changed' WHERE version=1`); err != nil {
		t.Fatal(err)
	}
	if err = ws.DB().QueryRowContext(ctx, `SELECT version FROM ask_policy_revision WHERE singleton=1`).Scan(&rev); err != nil || rev != 2 {
		t.Fatalf("trigger rev=%d err=%v", rev, err)
	}
}
