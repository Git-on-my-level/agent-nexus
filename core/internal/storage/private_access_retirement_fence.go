package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// This is deliberately outside the automatic migration registry. A stopped
// workspace records it only when retirement starts. The scope ledger is
// validated before any historical migration or optional worker can run.
const privateAccessRetirementVersion = 170

func installPrivateAccessRetirementFence(ctx context.Context, tx *sql.Tx) error {
	if err := checkPrivateAccessRetirementFence(ctx, tx); err != nil {
		return err
	}
	const ledger = "scope_schema_migrations"
	fenced, err := sqliteTableExists(ctx, tx, ledger)
	if err != nil {
		return err
	}
	if !fenced {
		// Migration 150 removes its temporary fence on previously unfenced
		// workspaces. Install the permanent scope fence in this transaction.
		if _, err := tx.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS scope_format_state(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	format INTEGER NOT NULL CHECK(format=1),ledger_digest TEXT NOT NULL,
	reader TEXT NOT NULL CHECK(reader='legacy'));
ALTER TABLE schema_migrations RENAME TO scope_schema_migrations;`+scopeFenceViewSQL+`;
INSERT INTO scope_format_state VALUES(1,1,'pending','legacy');`); err != nil {
			return fmt.Errorf("install permanent private access retirement fence: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO scope_schema_migrations(version,applied_at) VALUES(?,CURRENT_TIMESTAMP)`,
		privateAccessRetirementVersion); err != nil {
		return fmt.Errorf("record private access retirement in the fenced scope ledger: %w", err)
	}
	digest, err := scopeLedgerDigest(ctx, tx, ledger)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE scope_format_state SET ledger_digest=? WHERE singleton=1`, digest)
	return err
}

func checkPrivateAccessRetirementFence(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "scope_format_state")
	if err != nil || !exists {
		return err
	}
	var temporary bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM scope_format_state
WHERE singleton=1 AND ledger_digest=?)`, retirementFenceDigest).Scan(&temporary); err != nil {
		return err
	}
	if temporary {
		return errors.New("scope migration 150 is incomplete; finish workspace migrations before starting private access retirement")
	}
	return nil
}
