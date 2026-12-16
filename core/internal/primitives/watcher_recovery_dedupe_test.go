package primitives

import (
	"testing"
	"time"
)

// P2: repeated health ticks over the same failing loops keep one open
// recovery ask instead of withdrawing and refiling it on every tick.
func TestWatcherRecoveryAskIsNotRefiledEachTick(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	watcherLoopFixture(t, s, ctx, now)
	second := watcherLoopFixture(t, s, ctx, now)
	// A member the recipient cannot present (no title) is skipped from the
	// ask; it must not make every tick look like a membership change.
	if _, err := s.db.ExecContext(ctx, `UPDATE cards SET title='' WHERE id=?`, second); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		watcherStep(t, s, ctx, now.Add(2*time.Hour+time.Duration(i)*time.Minute))
	}
	var open int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM brief_asks WHERE state='open'`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if n := watcherCount(t, s, "human_attention_requested"); n != 1 || open != 1 {
		t.Fatalf("recovery asks filed=%d open=%d, want one", n, open)
	}
}
