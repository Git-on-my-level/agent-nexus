package storage

import (
	"context"
	"testing"

	"agent-nexus-core/internal/contentusage"
)

// A new workspace holds only bootstrap rows, so its counters must be seeded
// before the first request instead of waiting for the online seeder.
func TestUsageCountersSeededOnFreshWorkspace(t *testing.T) {
	ctx := context.Background()
	ws, err := InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	pending, err := contentusage.Pending(ctx, ws.DB())
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("fresh workspace left counters unseeded: %v", pending)
	}
	for _, table := range contentusage.Tables() {
		bytes, rows, ok, err := contentusage.Measure(ctx, ws.DB(), table)
		if err != nil || !ok {
			continue
		}
		var base, delta, baseRows, deltaRows int64
		if err := ws.DB().QueryRowContext(ctx, `SELECT base_bytes,delta_bytes,base_rows,delta_rows FROM workspace_usage_counters WHERE table_name=?`, table).Scan(&base, &delta, &baseRows, &deltaRows); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		if base+delta != bytes || baseRows+deltaRows != rows {
			t.Fatalf("%s: counter %d/%d, scan %d/%d", table, base+delta, baseRows+deltaRows, bytes, rows)
		}
	}
}
