package storage

import (
	"context"
	"database/sql"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

func init() {
	resourceaccess.RegisterIndependentPMWriter(installPrivateAccessPM)
}

const missingPrivateAccessPMMatcher = `EXISTS(
	SELECT 1 FROM sqlite_schema WHERE type='table' AND name='pm_records'
) AND NOT EXISTS(
	SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='ra_private_match_pm_records_insert'
)`

func installPrivateAccessPM(ctx context.Context, tx *sql.Tx) (bool, error) {
	exists, err := sqliteTableExists(ctx, tx, "ra_private_independent")
	if err != nil || !exists {
		return false, err
	}
	var enabled bool
	if err := tx.QueryRowContext(ctx, `SELECT enabled FROM ra_private_independent WHERE singleton=1`).Scan(&enabled); err != nil || !enabled {
		return false, err
	}
	return ensurePrivateAccessPM(ctx, tx)
}

// The independent scanner has already checked enabled in this transaction.
// Check both PM objects in one pass over the unindexed schema catalog.
func ensurePrivateAccessPM(ctx context.Context, tx *sql.Tx) (bool, error) {
	var hasPM, installed bool
	if err := tx.QueryRowContext(ctx, `SELECT
COALESCE(max(type='table'),0), COALESCE(max(type='trigger'),0)
FROM sqlite_schema WHERE (type='table' AND name='pm_records')
OR (type='trigger' AND name='ra_private_match_pm_records_insert')`).Scan(&hasPM, &installed); err != nil {
		return false, err
	}
	if !hasPM || installed {
		return hasPM, nil
	}
	table := privateAccessMatchTable{name: "pm_records", columns: []string{"id", "body"},
		inputs: []privateAccessMatchInput{{kind: "pm", key: "id"}}}
	for _, program := range table.triggers() {
		if _, err := tx.ExecContext(ctx, program); err != nil {
			return false, err
		}
	}
	for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
		if _, err := tx.ExecContext(ctx, `CREATE TRIGGER IF NOT EXISTS access_epoch_pm_records_`+strings.ToLower(op)+
			` AFTER `+op+` ON pm_records BEGIN UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1; END`); err != nil {
			return false, err
		}
	}
	// Imports may already contain rows when the installer discovers a store.
	_, err := tx.ExecContext(ctx, privateAccessIndependentQueue)
	return err == nil, err
}
