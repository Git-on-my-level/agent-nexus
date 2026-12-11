package storage

import (
	"context"
	"log"
	"time"

	"agent-nexus-core/internal/contentusage"
)

// InitializeUsageTracking covers optional module tables before workers start.
// With every billed column set unchanged it performs no DDL and reads no rows.
func (w *Workspace) InitializeUsageTracking(ctx context.Context) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = contentusage.Install(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// seedFreshUsageCounters measures a newly created workspace's few bootstrap
// rows, so quota enforcement is exact before its first request.
func (w *Workspace) seedFreshUsageCounters(ctx context.Context) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = contentusage.SeedPendingInTx(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// usageSeedPoll is how often seeding rechecks a pinned WAL or retries a failure.
var usageSeedPoll = 5 * time.Second

// RunUsageSeeding measures unseeded usage counters after the server listens.
// It scans one table per read snapshot, never while the WAL is pinned, and
// writes each base with a short nonblocking maintenance transaction.
func (w *Workspace) RunUsageSeeding(ctx context.Context) {
	if w == nil || w.db == nil {
		return
	}
	logged := false
	for ctx.Err() == nil {
		pending, err := contentusage.Pending(ctx, w.db)
		if err == nil && len(pending) == 0 {
			if logged {
				log.Printf("usage_seed complete")
			}
			return
		}
		progress := false
		if err == nil {
			if !logged {
				log.Printf("usage_seed start tables=%d", len(pending))
				logged = true
			}
			for _, table := range pending {
				if !w.waitForUnpinnedWAL(ctx) {
					return
				}
				result, seedErr := contentusage.Seed(ctx, w.db, table)
				if seedErr != nil {
					err = seedErr
					if ctx.Err() == nil {
						log.Printf("usage_seed table=%s retry: %v", table, seedErr)
					}
					break
				}
				progress = progress || result.Seeded
				log.Printf("usage_seed table=%s seeded=%t rows=%d scan_ms=%d commit_ms=%d", table, result.Seeded, result.Rows, result.Scan.Milliseconds(), result.Commit.Milliseconds())
			}
		}
		if err == nil && progress {
			continue
		}
		// A failed scan or a table awaiting reinstall must not spin.
		select {
		case <-ctx.Done():
			return
		case <-time.After(usageSeedPoll):
		}
	}
}

// A long seed snapshot would extend a pinned WAL; wait until it drains.
func (w *Workspace) waitForUnpinnedWAL(ctx context.Context) bool {
	for w.walWatchdog != nil && w.walWatchdog.lastPinned.Load() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(usageSeedPoll):
		}
	}
	return ctx.Err() == nil
}
