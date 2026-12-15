package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"time"

	"agent-nexus-core/internal/sqliteutil"
)

const (
	defaultIncrementalVacuumMinFreelistBytes   int64 = 64 * 1024 * 1024
	defaultIncrementalVacuumThresholdCapBytes  int64 = 256 * 1024 * 1024
	defaultIncrementalVacuumMinFreelistPercent       = 10
	defaultIncrementalVacuumMaxFreelistPages   int64 = 262144
	onlineVacuumBatchPages                           = 16
	defaultIncrementalVacuumPages                    = 512
	maxAdaptiveVacuumPages                           = 4096
	incrementalVacuumTickBudget                      = time.Second
	maxIncrementalVacuumPages                        = 65536
	defaultIncrementalVacuumBusyTimeout              = 250 * time.Millisecond
)

// incrementalVacuumConfig bounds online space reclamation. It only acts on
// databases built with auto_vacuum=INCREMENTAL; auto_vacuum=NONE is a no-op.
type incrementalVacuumConfig struct {
	enabled            bool
	minFreelistBytes   int64
	maxFreelistPages   int64
	minFreelistPercent int
	thresholdCapBytes  int64
	pages              int
	adaptive           bool
	busyTimeout        time.Duration
}

type incrementalVacuumStats struct {
	autoVacuum    int
	pageSize      int64
	pageCount     int64
	freelistCount int64
}

// A single SQLite step can scan a large freelist while holding the writer.
// The tick deadline alone cannot bound that work.
func (c incrementalVacuumConfig) oversized(stats incrementalVacuumStats) bool {
	return stats.autoVacuum == 2 && c.maxFreelistPages > 0 && stats.freelistCount > c.maxFreelistPages
}

func (c incrementalVacuumConfig) shouldReclaim(stats incrementalVacuumStats) bool {
	if !c.enabled || stats.autoVacuum != 2 || stats.pageSize <= 0 || stats.freelistCount <= 0 || c.oversized(stats) {
		return false
	}
	freelistBytes := stats.freelistCount * stats.pageSize
	if freelistBytes < c.minFreelistBytes {
		return false
	}
	if c.thresholdCapBytes > 0 && freelistBytes >= c.thresholdCapBytes {
		return true
	}
	return stats.freelistCount*100 >= stats.pageCount*int64(c.minFreelistPercent)
}

type incrementalVacuumResult struct {
	stats          incrementalVacuumStats
	freelistBefore int64
	reclaimed      int64
	skipped        bool
}

type incrementalVacuumExecutor interface {
	Reclaim(ctx context.Context, config incrementalVacuumConfig) (incrementalVacuumResult, error)
	Close(ctx context.Context) error
}

type sqliteIncrementalVacuumExecutor struct {
	conn *sql.Conn
}

func (e *sqliteIncrementalVacuumExecutor) Reclaim(ctx context.Context, config incrementalVacuumConfig) (incrementalVacuumResult, error) {
	var result incrementalVacuumResult
	ctx, cancel := context.WithTimeout(ctx, incrementalVacuumTickBudget)
	defer cancel()
	restore, err := sqliteutil.SetConnectionBusyTimeout(ctx, e.conn, config.busyTimeout)
	if err != nil {
		return result, err
	}
	defer restore()
	before, err := readIncrementalVacuumStats(ctx, e.conn)
	if err != nil {
		return result, err
	}
	result.stats = before
	result.freelistBefore = before.freelistCount
	if !config.shouldReclaim(before) {
		result.skipped = true
		return result, nil
	}
	// Release the write lock between small batches, even with a large
	// configured tick budget. Offline callers retain their own batch size.
	for left := min(int64(config.pages), before.freelistCount); left > 0; {
		batch := min(left, onlineVacuumBatchPages)
		if err := vacuumPages(ctx, e.conn, int(batch)); err != nil {
			return result, err
		}
		left -= batch
	}
	after, err := readIncrementalVacuumStats(ctx, e.conn)
	if err != nil {
		return result, err
	}
	result.stats = after
	result.reclaimed = before.freelistCount - after.freelistCount
	if result.reclaimed < 0 {
		result.reclaimed = 0
	}
	return result, nil
}

func nextVacuumPageBudget(pages int, reclaimed int64, elapsed time.Duration, err error) int {
	switch {
	case elapsed > incrementalVacuumTickBudget/2:
		return max(1, pages/2)
	case err == nil && reclaimed >= int64(pages) && elapsed < incrementalVacuumTickBudget/4:
		return min(maxAdaptiveVacuumPages, pages*2)
	default:
		return pages
	}
}

func vacuumPages(ctx context.Context, conn *sql.Conn, pages int) error {
	rows, err := conn.QueryContext(ctx, fmt.Sprintf("PRAGMA incremental_vacuum(%d)", pages))
	if err != nil {
		return err
	}
	defer rows.Close()
	// SQLite frees one page per result row. Stepping once, as Exec does,
	// ignores the rest of the configured page budget.
	for ctx.Err() == nil && rows.Next() {
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return rows.Err()
}

func (e *sqliteIncrementalVacuumExecutor) Close(ctx context.Context) error {
	// A canceled tick must not return a connection whose context is already
	// done to the pool; mark it bad so database/sql discards it instead.
	if ctx.Err() != nil {
		_ = e.conn.Raw(func(any) error { return driver.ErrBadConn })
	}
	return e.conn.Close()
}

func readIncrementalVacuumStats(ctx context.Context, conn *sql.Conn) (incrementalVacuumStats, error) {
	var stats incrementalVacuumStats
	if err := conn.QueryRowContext(ctx, `PRAGMA auto_vacuum`).Scan(&stats.autoVacuum); err != nil {
		return stats, err
	}
	if err := conn.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&stats.pageSize); err != nil {
		return stats, err
	}
	if err := conn.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&stats.pageCount); err != nil {
		return stats, err
	}
	if err := conn.QueryRowContext(ctx, `PRAGMA freelist_count`).Scan(&stats.freelistCount); err != nil {
		return stats, err
	}
	return stats, nil
}
