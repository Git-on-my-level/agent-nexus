package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agent-nexus-core/internal/backupage"
)

// Version 168: drop what the retired built-in PM product left behind after
// migration 138 archived and removed its product rows. Any remaining Decide
// decision/action rows in pm_records are archived and verified fail-closed
// before the table is dropped. Private-owner denial (threads.pm_actor_id and
// idx_access_private_threads) is canonical thread state and stays.
var pmLeftoversMigration = migration{Version: 168, AfterApply: dropPMLeftovers}

var pmLeftoverViews = []string{
	"pm_workspace_card_positions",
	"pm_workspace_ask_positions",
	"pm_workspace_event_positions",
	"pm_card_event_positions",
	"pm_card_ask_positions",
	"pm_card_alias_positions",
	// Optional PM store views over pm_records, created outside the ledger.
	"pm_card_decision_positions",
	"pm_reader_decision_positions",
}

func archiveRemainingPMRecords(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "pm_records")
	if err != nil || !exists {
		return err
	}
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM pm_records`).Scan(&count); err != nil {
		return fmt.Errorf("count remaining pm_records: %w", err)
	}
	if count == 0 {
		return nil
	}
	databasePath, err := sqliteDatabasePath(ctx, tx)
	if err != nil {
		return fmt.Errorf("locate workspace database before archiving pm_records: %w", err)
	}
	if databasePath == "" {
		return errors.New("cannot archive retained pm_records without a file-backed workspace database")
	}
	rows, err := tx.QueryContext(ctx, `SELECT kind,id,workspace_id,actor_id,parent_id,revision,body FROM pm_records ORDER BY kind,id`)
	if err != nil {
		return fmt.Errorf("read remaining pm_records: %w", err)
	}
	defer rows.Close()
	var buf bytes.Buffer
	var exported int64
	for rows.Next() {
		var kind, id, workspaceID, actorID, parentID string
		var revision int64
		var body []byte
		if err := rows.Scan(&kind, &id, &workspaceID, &actorID, &parentID, &revision, &body); err != nil {
			return fmt.Errorf("scan pm_records row: %w", err)
		}
		rec := map[string]any{
			"kind": kind, "id": id, "workspace_id": workspaceID, "actor_id": actorID,
			"parent_id": parentID, "revision": revision, "body": string(body),
		}
		line, err := json.Marshal(rec)
		if err != nil {
			return fmt.Errorf("encode pm_records row %s/%s: %w", kind, id, err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
		exported++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate pm_records: %w", err)
	}
	if exported != count {
		return fmt.Errorf("pm_records archive count mismatch: exported %d want %d", exported, count)
	}

	archiveDir := filepath.Join(filepath.Dir(databasePath), "pm-archive")
	if err := os.MkdirAll(archiveDir, 0o700); err != nil {
		return fmt.Errorf("create pm-archive directory: %w", err)
	}
	ageEnv := strings.TrimSpace(os.Getenv("ANX_BACKUP_AGE_RECIPIENTS"))
	vaultEnv := strings.TrimSpace(os.Getenv("ANX_VAULT_REC_RECIPIENT"))
	ext := ".jsonl"
	var recipients *backupage.Recipients
	if ageEnv != "" || vaultEnv != "" {
		recipients, err = backupage.ParseRecipients(ageEnv, vaultEnv)
		if err != nil {
			return fmt.Errorf("parse archive recipients for retained pm_records: %w", err)
		}
		ext = ".jsonl.age"
	}

	finalName := fmt.Sprintf("pm-records-v168-%s%s", time.Now().UTC().Format("20060102T150405.000000000Z"), ext)
	finalPath := filepath.Join(archiveDir, finalName)
	tmpFile, err := os.CreateTemp(archiveDir, ".pm-records-v168-*.tmp")
	if err != nil {
		return fmt.Errorf("create pm_records archive temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("chmod pm_records archive: %w", err)
	}
	hasher := sha256.New()
	writer := io.MultiWriter(tmpFile, hasher)
	if recipients != nil {
		enc, err := recipients.Encrypt(writer)
		if err != nil {
			_ = tmpFile.Close()
			return fmt.Errorf("encrypt pm_records archive: %w", err)
		}
		if _, err := enc.Write(buf.Bytes()); err != nil {
			_ = enc.Close()
			_ = tmpFile.Close()
			return fmt.Errorf("write encrypted pm_records archive: %w", err)
		}
		if err := enc.Close(); err != nil {
			_ = tmpFile.Close()
			return fmt.Errorf("finish encrypted pm_records archive: %w", err)
		}
	} else {
		if _, err := writer.Write(buf.Bytes()); err != nil {
			_ = tmpFile.Close()
			return fmt.Errorf("write pm_records archive: %w", err)
		}
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("sync pm_records archive: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close pm_records archive: %w", err)
	}
	wantDigest := hex.EncodeToString(hasher.Sum(nil))
	wantInfo, err := os.Stat(tmpPath)
	if err != nil {
		return fmt.Errorf("stat pm_records archive: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return fmt.Errorf("publish pm_records archive: %w", err)
	}
	cleanupTmp = false
	if err := syncPMArchiveDir(archiveDir); err != nil {
		return fmt.Errorf("sync pm-archive directory: %w", err)
	}
	// Verify the published archive byte-for-byte before allowing DROP TABLE.
	verifyFile, err := os.Open(finalPath)
	if err != nil {
		return fmt.Errorf("verify pm_records archive open: %w", err)
	}
	defer verifyFile.Close()
	verifyHash := sha256.New()
	writtenBytes, err := io.Copy(verifyHash, verifyFile)
	if err != nil {
		return fmt.Errorf("verify pm_records archive read: %w", err)
	}
	if writtenBytes != wantInfo.Size() || hex.EncodeToString(verifyHash.Sum(nil)) != wantDigest {
		return fmt.Errorf("pm_records archive verification failed for %s", finalPath)
	}
	return nil
}

func dropPMLeftovers(ctx context.Context, tx *sql.Tx) error {
	if err := archiveRemainingPMRecords(ctx, tx); err != nil {
		return err
	}
	for _, view := range pmLeftoverViews {
		if _, err := tx.ExecContext(ctx, `DROP VIEW IF EXISTS `+view); err != nil {
			return fmt.Errorf("drop PM view %s: %w", view, err)
		}
	}
	// Remaining Decide rows in pm_records contributed 'pm' source edges to the
	// authorization ledger. Delete those edges through the ledger's own
	// triggers so compact and admission state follow, then drop the tables;
	// dropping a table also drops its triggers and indexes.
	edges, err := sqliteTableExists(ctx, tx, "resource_access_edges")
	if err != nil {
		return err
	}
	if edges {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_access_edges WHERE source_kind='pm'`); err != nil {
			return fmt.Errorf("delete PM access edges: %w", err)
		}
	}
	// Only the retired PM overview read this partial index.
	if _, err := tx.ExecContext(ctx, `DROP INDEX IF EXISTS idx_cards_pm_attention`); err != nil {
		return fmt.Errorf("drop PM attention index: %w", err)
	}
	for _, table := range []string{"resource_access_pm_refs", "pm_records", pmArchiveReceiptsTable} {
		if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS `+table); err != nil {
			return fmt.Errorf("drop PM table %s: %w", table, err)
		}
	}
	// Epoch and content-usage triggers named after pm_records went with the
	// table; drop any copy left by a partial legacy install.
	for _, trigger := range []string{
		"access_pm_records_insert", "access_pm_records_update", "access_pm_records_delete",
		"access_epoch_pm_records_insert", "access_epoch_pm_records_update", "access_epoch_pm_records_delete",
		"access_pm_ref_insert", "access_pm_ref_delete", "access_pm_ref_update",
	} {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS `+trigger); err != nil {
			return fmt.Errorf("drop PM trigger %s: %w", trigger, err)
		}
	}
	return nil
}

// installRetiredPMRoutingIndexes is migration 80 without its views and its
// PM-only card attention index (migration 168 drops those from upgraded
// workspaces). The inbox and event indexes stay so existing query plans do not
// change. Legacy fixtures may lack a table: index only those that exist.
func installRetiredPMRoutingIndexes(ctx context.Context, tx *sql.Tx) error {
	for _, family := range []struct{ table, statement string }{
		{"derived_inbox_items", `CREATE INDEX IF NOT EXISTS idx_inbox_pm_recipient ON derived_inbox_items(category,COALESCE(json_extract(data_json,'$.recipient_actor_id'),''),trigger_at,id)`},
		{"events", `CREATE INDEX IF NOT EXISTS idx_events_pm_recent ON events(ts DESC,id DESC)`},
	} {
		exists, err := sqliteTableExists(ctx, tx, family.table)
		if err != nil {
			return err
		}
		if exists {
			if _, err = tx.ExecContext(ctx, family.statement); err != nil {
				return err
			}
		}
	}
	return nil
}
