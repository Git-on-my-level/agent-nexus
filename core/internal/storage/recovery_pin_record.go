package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// RecoveryPinResult reports a recorded pre-phase2 pin.
type RecoveryPinResult struct {
	Backup    PrivateAccessBackup `json:"backup"`
	LedgerMax int64               `json:"ledger_max"`
	Restored  bool                `json:"restored"`
}

// PinPrePhase2Recovery verifies the bundle at PrePhase2RecoveryPath against
// the stopped workspace and records the pre-phase2 evidence row. With
// restored, the bundle may name another source directory (a restore drill, a
// real restore, or an offline-staged restore) as long as its verified content
// digest matches the live workspace.
func PinPrePhase2Recovery(ctx context.Context, root string, restored bool) (RecoveryPinResult, error) {
	var result RecoveryPinResult
	root, err := filepath.Abs(root)
	if err != nil {
		return result, err
	}
	lease, err := acquireScopeProcessLock(filepath.Join(root, ".scope-serving.lock"))
	if err != nil {
		return result, fmt.Errorf("stop core before pin-recovery: %w", err)
	}
	defer lease.Close()
	db, err := OpenMaintenanceDatabase(root, true)
	if err != nil {
		return result, err
	}
	defer db.Close()
	return pinPrePhase2Recovery(ctx, db, root, restored)
}

func pinPrePhase2Recovery(ctx context.Context, db *sql.DB, root string, restored bool) (RecoveryPinResult, error) {
	result := RecoveryPinResult{Restored: restored}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	_, claim, err := readRecoveryPinRows(ctx, tx)
	if err != nil {
		return result, err
	}
	if claim != nil {
		return result, errors.New("a Phase 2 upgrade already claimed the pre-phase2 recovery pin; a new pin would not describe the pre-upgrade state")
	}
	if err := checkPrePhase2Format(ctx, tx, "workspace"); err != nil {
		return result, fmt.Errorf("pin recovery before upgrading the workspace: %w", err)
	}
	ledger, err := activeMigrationLedger(ctx, tx)
	if err != nil {
		return result, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM `+ledger).Scan(&result.LedgerMax); err != nil {
		return result, err
	}
	result.Backup, err = verifyPrivateAccessBundle(ctx, privateAccessBundleCheck{
		root: root, bundle: PrePhase2RecoveryPath(root), now: time.Now(),
		live: tx, foreignSource: restored, format: verifyPrePhase2BackupFormat,
	})
	if err != nil {
		return result, fmt.Errorf("verify pre-phase2 recovery point: %w", err)
	}
	if err := insertRecoveryEvidence(ctx, tx, prePhase2RecoveryStep, recoveryPinRow{
		backup:    result.Backup,
		createdAt: result.Backup.CreatedAt.UTC().Format(time.RFC3339Nano),
		ledgerMax: result.LedgerMax,
		restored:  restored,
	}); err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func verifyPrePhase2BackupFormat(ctx context.Context, path string) error {
	db, err := openImmutablePrivateAccessDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return checkPrePhase2Format(ctx, tx, "backup")
}

// checkPrePhase2Format refuses a database that already has Phase 2 storage.
func checkPrePhase2Format(ctx context.Context, q queryRower, subject string) error {
	installed, err := sqliteTableExists(ctx, q, "storage_compression_state")
	if err != nil {
		return err
	}
	if installed {
		return fmt.Errorf("%s includes Phase 2 storage compression schema", subject)
	}
	ledger, err := activeMigrationLedger(ctx, q)
	if err != nil {
		return err
	}
	if ledger == "" {
		return fmt.Errorf("%s has no migration ledger", subject)
	}
	var applied bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+ledger+` WHERE version=?)`, compressionVersion).Scan(&applied); err != nil {
		return err
	}
	if applied {
		return fmt.Errorf("%s includes the Phase 2 storage compression migration", subject)
	}
	return nil
}
