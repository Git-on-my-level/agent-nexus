package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func ensurePrivateAccessEvidenceColumns(ctx context.Context, tx *sql.Tx, table string, columns ...string) error {
	for _, column := range columns {
		var found bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name=?)`, table, column).Scan(&found)
		if err != nil {
			return err
		}
		if !found {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE `+quoteSQLiteIdent(table)+` ADD COLUMN `+quoteSQLiteIdent(column)+` TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
	}
	return nil
}

func ensurePrivateAccessDropEvidenceColumns(ctx context.Context, tx *sql.Tx) error {
	return ensurePrivateAccessEvidenceColumns(ctx, tx, "ra_private_retirement",
		"backup_path", "backup_id", "backup_manifest_sha256", "backup_sha256", "snapshot_sha256",
		"consumer_smoke_version", "consumer_smoke_sha256")
}

func recordPrivateAccessDropSmoke(ctx context.Context, tx *sql.Tx, smoke privateAccessConsumerSmoke) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement
SET consumer_smoke_version=?,consumer_smoke_sha256=? WHERE singleton=1`, smoke.Version, smoke.BinarySHA256)
	return err
}

func verifyPrivateAccessDropResume(ctx context.Context, tx *sql.Tx, root, bundle string, maxAge time.Duration) error {
	var fenced bool
	var recordedDigest string
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM scope_schema_migrations WHERE version=?),ledger_digest
FROM scope_format_state WHERE singleton=1`, privateAccessRetirementVersion).Scan(&fenced, &recordedDigest); err != nil {
		return fmt.Errorf("validate retirement journal fence: %w", err)
	}
	digest, err := scopeLedgerDigest(ctx, tx, "scope_schema_migrations")
	if err != nil {
		return err
	}
	if !fenced || recordedDigest != digest {
		return errors.New("retirement journal has a missing or mismatched scope migration fence")
	}
	if err := ensurePrivateAccessEvidenceColumns(ctx, tx, "ra_private_cutover_evidence", "backup_manifest_sha256"); err != nil {
		return err
	}
	if err := ensurePrivateAccessDropEvidenceColumns(ctx, tx); err != nil {
		return err
	}
	var id, sha, manifest, snapshot, created, accepted string
	if err := tx.QueryRowContext(ctx, `SELECT backup_id,backup_sha256,backup_manifest_sha256,snapshot_sha256,backup_created_at,recorded_at
FROM ra_private_cutover_evidence WHERE step='drop' AND length(backup_sha256)=64
AND length(snapshot_sha256)=64`).Scan(&id, &sha, &manifest, &snapshot, &created, &accepted); err != nil {
		return fmt.Errorf("validate retirement journal evidence: %w", err)
	}
	when, err := time.Parse(time.RFC3339Nano, accepted)
	if err != nil {
		return fmt.Errorf("validate retirement backup acceptance time: %w", err)
	}
	var journalPath, journalID, journalSHA, journalManifest, journalSnapshot string
	if err := tx.QueryRowContext(ctx, `SELECT backup_path,backup_id,backup_sha256,backup_manifest_sha256,snapshot_sha256
FROM ra_private_retirement WHERE singleton=1`).
		Scan(&journalPath, &journalID, &journalSHA, &journalManifest, &journalSnapshot); err != nil {
		return err
	}
	oldJournal := journalID == "" && journalSHA == "" && journalManifest == "" && journalSnapshot == "" && manifest == ""
	if !oldJournal && (journalID != id || journalSHA != sha || journalManifest != manifest ||
		len(manifest) != 64 || journalSnapshot != snapshot) {
		return errors.New("retirement journal backup evidence does not match the cutover record")
	}
	if journalPath != "" {
		if bundle != "" {
			supplied, err := canonicalPrivateAccessPath(bundle)
			if err != nil {
				return fmt.Errorf("locate recorded retirement backup: %w", err)
			}
			if supplied != journalPath {
				return errors.New("supplied backup is not the recorded retirement recovery bundle")
			}
		}
		bundle = journalPath
	}
	// Its payload was matched to the pre-drop snapshot. Verify again against
	// that evidence and its acceptance time, since the workspace has changed.
	proof, err := verifyPrivateAccessBackup(ctx, root, bundle, when, maxAge)
	if err != nil {
		return fmt.Errorf("reverify recorded retirement backup: %w", err)
	}
	if proof.ID != id || proof.SHA256 != sha || proof.SnapshotSHA256 != snapshot ||
		(!oldJournal && proof.ManifestSHA256 != manifest) || proof.CreatedAt.UTC().Format(time.RFC3339Nano) != created {
		return errors.New("retirement recovery bundle differs from the recorded backup evidence")
	}
	if oldJournal {
		// The earlier format pinned the decoded payload and snapshot. Anchor
		// its verified manifest in the same transaction before resuming steps.
		if _, err := tx.ExecContext(ctx, `UPDATE ra_private_cutover_evidence SET backup_manifest_sha256=? WHERE step='drop'`, proof.ManifestSHA256); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement SET backup_path=?,backup_id=?,
backup_sha256=?,backup_manifest_sha256=?,snapshot_sha256=? WHERE singleton=1`, proof.bundlePath,
			proof.ID, proof.SHA256, proof.ManifestSHA256, proof.SnapshotSHA256)
		return err
	}
	return nil
}
