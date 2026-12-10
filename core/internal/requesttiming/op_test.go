package requesttiming

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestStartupAndOperationTiming(t *testing.T) {
	now := time.Unix(0, 0)
	var lines []string
	s := startup{start: now, now: func() time.Time { return now }, print: func(f string, args ...any) { lines = append(lines, fmt.Sprintf(f, args...)) }}
	ctx := context.WithValue(context.Background(), startupKey{}, s)
	end := StartupPhase(ctx, "ping")
	now = now.Add(8 * time.Millisecond)
	end()
	now = now.Add(time.Millisecond)
	StartupReady(ctx)
	if len(lines) != 2 || lines[0] != "startup phase=ping ms=8" || lines[1] != "startup ready_ms=9" {
		t.Fatal(lines)
	}
	scoped, p := Start(WithOp(ctx, "/agents"))
	RecordRows(scoped, "roster_runs", 0)
	RecordRows(scoped, "roster_runs", 6)
	if Op(ctx) != "unattributed" || Op(scoped) != "/agents" || p.Rows["roster_runs"] != 6 {
		t.Fatal("invalid request labels or row counts")
	}
}
