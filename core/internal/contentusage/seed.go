package contentusage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"agent-nexus-core/internal/sqliteutil"
)

// Pending lists accounted tables whose base has not been measured yet.
func Pending(ctx context.Context, q Querier) ([]string, error) {
	exists, err := tableExists(ctx, q, CountersTable)
	if err != nil || !exists {
		return nil, err
	}
	return queryStrings(ctx, q, `SELECT table_name FROM workspace_usage_counters WHERE base_bytes IS NULL ORDER BY table_name`)
}

// seedAfterScan is a test seam between the snapshot scan and the base write.
var seedAfterScan func(table string)

// SeedResult describes one completed seed.
type SeedResult struct {
	Table        string
	Seeded       bool
	Bytes, Rows  int64
	Scan, Commit time.Duration
}

// Seed measures one unseeded table online. The table's delta and its full scan
// are read from one read-only snapshot, so base = total - delta_at_snapshot,
// and later trigger deltas keep base + delta exact. The base is written by a
// short conditional update that never overwrites a reset or a concurrent seed.
// Seed holds no write lock while scanning.
func Seed(ctx context.Context, db *sql.DB, table string) (out SeedResult, err error) {
	out = SeedResult{Table: table}
	if !accounted(table) {
		return out, errors.New("unsupported accounting table")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var hash string
	var deltaBytes, deltaRows int64
	var base sql.NullInt64
	// This first read starts the snapshot shared by the scan below.
	err = tx.QueryRowContext(ctx, `SELECT columns_hash,delta_bytes,delta_rows,base_bytes FROM workspace_usage_counters WHERE table_name=?`, table).Scan(&hash, &deltaBytes, &deltaRows, &base)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if base.Valid {
		out.Seeded = true
		return out, nil
	}
	a, ok, err := describe(ctx, tx, table)
	if err != nil || !ok || a.hash != hash {
		// Install owns resets; a mismatched snapshot must not seed.
		return out, err
	}
	start := time.Now()
	var total, rows int64
	if err = tx.QueryRowContext(ctx, a.scanSQL()).Scan(&total, &rows); err != nil {
		return out, err
	}
	out.Scan = time.Since(start)
	if seedAfterScan != nil {
		seedAfterScan(table)
	}
	if err = tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return out, err
	}
	out.Bytes, out.Rows = total, rows
	start = time.Now()
	defer func() { out.Commit = time.Since(start) }()
	for attempt := 0; ; attempt++ {
		var done bool
		done, err = writeSeed(ctx, db, table, hash, total-deltaBytes, rows-deltaRows)
		if err == nil {
			out.Seeded = done
			return out, nil
		}
		if attempt >= 200 || ctx.Err() != nil {
			return out, err
		}
		// Foreground writers keep priority; retry the tiny update shortly.
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-time.After(time.Duration(min(attempt+1, 20)) * 25 * time.Millisecond):
		}
	}
}

func writeSeed(ctx context.Context, db *sql.DB, table, hash string, baseBytes, baseRows int64) (bool, error) {
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunkWithBusyWait(ctx, db, 50*time.Millisecond)
	if err != nil {
		return false, err
	}
	defer cleanup()
	result, err := tx.ExecContext(ctx, `UPDATE workspace_usage_counters SET base_bytes=?,base_rows=? WHERE table_name=? AND base_bytes IS NULL AND columns_hash=?`, baseBytes, baseRows, table, hash)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, tx.Commit()
}

// SeedPendingInTx measures every unseeded table inside the caller's write
// transaction. Only a freshly created workspace calls it: its tables hold at
// most a few bootstrap rows, so enforcement is exact from the first request.
// Upgraded workspaces leave non-empty tables to the online seeder.
func SeedPendingInTx(ctx context.Context, tx Database) error {
	pending, err := Pending(ctx, tx)
	if err != nil {
		return err
	}
	for _, table := range pending {
		a, ok, err := describe(ctx, tx, table)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		var total, rows int64
		if err = tx.QueryRowContext(ctx, a.scanSQL()).Scan(&total, &rows); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE workspace_usage_counters SET base_bytes=?-delta_bytes,base_rows=?-delta_rows WHERE table_name=? AND base_bytes IS NULL AND columns_hash=?`, total, rows, table, a.hash); err != nil {
			return err
		}
	}
	return nil
}
