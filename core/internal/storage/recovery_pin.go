package storage

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"agent-nexus-core/internal/storagecodec"
)

// The pre-phase2 recovery pin records a verified backup of a stopped
// workspace taken before Phase 2 storage compression is installed. While
// Phase 2 is off the gate is inert: status reports what an enabled build
// would require, and startup never blocks.
const (
	recoveryEvidenceTable = "storage_recovery_evidence"
	prePhase2RecoveryStep = "pre-phase2"
	// The first gated start records this step in its own transaction before
	// applying any migration. Later starts accept it even though the ledger
	// has advanced past the pinned ledger_max.
	prePhase2ClaimedStep = "pre-phase2-claimed"
)

const recoveryEvidenceSchema = `CREATE TABLE IF NOT EXISTS ` + recoveryEvidenceTable + `(
	step TEXT PRIMARY KEY,
	backup_id TEXT NOT NULL,
	backup_sha256 TEXT NOT NULL,
	backup_manifest_sha256 TEXT NOT NULL,
	snapshot_sha256 TEXT NOT NULL,
	backup_created_at TEXT NOT NULL,
	ledger_max INTEGER NOT NULL,
	restored INTEGER NOT NULL DEFAULT 0,
	recorded_at TEXT NOT NULL
) WITHOUT ROWID`

// storageCompressionPhase2Gate reports whether startup enforces the pin.
// Tests replace it to exercise the enforced mode before Phase 2 ships.
var storageCompressionPhase2Gate = func() bool { return storagecodec.StorageCompressionPhase2 }

var (
	errPrePhase2RecoveryUnpinned = errors.New("no verified pre-phase2 recovery point is pinned in the workspace (stop core and run storage-maintenance pin-recovery before enabling Phase 2)")
	errPrePhase2RecoveryStale    = errors.New("the pre-phase2 recovery pin is stale: the migration ledger changed after pinning (take a new backup into recovery/pre-phase2 and run pin-recovery again)")
)

// PrePhase2RecoveryPath is the fixed bundle location, outside the rolling
// backups directory: <deployment_root>/recovery/pre-phase2.
func PrePhase2RecoveryPath(root string) string {
	if filepath.Base(root) == "workspace" {
		root = filepath.Dir(root)
	}
	return filepath.Join(root, "recovery", "pre-phase2")
}

// RecoveryPinStatus is the stable pin-status --json document.
type RecoveryPinStatus struct {
	Phase2Enabled   bool   `json:"phase2_enabled"`
	StreamingVerify bool   `json:"streaming_verify,omitempty"`
	Required        bool   `json:"required"`
	Pinned          bool   `json:"pinned"`
	Exempt          bool   `json:"exempt"`
	Claimed         bool   `json:"claimed"`
	Stale           bool   `json:"stale"`
	Reason          string `json:"reason"`
	LedgerMax       int64  `json:"ledger_max"`
	PinnedLedgerMax *int64 `json:"pinned_ledger_max,omitempty"`
	BackupID        string `json:"backup_id,omitempty"`
	RecoveryPath    string `json:"recovery_path,omitempty"`
}

type recoveryPinRow struct {
	backup    PrivateAccessBackup
	createdAt string
	ledgerMax int64
	restored  bool
}

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// ReadRecoveryPinStatus reads the pin state of a workspace without writing.
func ReadRecoveryPinStatus(ctx context.Context, root string) (RecoveryPinStatus, error) {
	db, err := OpenMaintenanceDatabase(root, false)
	if err != nil {
		return RecoveryPinStatus{}, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RecoveryPinStatus{}, err
	}
	defer tx.Rollback()
	status, err := readRecoveryPinStatus(ctx, tx, storageCompressionPhase2Gate())
	if err != nil {
		return status, err
	}
	if absolute, err := filepath.Abs(root); err == nil {
		status.RecoveryPath = PrePhase2RecoveryPath(absolute)
	}
	return status, nil
}

func readRecoveryPinStatus(ctx context.Context, q queryRower, phase2 bool) (RecoveryPinStatus, error) {
	status := RecoveryPinStatus{Phase2Enabled: phase2, StreamingVerify: true}
	ledger, err := activeMigrationLedger(ctx, q)
	if err != nil {
		return status, err
	}
	var migrated bool
	if ledger != "" {
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0), EXISTS(SELECT 1 FROM `+ledger+` WHERE version=?) FROM `+ledger,
			compressionVersion).Scan(&status.LedgerMax, &migrated); err != nil {
			return status, err
		}
	}
	if !migrated {
		// checkPrePhase2Format treats the compression schema as Phase 2 even
		// when this ledger row was never recorded. A partial install can
		// create the table without the version, and pin-recovery then refuses
		// to record a pin. Startup must use the same signal or the workspace
		// can neither pin nor boot.
		migrated, err = sqliteTableExists(ctx, q, "storage_compression_state")
		if err != nil {
			return status, err
		}
	}
	// A brand-new or interrupted first boot has neither recorded the Release A
	// private-access index nor accumulated user data, so it has nothing to roll
	// back to. A populated pre-Release-A backup lacks ra_private_migration but
	// still has workspace data and must require a pin before Phase 2 runs.
	releaseA, err := sqliteTableExists(ctx, q, "ra_private_migration")
	if err != nil {
		return status, err
	}
	if releaseA {
		if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_migration)`).Scan(&releaseA); err != nil {
			return status, err
		}
	}
	hasData := false
	if !releaseA {
		hasData, err = hasEstablishedWorkspaceData(ctx, q)
		if err != nil {
			return status, err
		}
	}
	status.Exempt = !releaseA && !hasData
	pin, claim, err := readRecoveryPinRows(ctx, q)
	if err != nil {
		return status, err
	}
	if claim != nil {
		status.Claimed, status.Pinned, status.BackupID = true, true, claim.backup.ID
		status.PinnedLedgerMax = &claim.ledgerMax
	} else if pin != nil {
		status.BackupID, status.PinnedLedgerMax = pin.backup.ID, &pin.ledgerMax
		status.Pinned = pin.ledgerMax == status.LedgerMax
		status.Stale = !status.Pinned
	}
	switch {
	case migrated:
		status.Reason = "phase2-applied"
	case status.Exempt:
		status.Reason = "release-a-index-absent"
	default:
		status.Required = true
		switch {
		case status.Claimed:
			status.Reason = "claimed"
		case status.Pinned:
			status.Reason = "pinned"
		case status.Stale:
			status.Reason = "stale-pin"
		default:
			status.Reason = "unpinned"
		}
	}
	return status, nil
}

// hasEstablishedWorkspaceData reports whether any core user-data table exists
// and contains at least one row. Used so a restored pre-Release-A backup is
// never treated as an empty or interrupted first boot.
func hasEstablishedWorkspaceData(ctx context.Context, q queryRower) (bool, error) {
	for _, table := range []string{"events", "threads", "documents", "artifacts", "actors"} {
		exists, err := sqliteTableExists(ctx, q, table)
		if err != nil {
			return false, err
		}
		if !exists {
			continue
		}
		var populated bool
		if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+`)`).Scan(&populated); err != nil {
			return false, err
		}
		if populated {
			return true, nil
		}
	}
	return false, nil
}

func (s RecoveryPinStatus) err() error {
	switch {
	case !s.Required || s.Pinned:
		return nil
	case s.Stale:
		return fmt.Errorf("%w (pinned ledger_max %d, live ledger_max %d)", errPrePhase2RecoveryStale, *s.PinnedLedgerMax, s.LedgerMax)
	default:
		return errPrePhase2RecoveryUnpinned
	}
}

// activeMigrationLedger names the authority ledger, or "" before migration 1.
func activeMigrationLedger(ctx context.Context, q queryRower) (string, error) {
	for _, ledger := range []string{"scope_schema_migrations", "schema_migrations"} {
		exists, err := sqliteTableExists(ctx, q, ledger)
		if err != nil {
			return "", err
		}
		if exists {
			return ledger, nil
		}
	}
	return "", nil
}

func readRecoveryPinRows(ctx context.Context, q queryRower) (pin, claim *recoveryPinRow, err error) {
	exists, err := sqliteTableExists(ctx, q, recoveryEvidenceTable)
	if err != nil || !exists {
		return nil, nil, err
	}
	read := func(step string) (*recoveryPinRow, error) {
		var row recoveryPinRow
		b := &row.backup
		err := q.QueryRowContext(ctx, `SELECT backup_id,backup_sha256,backup_manifest_sha256,snapshot_sha256,
backup_created_at,ledger_max,restored FROM `+recoveryEvidenceTable+` WHERE step=?`, step).
			Scan(&b.ID, &b.SHA256, &b.ManifestSHA256, &b.SnapshotSHA256, &row.createdAt, &row.ledgerMax, &row.restored)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if b.ID == "" {
			return nil, fmt.Errorf("invalid %s recovery evidence: missing backup ID", step)
		}
		for _, digest := range []string{b.SHA256, b.ManifestSHA256, b.SnapshotSHA256} {
			if decoded, err := hex.DecodeString(digest); err != nil || len(decoded) != 32 {
				return nil, fmt.Errorf("invalid %s recovery evidence: invalid backup digest", step)
			}
		}
		return &row, nil
	}
	if pin, err = read(prePhase2RecoveryStep); err != nil {
		return nil, nil, err
	}
	if claim, err = read(prePhase2ClaimedStep); err != nil {
		return nil, nil, err
	}
	return pin, claim, nil
}

// enforcePrePhase2RecoveryPin runs before any migration on a serving start.
// The claim commits in its own transaction, so a crash after an intervening
// migration (which advances ledger_max) does not strand the workspace.
func enforcePrePhase2RecoveryPin(ctx context.Context, db *sql.DB, phase2 bool) error {
	if !phase2 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	status, err := readRecoveryPinStatus(ctx, tx, phase2)
	if err != nil {
		return err
	}
	if err := status.err(); err != nil {
		return fmt.Errorf("migration %d: %w", compressionVersion, err)
	}
	if !status.Required || status.Claimed {
		return nil
	}
	pin, _, err := readRecoveryPinRows(ctx, tx)
	if err != nil {
		return err
	}
	if err := insertRecoveryEvidence(ctx, tx, prePhase2ClaimedStep, *pin); err != nil {
		return err
	}
	return tx.Commit()
}

func insertRecoveryEvidence(ctx context.Context, tx *sql.Tx, step string, row recoveryPinRow) error {
	if _, err := tx.ExecContext(ctx, recoveryEvidenceSchema); err != nil {
		return err
	}
	b := row.backup
	_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO `+recoveryEvidenceTable+`
(step,backup_id,backup_sha256,backup_manifest_sha256,snapshot_sha256,backup_created_at,ledger_max,restored,recorded_at)
VALUES(?,?,?,?,?,?,?,?,?)`, step, b.ID, b.SHA256, b.ManifestSHA256, b.SnapshotSHA256, row.createdAt,
		row.ledgerMax, row.restored, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}
