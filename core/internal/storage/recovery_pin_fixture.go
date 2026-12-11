package storage

import (
	"context"
	"database/sql"
	"errors"
)

// InitializePrePhase2WorkspaceForTest builds a workspace as a pre-Phase 2
// build left it: the authority ledger stops at the last migration before 174
// and the Release A private-access index is recorded. Tests in other packages
// use it to exercise the recovery-pin gate; it is not a serving entry point.
func InitializePrePhase2WorkspaceForTest(ctx context.Context, root string) (err error) {
	layout := NewLayout(root)
	if err := ensureLayout(layout); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", sqliteDSN(layout.DatabasePath))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if _, err := db.ExecContext(ctx, createMigrationsTableSQL); err != nil {
		return err
	}
	for _, m := range migrations {
		if m.Version >= compressionVersion {
			break
		}
		if err := applyMigration(ctx, db, m); err != nil {
			return err
		}
	}
	if err := initializePrivateAccessIndex(ctx, db); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}
