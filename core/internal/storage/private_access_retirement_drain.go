package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

// privateAccessDrainConfig bounds the resumable drain. Batches adapt so each
// write transaction takes roughly target (a fixed 512-row batch would take
// hours on a multi-GiB ledger). The WAL is checkpointed whenever it passes
// walCap, and every checkpoint returns up to vacuumPages free pages to the
// file system through incremental vacuum, so the database shrinks during the
// drain without a full VACUUM (which needs a second copy of the database).
type privateAccessDrainConfig struct {
	PrivateAccessDropOptions
	targetLow, targetHigh time.Duration
	minBatch, maxBatch    int
	walCap                int64
	vacuumPages           int
}

var defaultPrivateAccessDrain = privateAccessDrainConfig{
	targetLow: 250 * time.Millisecond, targetHigh: 500 * time.Millisecond,
	minBatch: 512, maxBatch: 50000,
	walCap:      128 << 20,
	vacuumPages: 16384,
}

// privateAccessDrainHook lets tests interrupt the drain after a committed step.
var privateAccessDrainHook func(step int) error

// PrivateAccessDropResult reports one drop run. A rerun resumes from the
// journal; Complete is true only when every phase has finished.
type PrivateAccessDropResult struct {
	Phase              string `json:"phase"`
	Complete           bool   `json:"complete"`
	DatabaseBefore     int64  `json:"database_bytes_before"`
	DatabaseAfter      int64  `json:"database_bytes_after"`
	DeferredReclaim    bool   `json:"deferred_reclaim,omitempty"`
	FreelistBytes      int64  `json:"freelist_bytes"`
	RowsDeleted        int64  `json:"rows_deleted"`
	AtomBodiesDeleted  int64  `json:"atom_bodies_deleted"`
	Transactions       int    `json:"transactions"`
	Checkpoints        int    `json:"checkpoints"`
	VacuumedPages      int64  `json:"vacuumed_pages"`
	AutoVacuum         int    `json:"auto_vacuum"`
	ReclaimUnavailable bool   `json:"incremental_reclaim_unavailable,omitempty"`
}

type privateAccessDrainer struct {
	conn   *sql.Conn
	path   string
	config privateAccessDrainConfig
	batch  int
	result *PrivateAccessDropResult
	steps  int
}

// continuePrivateAccessRetirement runs the drain, atom-body GC and reclaim
// phases from wherever the journal says the previous run stopped.
func continuePrivateAccessRetirement(ctx context.Context, db *sql.DB, path string, config privateAccessDrainConfig) (PrivateAccessDropResult, error) {
	result := PrivateAccessDropResult{DeferredReclaim: config.DeferReclaim}
	conn, err := db.Conn(ctx)
	if err != nil {
		return result, err
	}
	defer conn.Close()
	if err := conn.QueryRowContext(ctx, `SELECT database_before FROM ra_private_retirement WHERE singleton=1`).Scan(&result.DatabaseBefore); err != nil {
		return result, err
	}
	d := &privateAccessDrainer{conn: conn, path: path, config: config, batch: config.minBatch, result: &result}
	for {
		phase, err := readPrivateAccessRetirementPhase(ctx, conn)
		if err != nil {
			return result, err
		}
		result.Phase = phase
		switch phase {
		case "draining":
			err = d.drainTables(ctx)
		case "atoms":
			err = d.collectAtomBodies(ctx)
		case "reclaim":
			err = d.reclaim(ctx)
		case "complete":
			return result, d.finish(ctx)
		default:
			return result, fmt.Errorf("legacy access retirement is in unexpected phase %q", phase)
		}
		if err != nil {
			return result, err
		}
	}
}

func (d *privateAccessDrainer) setPhase(ctx context.Context, tx *sql.Tx, phase string) error {
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement SET phase=? WHERE singleton=1`, phase)
	return err
}

// committed runs after every committed step: it records the transaction,
// lets a test interrupt, and checkpoints once the WAL passes its cap.
func (d *privateAccessDrainer) committed(ctx context.Context) error {
	d.result.Transactions++
	d.steps++
	if privateAccessDrainHook != nil {
		if err := privateAccessDrainHook(d.steps); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if walBytes(d.path) > d.config.walCap {
		return d.checkpointAndVacuum(ctx, d.config.vacuumPages)
	}
	return nil
}

// adapt scales the next batch toward the target transaction time.
func (d *privateAccessDrainer) adapt(elapsed time.Duration, full bool) {
	switch {
	case elapsed > d.config.targetHigh:
		d.batch = max(d.config.minBatch, d.batch/2)
	case full && elapsed < d.config.targetLow:
		d.batch = min(d.config.maxBatch, d.batch*2)
	}
}

func (d *privateAccessDrainer) drainTables(ctx context.Context) error {
	var fallback string
	for {
		tx, err := d.conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		var table string
		err = tx.QueryRowContext(ctx, `SELECT object_name FROM ra_private_retirement_steps WHERE finished_at IS NULL ORDER BY object_name LIMIT 1`).Scan(&table)
		if errors.Is(err, sql.ErrNoRows) {
			err = d.setPhase(ctx, tx, "atoms")
			if err == nil {
				err = tx.Commit()
			}
			tx.Rollback()
			return err
		}
		if err == nil && d.config.DirectDrop && table != fallback {
			var eligible bool
			eligible, err = canDirectDrop(ctx, tx, table)
			if err == nil && eligible {
				if _, dropErr := tx.ExecContext(ctx, "DROP TABLE IF EXISTS main."+quoteSQLiteIdent(table)); dropErr != nil {
					// Retry in a fresh transaction only after a clean rollback.
					if rollbackErr := tx.Rollback(); rollbackErr != nil {
						return errors.Join(dropErr, rollbackErr)
					}
					if ctx.Err() != nil {
						return ctx.Err()
					}
					fallback = table
					continue
				}
				if err := finishPrivateAccessTable(ctx, tx, table, 0); err != nil {
					tx.Rollback()
					return err
				}
				if err := privateAccessCheckpoint(ctx, d.conn); err != nil {
					return err
				}
				d.result.Checkpoints++
				if err := d.committed(ctx); err != nil {
					return err
				}
				continue
			}
			fallback = table
		}
		if err == nil {
			err = d.drainStep(ctx, tx, table)
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("drain legacy access table %s: %w", table, err)
		}
		if err := d.committed(ctx); err != nil {
			return err
		}
	}
}

// Even a still-pending legacy child prevents a direct drop. Never reorder
// the journal or bypass the fence's classification of external references.
func canDirectDrop(ctx context.Context, tx *sql.Tx, table string) (bool, error) {
	if !privateAccessRetiredTable(table) {
		return false, nil
	}
	exists, err := sqliteTableExists(ctx, tx, table)
	if err != nil || !exists {
		return false, err
	}
	var referenced bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM main.sqlite_schema AS s JOIN pragma_foreign_key_list(s.name, 'main') AS fk
		WHERE s.type='table' AND s.name<>?1 AND fk."table"=?1 COLLATE NOCASE)`, table).Scan(&referenced)
	return !referenced, err
}

// drainStep deletes one adaptive batch from the front of the table's key
// order. The remaining rows are the durable cursor, so an interrupted step
// rolls back and repeats. An emptied table is dropped in the same commit.
func (d *privateAccessDrainer) drainStep(ctx context.Context, tx *sql.Tx, table string) error {
	if !privateAccessRetiredTable(table) {
		return fmt.Errorf("retirement journal names %s, which is not a retired legacy table", table)
	}
	exists, err := sqliteTableExists(ctx, tx, table)
	if err != nil {
		return err
	}
	var deleted int64
	if exists {
		var withoutRowID bool
		if err := tx.QueryRowContext(ctx, `SELECT wr FROM pragma_table_list WHERE schema='main' AND name=?`, table).Scan(&withoutRowID); err != nil {
			return err
		}
		key, err := privateAccessTableOrder(ctx, tx, table, withoutRowID)
		if err != nil {
			return err
		}
		name := quoteSQLiteIdent(table)
		started := time.Now()
		res, err := tx.ExecContext(ctx, "DELETE FROM "+name+" WHERE ("+key+") IN (SELECT "+key+" FROM "+name+" ORDER BY "+key+" LIMIT ?)", d.batch)
		if err != nil {
			return err
		}
		if deleted, err = res.RowsAffected(); err != nil {
			return err
		}
		d.result.RowsDeleted += deleted
		full := deleted == int64(d.batch)
		if full {
			if _, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement_steps SET rows_deleted=rows_deleted+? WHERE object_name=?`, deleted, table); err != nil {
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			d.adapt(time.Since(started), true)
			return nil
		}
		if _, err := tx.ExecContext(ctx, "DROP TABLE "+name); err != nil {
			return err
		}
		d.adapt(time.Since(started), false)
	}
	return finishPrivateAccessTable(ctx, tx, table, deleted)
}

func finishPrivateAccessTable(ctx context.Context, tx *sql.Tx, table string, deleted int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement_steps SET rows_deleted=rows_deleted+?,finished_at=CURRENT_TIMESTAMP WHERE object_name=?`, deleted, table); err != nil {
		return err
	}
	return tx.Commit()
}

// collectAtomBodies deletes stored atom bodies nothing references any more,
// in adaptive key-range pages whose cursor commits with each page.
func (d *privateAccessDrainer) collectAtomBodies(ctx context.Context) error {
	present, err := sqliteTableExists(ctx, d.conn, "resource_access_atom_bodies")
	if err != nil {
		return err
	}
	hasManifest := false
	if present {
		if hasManifest, err = sqliteTableExists(ctx, d.conn, "card_update_manifest_nodes"); err != nil {
			return err
		}
		if _, err := d.conn.ExecContext(ctx, privateAccessRetainedBodiesSQL()); err != nil {
			return fmt.Errorf("collect retained atom bodies: %w", err)
		}
		defer d.conn.ExecContext(context.WithoutCancel(ctx), `DROP TABLE IF EXISTS temp.ra_private_retained_bodies`)
	}
	gc := privateAccessAtomBodyGCQuery(hasManifest)
	for {
		tx, err := d.conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		done, err := d.atomBodyStep(ctx, tx, present, gc)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("collect unreferenced atom bodies: %w", err)
		}
		if done {
			return nil
		}
		if err := d.committed(ctx); err != nil {
			return err
		}
	}
}

func (d *privateAccessDrainer) atomBodyStep(ctx context.Context, tx *sql.Tx, present bool, gc string) (bool, error) {
	var after []byte
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(atom_cursor,x'') FROM ra_private_retirement WHERE singleton=1`).Scan(&after); err != nil {
		return false, err
	}
	var end []byte
	if present {
		if err := tx.QueryRowContext(ctx, `SELECT max(k) FROM (SELECT atom_key k FROM resource_access_atom_bodies WHERE atom_key>?1 ORDER BY atom_key LIMIT ?2)`,
			after, d.batch).Scan(&end); err != nil {
			return false, err
		}
	}
	if end == nil {
		if err := d.setPhase(ctx, tx, "reclaim"); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	started := time.Now()
	res, err := tx.ExecContext(ctx, gc, after, end)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	d.result.AtomBodiesDeleted += n
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement SET atom_cursor=? WHERE singleton=1`, end); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	d.adapt(time.Since(started), true)
	return false, nil
}

// reclaim returns every free page to the file system in bounded steps and
// truncates the WAL, then records completion.
func (d *privateAccessDrainer) reclaim(ctx context.Context) error {
	for !d.config.DeferReclaim {
		stats, err := readIncrementalVacuumStats(ctx, d.conn)
		if err != nil {
			return err
		}
		if stats.autoVacuum != 2 || stats.freelistCount == 0 {
			break
		}
		if err := d.checkpointAndVacuum(ctx, d.config.vacuumPages); err != nil {
			return err
		}
		after, err := readIncrementalVacuumStats(ctx, d.conn)
		if err != nil {
			return err
		}
		if after.freelistCount >= stats.freelistCount {
			break // nothing more SQLite will move
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if err := privateAccessCheckpoint(ctx, d.conn); err != nil {
		return err
	}
	tx, err := d.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireNoPrivateAccessLegacyReferences(ctx, tx, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_retirement SET phase='complete',finished_at=CURRENT_TIMESTAMP WHERE singleton=1`); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *privateAccessDrainer) finish(ctx context.Context) error {
	if err := privateAccessCheckpoint(ctx, d.conn); err != nil {
		return err
	}
	stats, err := readIncrementalVacuumStats(ctx, d.conn)
	if err != nil {
		return err
	}
	d.result.Complete = true
	d.result.AutoVacuum = stats.autoVacuum
	d.result.FreelistBytes = stats.freelistCount * stats.pageSize
	d.result.ReclaimUnavailable = stats.autoVacuum != 2 && stats.freelistCount > 0
	if info, err := os.Stat(d.path); err == nil {
		d.result.DatabaseAfter = info.Size()
	}
	return nil
}

// checkpointAndVacuum truncates the WAL, frees up to pages pages at the end
// of the file, and truncates the WAL again so the shrink reaches the disk.
func (d *privateAccessDrainer) checkpointAndVacuum(ctx context.Context, pages int) error {
	if err := privateAccessCheckpoint(ctx, d.conn); err != nil {
		return err
	}
	d.result.Checkpoints++
	if d.config.DeferReclaim {
		return nil
	}
	stats, err := readIncrementalVacuumStats(ctx, d.conn)
	if err != nil || stats.autoVacuum != 2 || stats.freelistCount == 0 {
		return err
	}
	if err := vacuumPages(ctx, d.conn, pages); err != nil {
		return fmt.Errorf("incremental vacuum: %w", err)
	}
	after, err := readIncrementalVacuumStats(ctx, d.conn)
	if err != nil {
		return err
	}
	d.result.VacuumedPages += max(0, stats.freelistCount-after.freelistCount)
	return privateAccessCheckpoint(ctx, d.conn)
}

func privateAccessCheckpoint(ctx context.Context, q queryRower) error {
	var busy, log, checkpointed int
	if err := q.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &log, &checkpointed); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("workspace WAL checkpoint is busy; stop every workspace reader and rerun drop")
	}
	return nil
}

func walBytes(path string) int64 {
	info, err := os.Stat(path + "-wal")
	if err != nil {
		return 0
	}
	return info.Size()
}
