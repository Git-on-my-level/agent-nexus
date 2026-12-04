package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var errPrivateAccessParityNotReady = errors.New("private access parity requires the independent writer, compare or on mode, and completed scan and provenance")

// VerifyPrivateAccessLegacyParity records the epoch only after checking
// declarations, every owner label and the selector vocabulary. The offline
// row matrix also checks the composite and recipient predicates.
func (w *Workspace) VerifyPrivateAccessLegacyParity(ctx context.Context) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	epoch, err := privateAccessParityEpoch(ctx, tx)
	if err != nil {
		return err
	}
	if err := verifyPrivateAccessParityRelations(ctx, tx); err != nil {
		return err
	}
	if err := recordPrivateAccessParity(ctx, tx, epoch); err != nil {
		return err
	}
	return tx.Commit()
}

func verifyPrivateAccessParityRelations(ctx context.Context, tx *sql.Tx) error {
	for _, pair := range privateAccessParityRelations {
		if err := verifyPrivateAccessParityRelation(ctx, tx, pair.name, pair.legacy, pair.independent); err != nil {
			return err
		}
	}
	return nil
}

func privateAccessParityEpoch(ctx context.Context, tx *sql.Tx) (int64, error) {
	var ready bool
	var epoch int64
	if err := tx.QueryRowContext(ctx, `
SELECT c.mode IN ('compare','on') AND i.enabled AND i.stage=?1 AND i.revision=i.scan_revision AND m.phase=?2
AND NOT EXISTS(SELECT 1 FROM ra_private_pending_scan) AND NOT (`+missingPrivateAccessPMMatcher+`),e.version
FROM ra_private_control c CROSS JOIN ra_private_independent i
CROSS JOIN ra_private_migration m CROSS JOIN resource_access_epoch e WHERE e.singleton=1`,
		privateAccessScanSources, len(privateAccessProvenancePages)).Scan(&ready, &epoch); err != nil {
		return 0, err
	}
	if !ready {
		return 0, errPrivateAccessParityNotReady
	}
	return epoch, nil
}

func recordPrivateAccessParity(ctx context.Context, tx *sql.Tx, epoch int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_independent SET legacy_parity_epoch=? WHERE singleton=1`, epoch)
	return err
}

var privateAccessParityRelations = []struct {
	name, legacy, independent string
}{
	{"root", `SELECT kind,id,unconditional,owner FROM resource_access_admission_roots`,
		`SELECT kind,id,unconditional,owner FROM ra_private_roots`},
	{"closure", `SELECT kind,id,unconditional,owner FROM resource_access_admission_owners WHERE ledger=2`,
		`SELECT kind,id,unconditional,owner FROM ra_private_closure`},
	{"selector", `SELECT DISTINCT s.kind,s.id,s.ref,s.is_ref FROM resource_access_admission_spellings s
WHERE EXISTS(SELECT 1 FROM resource_access_admission_owners o WHERE (o.ledger,o.kind,o.id)=(2,s.kind,s.id))`,
		`SELECT kind,id,ref,is_ref FROM ra_private_spellings WHERE mode='selector'`},
}

func verifyPrivateAccessParityRelation(ctx context.Context, tx *sql.Tx, name, legacy, independent string) error {
	query := `SELECT EXISTS(` + legacy + ` EXCEPT ` + independent + `),EXISTS(` + independent + ` EXCEPT ` + legacy + `)`
	var missing, extra bool
	if err := tx.QueryRowContext(ctx, query).Scan(&missing, &extra); err != nil {
		return fmt.Errorf("verify private access %s parity: %w", name, err)
	}
	if missing || extra {
		return fmt.Errorf("private access %s parity mismatch (missing=%t, extra=%t)", name, missing, extra)
	}
	return nil
}
