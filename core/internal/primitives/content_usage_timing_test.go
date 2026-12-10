package primitives

import (
	"context"
	"fmt"
	"testing"
	"time"

	"agent-nexus-core/internal/requesttiming"
)

func TestUsageScanThresholds(t *testing.T) {
	var lines []string
	emit := func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	ctx := requesttiming.WithOp(context.Background(), "test")
	logUsageScan(ctx, 100*time.Millisecond, 100*time.Millisecond, emit)
	logUsageScan(ctx, 101*time.Millisecond, 0, emit)
	logUsageScan(ctx, 0, 101*time.Millisecond, emit)
	logUsageScan(ctx, 102*time.Millisecond, noUsageScan, emit)
	logUsageScan(ctx, 0, noUsageScan, emit)
	if len(lines) != 3 || lines[0] != "usage_scan lock_wait_ms=101 scan_ms=0 caller=test" || lines[1] != "usage_scan lock_wait_ms=0 scan_ms=101 caller=test" || lines[2] != "usage_scan lock_wait_ms=102 caller=test" {
		t.Fatal(lines)
	}
}
