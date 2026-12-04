package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const privateAccessDropJournal = `
CREATE TABLE IF NOT EXISTS ra_private_retirement(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	phase TEXT NOT NULL CHECK(phase IN ('fenced','triggers_removed','reclaim','complete')),
	database_before INTEGER NOT NULL,
	user_data_before INTEGER NOT NULL,
	backup_path TEXT NOT NULL DEFAULT '',
	backup_id TEXT NOT NULL DEFAULT '',
	backup_manifest_sha256 TEXT NOT NULL DEFAULT '',
	backup_sha256 TEXT NOT NULL DEFAULT '',
	snapshot_sha256 TEXT NOT NULL DEFAULT '',
	consumer_smoke_version TEXT NOT NULL DEFAULT '',
	consumer_smoke_sha256 TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS ra_private_retirement_steps(
	object_name TEXT PRIMARY KEY,
	object_type TEXT NOT NULL CHECK(object_type IN ('trigger','table','index','view')),
	finished_at TEXT
) WITHOUT ROWID;`

const privateAccessDropRowsPerStep = 512

type PrivateAccessDropResult struct {
	Phase              string  `json:"phase"`
	Complete           bool    `json:"complete"`
	DatabaseBefore     int64   `json:"database_bytes_before"`
	DatabaseAfter      int64   `json:"database_bytes_after"`
	UserDataBytes      int64   `json:"user_data_bytes"`
	UserDataShare      float64 `json:"user_data_share"`
	FreelistBytes      int64   `json:"freelist_bytes"`
	ReclaimSteps       int     `json:"reclaim_steps"`
	ReclaimUnavailable bool    `json:"incremental_reclaim_unavailable,omitempty"`
}

// Three resource_access_ tables hold durable inputs to the private writer.
// Internal autoindexes are removed with their table.
const privateAccessLegacyObjectsSQL = `WITH RECURSIVE legacy(name,type) AS (
 SELECT name,type FROM sqlite_schema
 WHERE (lower(name) GLOB 'resource_access_*' OR lower(name) GLOB 'admission_*'
        OR lower(name) GLOB 'event_alias_*' OR lower(name) IN ('event_alias','event_aliases','event-alias'))
 AND lower(name) NOT IN ('resource_access_epoch','resource_access_tombstones','resource_access_series_unknown')
 UNION
 SELECT s.name,s.type FROM sqlite_schema s JOIN legacy l
 ON (s.tbl_name=l.name OR instr(lower(s.sql),lower(l.name))>0)
 WHERE l.type IN ('table','view') AND s.type IN ('index','trigger','view') AND s.sql IS NOT NULL
) SELECT name,type FROM legacy`

func RunPrivateAccessDrop(ctx context.Context, root, bundle string, maxAge time.Duration) (PrivateAccessDropResult, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return PrivateAccessDropResult{}, err
	}
	lease, err := acquireScopeProcessLock(filepath.Join(root, ".scope-serving.lock"))
	if err != nil {
		return PrivateAccessDropResult{}, fmt.Errorf("stop core before private access retirement: %w", err)
	}
	defer lease.Close()
	db, err := sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath)+"&mode=rw")
	if err != nil {
		return PrivateAccessDropResult{}, err
	}
	defer db.Close()
	if err := beginPrivateAccessDrop(ctx, db, root, bundle, maxAge); err != nil {
		return PrivateAccessDropResult{}, err
	}
	return continuePrivateAccessDrop(ctx, db)
}

func beginPrivateAccessDrop(ctx context.Context, db *sql.DB, root, bundle string, maxAge time.Duration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	journal, err := sqliteTableExists(ctx, tx, "ra_private_retirement")
	if err != nil {
		return err
	}
	var started bool
	if journal {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_retirement WHERE singleton=1)`).Scan(&started); err != nil {
			return err
		}
	}
	if started {
		smoke, err := requirePrivateAccessConsumers(ctx)
		if err != nil {
			return err
		}
		if _, err := verifyPrivateAccessRecoveryPoint(ctx, root, tx); err != nil {
			return err
		}
		if err := verifyPrivateAccessDropResume(ctx, tx, root, bundle, maxAge); err != nil {
			return err
		}
		if err := recordPrivateAccessDropSmoke(ctx, tx, smoke); err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := checkPrivateAccessRetirementFence(ctx, tx); err != nil {
		return err
	}
	status, err := readPrivateAccessDropStatus(ctx, tx)
	if err != nil {
		return err
	}
	if len(status.BlockedBy) != 0 {
		status.addConsumerSmokeBlockers()
		return fmt.Errorf("legacy access index retirement is blocked: %s", strings.Join(status.BlockedBy, "; "))
	}
	smoke, err := requirePrivateAccessConsumers(ctx)
	if err != nil {
		return err
	}
	recovery, err := verifyPrivateAccessRecoveryPoint(ctx, root, tx)
	if err != nil {
		return err
	}
	proof, err := verifyPrivateAccessBackupAgainst(ctx, root, bundle, time.Now(), maxAge, tx)
	if err != nil {
		return err
	}
	plan := PrivateAccessDropPlan{consumerSmoke: &smoke}
	if err := plan.collectBytes(ctx, tx); err != nil {
		return err
	}
	var epoch int64
	if err := tx.QueryRowContext(ctx, `SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&epoch); err != nil {
		return err
	}
	if time.Since(proof.CreatedAt) > maxAge {
		return errors.New("verified backup expired during retirement planning; back up the stopped workspace again")
	}
	proof.RecoveryPoint = &recovery
	if err := startPrivateAccessDropTx(ctx, tx, proof, epoch, plan); err != nil {
		return err
	}
	return tx.Commit()
}

func startPrivateAccessDropTx(ctx context.Context, tx *sql.Tx, proof PrivateAccessBackup, epoch int64, plan PrivateAccessDropPlan) error {
	if err := installPrivateAccessRetirementFence(ctx, tx); err != nil {
		return err
	}
	if err := recordPrivateAccessCutoverEvidence(ctx, tx, "drop", epoch, proof); err != nil {
		return err
	}
	// Earlier drafts create an empty steps table during initialization with
	// a narrower type constraint. Recreate it before recording the first step.
	if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS ra_private_retirement_steps`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, privateAccessDropJournal); err != nil {
		return err
	}
	if err := ensurePrivateAccessDropEvidenceColumns(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_retirement
(singleton,phase,database_before,user_data_before,backup_path,backup_id,backup_manifest_sha256,backup_sha256,snapshot_sha256)
VALUES(1,'fenced',?,?,?,?,?,?,?)`, plan.DatabaseBytes, plan.UserDataBytes, proof.bundlePath,
		proof.ID, proof.ManifestSHA256, proof.SHA256, proof.SnapshotSHA256); err != nil {
		return err
	}
	if plan.consumerSmoke != nil {
		if err := recordPrivateAccessDropSmoke(ctx, tx, *plan.consumerSmoke); err != nil {
			return err
		}
	}
	for _, object := range plan.LegacyObjects {
		if object.Type == "view" && !isLegacyAccessViewName(object.Name) {
			return fmt.Errorf("legacy access dependency remains in view %s", object.Name)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_retirement_steps(object_name,object_type) VALUES(?,?)`, object.Name, object.Type); err != nil {
			return err
		}
	}
	return nil
}

func isLegacyAccessViewName(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, "resource_access_") || strings.HasPrefix(name, "admission_") ||
		strings.HasPrefix(name, "event_alias_") || name == "event_alias" || name == "event_aliases" || name == "event-alias"
}

func requireEmptyPrivateAccessLegacyCatalog(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) error {
	var name, kind string
	err := q.QueryRowContext(ctx, `SELECT name,type FROM (`+privateAccessLegacyObjectsSQL+`)
UNION SELECT s.name,s.type FROM sqlite_schema s JOIN ra_private_retirement_steps t
ON (s.tbl_name=t.object_name OR instr(lower(s.sql),lower(t.object_name))>0)
WHERE t.object_type IN ('table','view') AND s.type IN ('index','trigger','view') AND s.sql IS NOT NULL
ORDER BY type,name LIMIT 1`).Scan(&name, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("legacy access retirement cannot complete: %s %s remains in the SQLite catalog", kind, name)
}

func continuePrivateAccessDrop(ctx context.Context, db *sql.DB) (PrivateAccessDropResult, error) {
	var result PrivateAccessDropResult
	for {
		phase, err := privateAccessDropStep(ctx, db)
		if err != nil {
			return result, err
		}
		if phase == "reclaim" || phase == "complete" {
			break
		}
		if err := privateAccessDropCheckpoint(ctx, db, "PASSIVE"); err != nil {
			return result, err
		}
	}
	return reclaimPrivateAccessDrop(ctx, db)
}

func privateAccessDropStep(ctx context.Context, db *sql.DB) (string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var phase string
	if err := tx.QueryRowContext(ctx, `SELECT phase FROM ra_private_retirement WHERE singleton=1`).Scan(&phase); err != nil {
		return "", err
	}
	if phase == "reclaim" || phase == "complete" {
		return phase, nil
	}
	var object, kind string
	err = tx.QueryRowContext(ctx, `SELECT object_name,object_type FROM ra_private_retirement_steps
WHERE finished_at IS NULL AND (object_type IN ('trigger','view'))=(?='fenced')
ORDER BY object_type,object_name LIMIT 1`, phase).Scan(&object, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		next := "reclaim"
		if phase == "fenced" {
			next = "triggers_removed"
		} else if err := requireEmptyPrivateAccessLegacyCatalog(ctx, tx); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement SET phase=? WHERE singleton=1`, next); err != nil {
			return "", err
		}
		return next, tx.Commit()
	}
	if err != nil {
		return "", err
	}
	if kind == "table" {
		var approved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM (`+privateAccessLegacyObjectsSQL+`) WHERE name=? AND type='table')`, object).Scan(&approved); err != nil {
			return "", err
		}
		if !approved {
			return "", fmt.Errorf("retirement journal contains an unclassified legacy table %s", object)
		}
		empty, err := drainPrivateAccessDropTable(ctx, tx, object)
		if err != nil {
			return "", err
		}
		if !empty {
			return phase, tx.Commit()
		}
	}
	if _, err := tx.ExecContext(ctx, "DROP "+kind+" IF EXISTS "+quoteSQLiteIdent(object)); err != nil {
		return "", fmt.Errorf("retire legacy access %s %s: %w", kind, object, err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement_steps SET finished_at=CURRENT_TIMESTAMP WHERE object_name=?`, object); err != nil {
		return "", err
	}
	return phase, tx.Commit()
}

// Delete a bounded page before dropping the emptied B-tree. The remaining
// primary keys are the durable cursor, so a rolled back step repeats safely.
func drainPrivateAccessDropTable(ctx context.Context, tx *sql.Tx, table string) (bool, error) {
	var withoutRowID bool
	if err := tx.QueryRowContext(ctx, `SELECT wr FROM pragma_table_list WHERE schema='main' AND name=?`, table).
		Scan(&withoutRowID); err != nil {
		return false, err
	}
	key, err := privateAccessTableOrder(ctx, tx, table, withoutRowID)
	if err != nil {
		return false, err
	}
	name := quoteSQLiteIdent(table)
	result, err := tx.ExecContext(ctx, "DELETE FROM "+name+" WHERE ("+key+") IN (SELECT "+key+
		" FROM "+name+" ORDER BY "+key+" LIMIT ?)", privateAccessDropRowsPerStep)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n < privateAccessDropRowsPerStep, err
}

func reclaimPrivateAccessDrop(ctx context.Context, db *sql.DB) (PrivateAccessDropResult, error) {
	var result PrivateAccessDropResult
	if err := db.QueryRowContext(ctx, `SELECT phase,database_before,user_data_before FROM ra_private_retirement WHERE singleton=1`).
		Scan(&result.Phase, &result.DatabaseBefore, &result.UserDataBytes); err != nil {
		return result, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return result, err
	}
	executor := &sqliteIncrementalVacuumExecutor{conn: conn}
	defer executor.Close(ctx)
	config := incrementalVacuumConfig{enabled: true, pages: defaultIncrementalVacuumPages, busyTimeout: defaultIncrementalVacuumBusyTimeout}
	stats, err := readIncrementalVacuumStats(ctx, conn)
	if err != nil {
		return result, err
	}
	if result.Phase != "complete" {
		for step := 0; step < 16 && config.shouldReclaim(stats); step++ {
			reclaimed, err := executor.Reclaim(ctx, config)
			if err != nil {
				return result, err
			}
			stats = reclaimed.stats
			result.ReclaimSteps++
			if err := privateAccessDropCheckpoint(ctx, conn, "PASSIVE"); err != nil {
				return result, err
			}
		}
		if !config.shouldReclaim(stats) {
			if err := finishPrivateAccessDrop(ctx, conn); err != nil {
				return result, err
			}
			result.Phase = "complete"
			stats, err = readIncrementalVacuumStats(ctx, conn)
			if err != nil {
				return result, err
			}
		}
	}
	if result.Phase == "complete" {
		if err := privateAccessDropCheckpoint(ctx, conn, "TRUNCATE"); err != nil {
			return result, err
		}
		if err := requireEmptyPrivateAccessLegacyCatalog(ctx, conn); err != nil {
			return result, err
		}
	}
	result.Complete = result.Phase == "complete"
	result.DatabaseAfter = stats.pageCount * stats.pageSize
	result.FreelistBytes = stats.freelistCount * stats.pageSize
	result.ReclaimUnavailable = stats.autoVacuum != 2 && stats.freelistCount > 0
	if result.DatabaseAfter > 0 {
		result.UserDataShare = float64(result.UserDataBytes) / float64(result.DatabaseAfter)
	}
	return result, nil
}

func finishPrivateAccessDrop(ctx context.Context, conn *sql.Conn) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireEmptyPrivateAccessLegacyCatalog(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement SET phase='complete' WHERE singleton=1`); err != nil {
		return err
	}
	return tx.Commit()
}

func privateAccessDropCheckpoint(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, mode string) error {
	var busy, log, checkpointed int
	if err := q.QueryRowContext(ctx, "PRAGMA wal_checkpoint("+mode+")").Scan(&busy, &log, &checkpointed); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("workspace WAL checkpoint is busy; stop other workspace readers and rerun drop")
	}
	return nil
}
