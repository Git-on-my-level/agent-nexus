package storage

import (
	"context"
	"database/sql"
	"time"
)

const (
	privateAccessWorkBudget  = 20 * time.Millisecond
	privateAccessWriterYield = 200 * time.Millisecond
)

// RunPrivateAccessMaintenance interleaves short commits. A separate SQLite
// connection samples data_version around the yield, so commits within our own
// slice do not count as foreground work. A busy writer reservation yields too.
func (w *Workspace) RunPrivateAccessMaintenance(ctx context.Context, onError func(error)) {
	var observer *sql.Conn
	closeObserver := func() {
		if observer != nil {
			_ = observer.Close()
			observer = nil
		}
	}
	defer closeObserver()
	version := func() int64 {
		if observer == nil {
			return -1
		}
		var current int64
		if err := observer.QueryRowContext(ctx, "PRAGMA data_version").Scan(&current); err != nil {
			return -1
		}
		return current
	}
	var worker privateAccessWorker
	delay := time.Second
	var baseline int64
	for compactMigrationWait(ctx, delay) {
		now := time.Now()
		current := version()
		if current < 0 || baseline != current {
			worker.yieldUntil = now.Add(time.Second)
		}
		idle, err := worker.workSlice(ctx, w)
		// Keep one session only while there is work to interleave. Idle
		// workspaces check their pending row from the ordinary pool.
		if err == nil && !idle && observer == nil {
			if max := w.db.Stats().MaxOpenConnections; max == 0 || max > 2 {
				observer, _ = w.db.Conn(ctx)
			}
		}
		switch {
		case err == nil && idle:
			closeObserver()
			delay = time.Second
		case err == nil && time.Now().Before(worker.yieldUntil):
			delay = privateAccessWriterYield
		case err == nil:
			delay = privateAccessWorkBudget
		case compactMigrationRetryable(err):
			worker.yieldUntil = time.Now().Add(time.Second)
			delay = privateAccessWriterYield
		default:
			closeObserver()
			if ctx.Err() == nil && onError != nil {
				onError(err)
			}
			delay = time.Minute
		}
		baseline = version()
	}
}

type privateAccessWorker struct {
	scanPages      int
	provenanceDone bool
	yieldUntil     time.Time
}

func (worker *privateAccessWorker) workSlice(ctx context.Context, w *Workspace) (bool, error) {
	const scansPerProvenancePage = 8
	deadline := time.Now().Add(privateAccessWorkBudget)
	scanIdle := false
	for {
		var err error
		if !worker.provenanceDone && (scanIdle || worker.scanPages >= scansPerProvenancePage) {
			worker.provenanceDone, err = w.MaintainPrivateAccessProvenanceBatch(ctx)
			worker.scanPages = 0
		} else {
			scanIdle, err = w.MaintainPrivateAccessBatch(ctx)
			if !scanIdle && !worker.provenanceDone {
				worker.scanPages++
			}
		}
		idle := scanIdle && worker.provenanceDone
		if err != nil || idle || !time.Now().Before(deadline) {
			return idle, err
		}
	}
}
