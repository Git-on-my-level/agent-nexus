package storage

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"agent-nexus-core/internal/loopstats"
	"agent-nexus-core/internal/sqliteutil"
)

const eventAliasBatchSize = 8

// RebuildEventAliasBatch visits at most one page. The existing event edges
// remain authoritative until the membership and its exact edges commit with
// their removal. Deletion by atom keeps unrelated and historical edges intact.
func RebuildEventAliasBatch(ctx context.Context, db *sql.DB) (done bool, visited int, err error) {
	ctx, finish := loopstats.Start(ctx, "event_alias_backfill")
	defer finish()
	active, err := sqliteTableExists(ctx, db, eventAliasState)
	if err != nil || !active {
		return !active, 0, err
	}
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, db)
	if err != nil {
		return false, 0, err
	}
	defer cleanup()
	active, err = sqliteTableExists(ctx, tx, eventAliasState)
	if err != nil || !active {
		return !active, 0, err
	}
	var after, upper any
	err = tx.QueryRowContext(ctx, `SELECT after_id,upper_id FROM `+eventAliasState).Scan(&after, &upper)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, 0, err
	}

	var ids []any
	if upper != nil {
		ids, err = eventAliasPage(ctx, tx, after, upper)
		if err != nil {
			return false, 0, err
		}
	}
	attach := eventAliasAttachSQL("r.", "events r, ", "r.id=?", true)
	prune := `DELETE FROM resource_access_edges WHERE source_kind='event' AND source_id=?
		 AND ref_external=0 AND target_ref IN (` + eventAliasAtomsSQL("?") + ")"
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, attach, id); err != nil {
			return false, 0, err
		}
		if _, err := tx.ExecContext(ctx, prune, id, id); err != nil {
			return false, 0, err
		}
	}
	done = len(ids) < eventAliasBatchSize
	if done {
		_, err = tx.ExecContext(ctx, `DROP TABLE `+eventAliasState)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE `+eventAliasState+` SET after_id=? WHERE singleton=1`, ids[len(ids)-1])
	}
	if err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	loopstats.Rows(ctx, len(ids))
	return done, len(ids), nil
}

func eventAliasPage(ctx context.Context, tx *sql.Tx, after, upper any) ([]any, error) {
	q, args := `SELECT id FROM events WHERE id<=?`, []any{upper}
	if after != nil {
		q += ` AND id>?`
		args = append(args, after)
	}
	rows, err := tx.QueryContext(ctx, q+` ORDER BY id LIMIT ?`, append(args, eventAliasBatchSize)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []any
	for rows.Next() {
		var id any
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// RunEventAliasMaintenance drains the historical projection cooperatively.
// Busy writers defer it and cancellation rolls back an unfinished transaction.
func RunEventAliasMaintenance(ctx context.Context, db *sql.DB, onError func()) {
	delay := time.Second
	start, lastReport := time.Now(), time.Now()
	var visited int
	for compactMigrationWait(ctx, delay) {
		batchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		done, n, err := RebuildEventAliasBatch(batchCtx, db)
		cancel()
		switch {
		case err == nil:
			visited += n
			if visited > 0 && (done || time.Since(lastReport) >= 5*time.Second) {
				log.Printf("event_alias_backfill visited=%d elapsed=%s done=%t", visited, time.Since(start).Round(time.Millisecond), done)
				lastReport = time.Now()
			}
			if done {
				return
			}
			delay = 50 * time.Millisecond
		case compactMigrationRetryable(err):
			delay = 250 * time.Millisecond
		default:
			if ctx.Err() == nil && onError != nil {
				onError()
			}
			delay = time.Minute
		}
	}
}
