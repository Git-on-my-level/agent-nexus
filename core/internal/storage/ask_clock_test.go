package storage

import (
	"context"
	"testing"
	"time"

	"agent-nexus-core/internal/plans"
)

func TestAskClockBackfillOnUpgrade(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, 159)
	_, err := db.ExecContext(ctx, `WITH RECURSIVE seq(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM seq WHERE i<10000)
		INSERT INTO brief_asks(ask_id,inbox_item_id,kind,requester,created_at)
		 SELECT 'ask-'||i,'inbox-'||i,'ask','requester','2026-01-01T00:00:00Z' FROM seq;
		INSERT INTO ask_deadlines(request_event_id,ask_ts)
		 SELECT ask_id,created_at FROM brief_asks`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	ws, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	var rows int
	var min, max string
	err = ws.DB().QueryRowContext(ctx, `SELECT COUNT(*),MIN(a.decide_by),MAX(d.decide_by)
		FROM brief_asks a JOIN ask_deadlines d ON d.request_event_id=a.ask_id
		WHERE d.normalized=1 AND a.decide_by IS NOT NULL`).Scan(&rows, &min, &max)
	if err != nil || rows != 10000 {
		t.Fatalf("backfilled %d: %v", rows, err)
	}
	for _, raw := range []string{min, max} {
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil || at.Before(start.Add(plans.NoPromiseFallback)) || at.After(time.Now().Add(plans.NoPromiseFallback)) {
			t.Fatalf("upgrade set deadline %q (%v)", raw, err)
		}
	}
	t.Logf("upgraded 10,000 open asks in %s", time.Since(start))
}
