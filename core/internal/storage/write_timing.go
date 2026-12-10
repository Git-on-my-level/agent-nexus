package storage

import (
	"context"
	"database/sql/driver"
	"log"
	"time"

	"agent-nexus-core/internal/loopstats"
	"agent-nexus-core/internal/requesttiming"
)

// Instrument the physical write transaction once, including raw auth handles,
// automatic rollbacks on cancellation, and writers outside the replay wrapper.
type timedWrite struct {
	driver.Tx
	ctx      context.Context
	acquired time.Time
	wait     time.Duration
}

func (t *timedWrite) Commit() error {
	err := t.Tx.Commit()
	t.finish("commit", err)
	return err
}
func (t *timedWrite) Rollback() error {
	err := t.Tx.Rollback()
	t.finish("rollback", err)
	return err
}
func (t *timedWrite) finish(outcome string, err error) {
	hold := time.Since(t.acquired)
	loopstats.AddPhase(t.ctx, "write_hold", hold)
	if err != nil {
		outcome += "_error"
	}
	logSlowWrite(t.ctx, t.wait, hold, outcome, log.Printf)
}
func logSlowWrite(ctx context.Context, wait, hold time.Duration, outcome string, print func(string, ...any)) {
	if wait > time.Second || hold > 250*time.Millisecond {
		print("slow_write op=%s wait_ms=%d hold_ms=%d outcome=%s", requesttiming.Op(ctx), wait.Milliseconds(), hold.Milliseconds(), outcome)
	}
}
