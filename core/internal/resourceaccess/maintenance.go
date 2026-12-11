package resourceaccess

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"agent-nexus-core/internal/requesttiming"
	"agent-nexus-core/internal/sqliteutil"
)

// BeginMaintenanceChunk retains the scoped transaction wrapper while using the
// shared pinned-connection, nonblocking SQLite maintenance protocol.
func (d *DB) BeginMaintenanceChunk(ctx context.Context) (*Tx, func(), error) {
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, d.raw)
	if err != nil {
		return nil, nil, err
	}
	return &Tx{raw: tx}, cleanup, nil
}

// ErrReadOnlyTransaction rejects a write attempted through ReadTransaction.
var ErrReadOnlyTransaction = errors.New("write attempted in a read-only transaction")

// ReadTransaction runs read-only work on one SQLite snapshot through the same
// scoped transaction API as a write. It never takes the writer. Database-level
// reads bound to ctx use the same snapshot; any write through tx fails.
func (d *DB) ReadTransaction(ctx context.Context, run func(context.Context, *Tx) error) error {
	raw, err := d.raw.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer raw.Rollback()
	bound := context.WithValue(ctx, pinnedReadKey{}, pinnedRead{d.raw, raw})
	return run(bound, &Tx{raw: raw, readOnly: true})
}

// MaintenanceWriteTransaction is WriteTransaction for background maintenance.
// It acquires the writer through the nonblocking maintenance protocol, waiting
// at most wait (capped at 50ms) on a pinned connection, so foreground requests
// keep priority: on contention it returns SQLITE_BUSY for a later retry instead
// of queueing for the serving busy timeout. Nested BeginTx calls become
// savepoints and completion hooks run exactly as in WriteTransaction.
func (d *DB) MaintenanceWriteTransaction(ctx context.Context, wait time.Duration, run func(context.Context, *Tx) error) error {
	if bound, ok := ctx.Value(writeTransactionKey{}).(writeTransaction); ok && bound.db == d.raw {
		return d.WriteTransaction(ctx, run)
	}
	endWait := requesttiming.Phase(ctx, "writer_wait")
	raw, cleanup, err := sqliteutil.BeginMaintenanceChunkWithBusyWait(ctx, d.raw, wait)
	endWait()
	if err != nil {
		return err
	}
	hooks := &completionHooks{}
	committed := false
	endHold := requesttiming.Phase(ctx, "writer_hold")
	defer func() {
		cleanup()
		endHold()
		hooks.run(ctx, committed)
	}()
	bound := context.WithValue(ctx, writeTransactionKey{}, writeTransaction{d.raw, raw, hooks})
	if err := run(bound, &Tx{raw: raw, afterWrite: d.afterWrite}); err != nil {
		return err
	}
	endCommit := requesttiming.Phase(ctx, "commit")
	err = raw.Commit()
	endCommit()
	if err != nil {
		return err
	}
	committed = true
	return nil
}

// ReadOnly reports whether t came from ReadTransaction.
func (t *Tx) ReadOnly() bool { return t.readOnly }
