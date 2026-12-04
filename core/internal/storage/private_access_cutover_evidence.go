package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"agent-nexus-core/internal/authaudit"
	"github.com/google/uuid"
)

const privateAccessCutoverEvidenceSchema = `
CREATE TABLE IF NOT EXISTS ra_private_cutover_evidence(
	step TEXT PRIMARY KEY,
	authorization_epoch INTEGER NOT NULL,
	backup_id TEXT NOT NULL,
	backup_sha256 TEXT NOT NULL,
	backup_manifest_sha256 TEXT NOT NULL DEFAULT '',
	snapshot_sha256 TEXT NOT NULL,
	backup_created_at TEXT NOT NULL,
	recorded_at TEXT NOT NULL
) WITHOUT ROWID;`

// PreparePrivateAccessWithBackup is the irreversible preparation transition.
// It requires the current preflight proof and a matching verified backup.
func (w *Workspace) PreparePrivateAccessWithBackup(ctx context.Context, bundle string, maxAge time.Duration) error {
	return w.preparePrivateAccessWithBackup(ctx, w.layout.RootDir, bundle, maxAge)
}

func (w *Workspace) preparePrivateAccessWithBackup(ctx context.Context, root, bundle string, maxAge time.Duration) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var enabled, ready bool
	var epoch int64
	if err := tx.QueryRowContext(ctx, `
SELECT i.enabled,c.mode='compare' AND EXISTS(
	SELECT 1 FROM ra_private_preflight p WHERE p.authorization_epoch=e.version
),e.version
FROM ra_private_control c CROSS JOIN ra_private_independent i CROSS JOIN resource_access_epoch e
WHERE c.singleton=1 AND i.singleton=1 AND e.singleton=1`).Scan(&enabled, &ready, &epoch); err != nil {
		return err
	}
	if enabled {
		_, err := verifyPrivateAccessRecoveryPoint(ctx, root, tx)
		return err
	}
	if !ready {
		return errors.New("run verify-parity in compare mode for the current authorization epoch before prepare")
	}
	proof, err := verifyPrivateAccessBackupAgainst(ctx, root, bundle, time.Now(), maxAge, tx)
	if err != nil {
		return err
	}
	recovery, err := verifyPrivateAccessRecoveryPoint(ctx, root, tx)
	if err != nil {
		return err
	}
	proof.RecoveryPoint = &recovery
	if time.Since(proof.CreatedAt) > maxAge {
		return errors.New("verified backup expired during preparation; back up the stopped workspace again")
	}
	if err := preparePrivateAccessIndependentTx(ctx, tx); err != nil {
		return err
	}
	if err := recordPrivateAccessCutoverEvidence(ctx, tx, "prepare", epoch, proof); err != nil {
		return err
	}
	return tx.Commit()
}

func recordPrivateAccessCutoverEvidence(ctx context.Context, tx *sql.Tx, step string, epoch int64, proof PrivateAccessBackup) error {
	now := time.Now().UTC()
	when := now.Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, privateAccessCutoverEvidenceSchema); err != nil {
		return err
	}
	if err := ensurePrivateAccessEvidenceColumns(ctx, tx, "ra_private_cutover_evidence", "backup_manifest_sha256"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_cutover_evidence
(step,authorization_epoch,backup_id,backup_sha256,backup_manifest_sha256,snapshot_sha256,backup_created_at,recorded_at)
VALUES(?,?,?,?,?,?,?,?)`, step, epoch, proof.ID, proof.SHA256, proof.ManifestSHA256,
		proof.SnapshotSHA256, proof.CreatedAt.UTC().Format(time.RFC3339Nano), when); err != nil {
		return err
	}
	metadata, err := json.Marshal(struct {
		Step  string `json:"step"`
		Epoch int64  `json:"authorization_epoch"`
		PrivateAccessBackup
	}{step, epoch, proof})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO auth_audit_events(id,event_type,occurred_at,occurred_at_sort_key,metadata_json)
VALUES(?,?,?,?,?)`, "authevt_"+uuid.NewString(), "private_access_index_"+step, when, authaudit.FormatOccurredAtSortKey(now), string(metadata))
	return err
}
