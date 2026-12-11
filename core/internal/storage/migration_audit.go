package storage

import (
	"context"
	"database/sql"
	"fmt"
)

// AuditRecordedMigrations runs the row-level Audit of every recorded migration
// in one read-only snapshot. Boot runs only the O(schema) Verify step; use this
// for an explicit or offline integrity check of a large workspace.
func AuditRecordedMigrations(ctx context.Context, db *sql.DB) error {
	ledger := "schema_migrations"
	var fenced bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='scope_schema_migrations')`).Scan(&fenced); err != nil {
		return err
	}
	if fenced {
		ledger = "scope_schema_migrations"
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	applied := map[int]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT version FROM `+ledger)
	if err != nil {
		return err
	}
	for rows.Next() {
		var version int
		if err = rows.Scan(&version); err != nil {
			rows.Close()
			return err
		}
		applied[version] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, m := range migrations {
		if !applied[m.Version] || m.Audit == nil {
			continue
		}
		if err := m.Audit(ctx, tx); err != nil {
			return fmt.Errorf("audit migration %d: %w", m.Version, err)
		}
	}
	return nil
}
