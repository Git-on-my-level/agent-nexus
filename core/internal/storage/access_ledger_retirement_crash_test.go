package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
)

// TestMigration150CrashAfterFenceBeforeDrop aborts after the format fence
// commits and before any legacy table is dropped. A pre-150 loader must refuse
// the sentinel, the raw edges must still be there, and reopening with this
// binary must finish the migration and clear the fence.
func TestMigration150CrashAfterFenceBeforeDrop(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, 149)
	if _, err := db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('card','a','document:b'),('card','c','document:d')`); err != nil {
		t.Fatal(err)
	}
	w := &Workspace{layout: NewLayout(root), db: db, processLock: &scopeProcessLease{refs: 1}}
	if err := w.initializeCompactAccessMetadata(ctx); err != nil {
		t.Fatal(err)
	}
	crash := migration{
		Version:    150,
		ApplyChunk: retireLegacyAccessLedgerChunk,
		Verify:     verifyRetiredAccessLedger,
		BetweenChunks: func(context.Context, *sql.DB) error {
			return errors.New("simulated crash after fence")
		},
	}
	if err := applyMigrationToLedger(ctx, db, crash, "schema_migrations"); err == nil || !strings.Contains(err.Error(), "simulated crash after fence") {
		t.Fatalf("simulated crash did not abort the migration: %v", err)
	}
	var recorded int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE version=150`).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded != 0 {
		t.Fatal("crashed migration was recorded")
	}
	var digest string
	if err := db.QueryRowContext(ctx, `SELECT ledger_digest FROM scope_format_state WHERE singleton=1`).Scan(&digest); err != nil {
		t.Fatal(err)
	}
	if digest != retirementFenceDigest {
		t.Fatalf("fence digest = %q", digest)
	}
	var exact bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='resource_access_exact_edges')`).Scan(&exact); err != nil {
		t.Fatal(err)
	}
	if !exact {
		t.Fatal("crash dropped the legacy ledger before the destructive phase")
	}
	var edges int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_edges`).Scan(&edges); err != nil || edges != 2 {
		t.Fatalf("raw edges after crash = %d err=%v", edges, err)
	}
	if err := releasedLoaderRefusesFence(ctx, db); err == nil {
		t.Fatal("released loader accepted a fenced in-progress migration")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ws, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatalf("resume after fence crash: %v", err)
	}
	defer ws.Close()
	if err := ws.DB().QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations WHERE version=150`).Scan(&recorded); err != nil || recorded != 1 {
		t.Fatalf("resumed migration recorded=%d err=%v", recorded, err)
	}
	if err := ws.DB().QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='resource_access_exact_edges')`).Scan(&exact); err != nil || exact {
		t.Fatalf("resumed migration left the legacy ledger: exists=%v err=%v", exact, err)
	}
	if err := ws.DB().QueryRowContext(ctx, `SELECT count(*) FROM resource_access_edges`).Scan(&edges); err != nil || edges != 2 {
		t.Fatalf("raw edges after resume = %d err=%v", edges, err)
	}
	var fence int
	if err := ws.DB().QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE name='scope_format_state'`).Scan(&fence); err != nil || fence != 0 {
		t.Fatalf("fence retained after completion: %d %v", fence, err)
	}
}
