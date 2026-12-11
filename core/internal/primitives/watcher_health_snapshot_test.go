package primitives

import (
	"context"
	"testing"
	"time"
)

// A sweep with nothing to raise must evaluate on a read snapshot only: it
// completes while another connection holds the SQLite writer and changes no
// alarm, cursor or event row.
func TestWatcherSteadyStateSweepTakesNoWriter(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	var ids []string
	for i := 0; i < 3; i++ {
		ids = append(ids, watcherLoopFixture(t, s, ctx, now))
	}
	watcherStep(t, s, ctx, now.Add(6*time.Minute))
	snapshot := func() (int, int, string) {
		var events, raises int
		var cursor string
		if err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM events),(SELECT COALESCE(SUM(raise_count),0) FROM watcher_health),(SELECT after_card_id FROM watcher_health_cursor WHERE singleton=1)`).Scan(&events, &raises, &cursor); err != nil {
			t.Fatal(err)
		}
		return events, raises, cursor
	}
	events, raises, cursor := snapshot()
	if raises != len(ids) {
		t.Fatal("fixture did not raise every loop", raises)
	}

	writer, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.ExecContext(context.Background(), `UPDATE watcher_health_cursor SET after_card_id=after_card_id WHERE singleton=1`); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	started := time.Now()
	// Not yet due for another raise: evaluation only.
	err = s.MaintainLoopHealth(bounded, now.Add(7*time.Minute), DefaultWatcherHealthConfig())
	if rollbackErr := writer.Rollback(); rollbackErr != nil {
		t.Fatal(rollbackErr)
	}
	if err != nil {
		t.Fatalf("steady-state sweep needed the writer: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatal("steady-state sweep waited for the writer", elapsed)
	}
	if e, r, c := snapshot(); e != events || r != raises || c != cursor {
		t.Fatal("steady-state sweep changed state", e, r, c)
	}
}

// The dry run must hand every changing card to the write slice: a due raise
// still happens, exactly once, after the snapshot pass.
func TestWatcherDryRunDefersDueRaisesToWriter(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	watcherStep(t, s, ctx, now.Add(6*time.Minute))
	first := watcherCount(t, s, "message_posted")
	watcherStep(t, s, ctx, now.Add(7*time.Minute))
	if got := watcherCount(t, s, "message_posted"); got != first {
		t.Fatal("raise repeated before backoff", got, first)
	}
	watcherStep(t, s, ctx, now.Add(6*time.Minute+DefaultWatcherHealthConfig().RepeatInitial+time.Second))
	if got := watcherCount(t, s, "message_posted"); got != first+1 {
		t.Fatal("due raise was not written", got, first)
	}
	var raises int
	if err := s.db.QueryRowContext(ctx, `SELECT raise_count FROM watcher_health WHERE card_id=?`, id).Scan(&raises); err != nil || raises != 2 {
		t.Fatal(raises, err)
	}
}

// A full 25-loop page of stable loops also stays writer-free: the round-robin
// cursor advances in memory and is persisted only with a needed write.
func TestWatcherFullStablePageTakesNoWriter(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	for i := 0; i < 27; i++ {
		watcherLoopFixture(t, s, ctx, now)
	}
	watcherStep(t, s, ctx, now.Add(6*time.Minute))
	watcherStep(t, s, ctx, now.Add(6*time.Minute))
	var raised int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM watcher_health WHERE raise_count=1`).Scan(&raised); err != nil || raised != 27 {
		t.Fatal("fixture did not raise every loop", raised, err)
	}
	durable := func() string {
		var cursor string
		if err := s.db.QueryRowContext(ctx, `SELECT after_card_id FROM watcher_health_cursor WHERE singleton=1`).Scan(&cursor); err != nil {
			t.Fatal(err)
		}
		return cursor
	}
	persisted := durable()
	writer, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	if _, err = writer.ExecContext(context.Background(), `UPDATE watcher_health_cursor SET after_card_id=after_card_id WHERE singleton=1`); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var positions []string
	for i := 0; i < 3; i++ {
		if err = s.MaintainLoopHealth(bounded, now.Add(7*time.Minute), DefaultWatcherHealthConfig()); err != nil {
			t.Fatalf("stable full-page sweep %d needed the writer: %v", i, err)
		}
		s.watcherSweep.Lock()
		positions = append(positions, s.watcherSweep.cursor)
		s.watcherSweep.Unlock()
	}
	if err = writer.Rollback(); err != nil {
		t.Fatal(err)
	}
	if positions[0] == positions[1] || positions[1] == positions[2] {
		t.Fatal("in-memory cursor did not rotate", positions)
	}
	if durable() != persisted {
		t.Fatal("clean sweeps wrote the durable cursor")
	}
}
