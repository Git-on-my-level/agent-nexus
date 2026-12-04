package storage

import (
	"context"
	"database/sql"
	"errors"
)

func checkCompactionAccessFormat(ctx context.Context, conn *sql.Conn, requireStable bool) error {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	retired, err := verifyCompactionRetirement(ctx, tx)
	if err != nil {
		return err
	}
	if !retired && requireStable {
		var stable, pk int
		if err := tx.QueryRowContext(ctx, `SELECT stable FROM resource_access_compact_control WHERE singleton=1`).Scan(&stable); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `SELECT pk FROM pragma_table_info('resource_access_edges') WHERE name='edge_id' AND type='INTEGER'`).Scan(&pk)
		if err != nil || stable != 1 || pk != 1 {
			return errors.New("raw edge identity is not certified stable")
		}
	}
	return tx.Commit()
}

func verifyCompactionRetirement(ctx context.Context, tx *sql.Tx) (bool, error) {
	hasJournal, err := sqliteTableExists(ctx, tx, "ra_private_retirement")
	if err != nil || !hasJournal {
		return false, err
	}
	var phase string
	err = tx.QueryRowContext(ctx, `SELECT phase FROM ra_private_retirement WHERE singleton=1`).Scan(&phase)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if phase != "complete" {
		return false, errors.New("complete private access retirement before compacting the workspace")
	}
	if err := requireEmptyPrivateAccessLegacyCatalog(ctx, tx); err != nil {
		return false, err
	}
	var certified bool
	var recordedDigest string
	if err := tx.QueryRowContext(ctx, `SELECT
EXISTS(SELECT 1 FROM scope_schema_migrations WHERE version=?1)
AND NOT EXISTS(SELECT 1 FROM ra_private_retirement_steps WHERE finished_at IS NULL)
AND EXISTS(SELECT 1 FROM ra_private_control WHERE singleton=1 AND mode='on')
AND EXISTS(SELECT 1 FROM ra_private_independent WHERE singleton=1 AND enabled=1),
ledger_digest FROM scope_format_state WHERE singleton=1 AND format=1 AND reader='legacy'`,
		privateAccessRetirementVersion).Scan(&certified, &recordedDigest); err != nil {
		return false, err
	}
	digest, err := scopeLedgerDigest(ctx, tx, "scope_schema_migrations")
	if err != nil {
		return false, err
	}
	if !certified || digest != recordedDigest {
		return false, errors.New("private access retirement format is incomplete or inconsistent")
	}
	return true, nil
}
