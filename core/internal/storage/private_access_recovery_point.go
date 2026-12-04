package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// The historical recovery point has its own location outside the rolling
// backups directory. Its creation time is checked without a maximum age.
func privateAccessRecoveryPointPath(root string) string {
	if filepath.Base(root) == "workspace" {
		root = filepath.Dir(root)
	}
	return filepath.Join(root, "recovery", "pre-168")
}

const pre168RecoveryStep = "pre-168"

// Pin only from the stopped historical workspace. A migrated database cannot
// establish which schema and rows the recovery bundle should contain.
func pinPrivateAccessRecoveryPoint(ctx context.Context, db *sql.DB, root string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := verifyPrivateAccessRecoveryPoint(ctx, root, tx); !errors.Is(err, errPre168RecoveryUnpinned) {
		return err
	}
	if err := checkPre168PrivateAccessFormat(ctx, tx, "workspace"); err != nil {
		return fmt.Errorf("pin recovery before upgrading the workspace: %w", err)
	}
	proof, err := readPrivateAccessRecoveryBundle(ctx, root, tx)
	if err != nil {
		return err
	}
	var epoch int64
	if err := tx.QueryRowContext(ctx, `SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&epoch); err != nil {
		return err
	}
	if err := recordPrivateAccessCutoverEvidence(ctx, tx, pre168RecoveryStep, epoch, proof); err != nil {
		return err
	}
	return tx.Commit()
}

var errPre168RecoveryUnpinned = errors.New("no verified pre-168 recovery point is pinned in the workspace (run pin-recovery before Phase 2 schema is installed)")

func verifyPrivateAccessRecoveryPoint(ctx context.Context, root string, live *sql.Tx) (PrivateAccessBackup, error) {
	var pinned PrivateAccessBackup
	exists, err := sqliteTableExists(ctx, live, "ra_private_cutover_evidence")
	if err != nil {
		return pinned, err
	}
	if !exists {
		return pinned, errPre168RecoveryUnpinned
	}
	err = live.QueryRowContext(ctx, `SELECT backup_manifest_sha256,backup_sha256,snapshot_sha256
FROM ra_private_cutover_evidence WHERE step=?`, pre168RecoveryStep).
		Scan(&pinned.ManifestSHA256, &pinned.SHA256, &pinned.SnapshotSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return pinned, errPre168RecoveryUnpinned
	}
	if err != nil {
		return pinned, err
	}
	proof, err := readPrivateAccessRecoveryBundle(ctx, root, nil)
	if err != nil {
		return proof, err
	}
	if proof.ManifestSHA256 != pinned.ManifestSHA256 || proof.SHA256 != pinned.SHA256 || proof.SnapshotSHA256 != pinned.SnapshotSHA256 {
		return PrivateAccessBackup{}, errors.New("verified pre-168 recovery point does not match the workspace's pinned backup")
	}
	return proof, nil
}

func readPrivateAccessRecoveryBundle(ctx context.Context, root string, live *sql.Tx) (PrivateAccessBackup, error) {
	root, err := canonicalPrivateAccessPath(root)
	if err != nil {
		return PrivateAccessBackup{}, err
	}
	proof, err := verifyPrivateAccessBundle(ctx, root, privateAccessRecoveryPointPath(root), time.Now(),
		DefaultPrivateAccessBackupMaxAge, live, true)
	if err != nil {
		return proof, fmt.Errorf("verified pre-168 recovery point: %w", err)
	}
	return proof, nil
}

func verifyPre168PrivateAccessFormat(ctx context.Context, path string) error {
	db, err := openImmutablePrivateAccessDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return checkPre168PrivateAccessFormat(ctx, tx, "backup")
}

func checkPre168PrivateAccessFormat(ctx context.Context, tx *sql.Tx, subject string) error {
	var hasPhase2Schema bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema
WHERE name IN ('storage_compression_state','ra_private_independent','ra_private_retirement'))`).Scan(&hasPhase2Schema); err != nil {
		return err
	}
	var hasLedger bool
	for _, ledger := range []string{"schema_migrations", "scope_schema_migrations"} {
		exists, err := sqliteTableExists(ctx, tx, ledger)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		hasLedger = true
		var later bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+ledger+` WHERE version>=?)`,
			compressionVersion).Scan(&later); err != nil {
			return err
		}
		if later {
			return fmt.Errorf("%s includes migration 168 or later", subject)
		}
	}
	if hasPhase2Schema {
		return fmt.Errorf("%s includes Phase 2 storage, Release A independent-index, or Release B retirement schema", subject)
	}
	if !hasLedger {
		return fmt.Errorf("%s has no migration ledger", subject)
	}
	return nil
}
