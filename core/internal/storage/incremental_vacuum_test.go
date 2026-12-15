package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func openIncrementalVacuumTestDB(t *testing.T, autoVacuum string) (*sql.DB, *sql.Conn) {
	t.Helper()
	path := t.TempDir() + "/state.sqlite"
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		`PRAGMA page_size=4096`,
		`PRAGMA auto_vacuum=` + autoVacuum,
		`VACUUM`,
		`CREATE TABLE items(id INTEGER PRIMARY KEY, body BLOB)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5000; i++ {
		if _, err := tx.Exec(`INSERT INTO items(id, body) VALUES(?, ?)`, i, strings.Repeat("x", 1024)); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM items WHERE id>=17`); err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return db, conn
}

func TestIncrementalVacuumReclaimsFreelistOnIncrementalDatabase(t *testing.T) {
	_, conn := openIncrementalVacuumTestDB(t, "INCREMENTAL")
	ctx := context.Background()
	before, err := readIncrementalVacuumStats(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	if before.autoVacuum != 2 {
		t.Fatalf("auto_vacuum = %d, want 2", before.autoVacuum)
	}
	if before.freelistCount == 0 {
		t.Fatal("fixture has no freelist pages")
	}
	var beforeCount, beforeBytes int
	if err := conn.QueryRowContext(ctx, `SELECT count(*),sum(length(body)) FROM items`).Scan(&beforeCount, &beforeBytes); err != nil {
		t.Fatal(err)
	}
	executor := &sqliteIncrementalVacuumExecutor{conn: conn}
	result, err := executor.Reclaim(ctx, incrementalVacuumConfig{
		enabled:            true,
		minFreelistBytes:   1,
		minFreelistPercent: 0,
		pages:              64,
		busyTimeout:        250 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.skipped {
		t.Fatal("incremental database was skipped")
	}
	if result.reclaimed != 64 {
		t.Fatalf("reclaimed = %d, want 64", result.reclaimed)
	}
	if result.stats.freelistCount >= before.freelistCount {
		t.Fatalf("freelist did not shrink: before=%d after=%d", before.freelistCount, result.stats.freelistCount)
	}
	var afterCount, afterBytes int
	if err := conn.QueryRowContext(ctx, `SELECT count(*),sum(length(body)) FROM items`).Scan(&afterCount, &afterBytes); err != nil {
		t.Fatal(err)
	}
	if beforeCount != 17 || beforeCount != afterCount || beforeBytes != afterBytes {
		t.Fatalf("vacuum changed stored rows: before %d/%d, after %d/%d", beforeCount, beforeBytes, afterCount, afterBytes)
	}
	var check string
	if err := conn.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("quick_check = %q, %v", check, err)
	}

}

func TestIncrementalVacuumNoOpOnNoneDatabase(t *testing.T) {
	_, conn := openIncrementalVacuumTestDB(t, "NONE")
	ctx := context.Background()
	before, err := readIncrementalVacuumStats(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	if before.autoVacuum != 0 {
		t.Fatalf("auto_vacuum = %d, want 0", before.autoVacuum)
	}
	executor := &sqliteIncrementalVacuumExecutor{conn: conn}
	result, err := executor.Reclaim(ctx, incrementalVacuumConfig{
		enabled:            true,
		minFreelistBytes:   1,
		minFreelistPercent: 0,
		pages:              2048,
		busyTimeout:        250 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.skipped || result.reclaimed != 0 {
		t.Fatalf("NONE database was not a no-op: %+v", result)
	}
	after, err := readIncrementalVacuumStats(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	if after.freelistCount != before.freelistCount {
		t.Fatalf("NONE freelist changed: before=%d after=%d", before.freelistCount, after.freelistCount)
	}
}

func TestIncrementalVacuumCloseWithCanceledContextDiscardsConnection(t *testing.T) {
	db, conn := openIncrementalVacuumTestDB(t, "INCREMENTAL")
	executor := &sqliteIncrementalVacuumExecutor{conn: conn}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Marking the connection bad can make the subsequent Close report
	// ErrConnDone; callers ignore Close errors, and the discard is what matters.
	if err := executor.Close(ctx); err != nil && !errors.Is(err, sql.ErrConnDone) {
		t.Fatalf("Close with canceled context: %v", err)
	}
	// A canceled-context close must return driver.ErrBadConn so database/sql
	// discards the connection instead of pooling it; an idle pooled connection
	// would leave the open connection count at one.
	if open := db.Stats().OpenConnections; open != 0 {
		t.Fatalf("open connections after canceled close = %d, want 0 (connection was pooled)", open)
	}
}

func TestIncrementalVacuumCloseWithLiveContextReturnsConnection(t *testing.T) {
	db, conn := openIncrementalVacuumTestDB(t, "INCREMENTAL")
	executor := &sqliteIncrementalVacuumExecutor{conn: conn}
	if err := executor.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if open := db.Stats().OpenConnections; open != 1 {
		t.Fatalf("open connections after close = %d, want 1 (idle pooled connection)", open)
	}
}

func TestIncrementalVacuumThresholds(t *testing.T) {
	config := incrementalVacuumConfig{
		enabled:            true,
		minFreelistBytes:   64 * 1024 * 1024,
		minFreelistPercent: 10,
		pages:              2048,
		busyTimeout:        250 * time.Millisecond,
	}
	for _, tc := range []struct {
		name  string
		stats incrementalVacuumStats
		want  bool
	}{
		{name: "none database", stats: incrementalVacuumStats{autoVacuum: 0, pageSize: 4096, pageCount: 100000, freelistCount: 100000}},
		{name: "below absolute", stats: incrementalVacuumStats{autoVacuum: 2, pageSize: 4096, pageCount: 100000, freelistCount: 1000}},
		{name: "below relative", stats: incrementalVacuumStats{autoVacuum: 2, pageSize: 4096, pageCount: 1000000, freelistCount: 20000}},
		{name: "both met", stats: incrementalVacuumStats{autoVacuum: 2, pageSize: 4096, pageCount: 100000, freelistCount: 20000}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := config.shouldReclaim(tc.stats); got != tc.want {
				t.Fatalf("shouldReclaim = %v, want %v", got, tc.want)
			}
		})
	}
	config.enabled = false
	if config.shouldReclaim(incrementalVacuumStats{autoVacuum: 2, pageSize: 4096, pageCount: 100000, freelistCount: 100000}) {
		t.Fatal("disabled config reclaimed")
	}
}

func TestIncrementalVacuumCapsDefaultThreshold(t *testing.T) {
	clearSQLiteMaintenanceEnv(t)
	stats := incrementalVacuumStats{
		autoVacuum:    2,
		pageSize:      4096,
		pageCount:     1_849_949,
		freelistCount: 256 * 1024 * 1024 / 4096,
	}
	load := func(t *testing.T) incrementalVacuumConfig {
		t.Helper()
		config, err := loadSQLiteMaintenanceConfig()
		if err != nil {
			t.Fatal(err)
		}
		return config.incrementalVacuum
	}
	t.Run("default threshold", func(t *testing.T) {
		config := load(t)
		if !config.shouldReclaim(stats) {
			t.Fatal("256 MiB below 10% should qualify by default")
		}
		belowCap := stats
		belowCap.freelistCount--
		if config.shouldReclaim(belowCap) {
			t.Fatal("freelist below both the cap and the percentage should wait")
		}
		belowCap.pageCount = 10 * belowCap.freelistCount
		if !config.shouldReclaim(belowCap) {
			t.Fatal("smaller database at 10% and above the byte floor should qualify")
		}
	})
	t.Run("explicit percentage", func(t *testing.T) {
		t.Setenv("ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_PERCENT", "10")
		if load(t).shouldReclaim(stats) {
			t.Fatal("explicit percentage should still be required")
		}
	})
	t.Run("explicit byte floor", func(t *testing.T) {
		t.Setenv("ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_BYTES", "536870912")
		if load(t).shouldReclaim(stats) {
			t.Fatal("configured byte floor should still be required")
		}
	})
}

func TestIncrementalVacuumWriterContention(t *testing.T) {
	db, conn := openIncrementalVacuumTestDB(t, "INCREMENTAL")
	db.SetMaxOpenConns(2)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	writer, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err := writer.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		t.Fatal(err)
	}
	defer writer.ExecContext(context.Background(), `ROLLBACK`)
	if _, err := conn.ExecContext(ctx, `PRAGMA busy_timeout=20000`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = (&sqliteIncrementalVacuumExecutor{conn: conn}).Reclaim(ctx, incrementalVacuumConfig{
		enabled: true, minFreelistBytes: 1, pages: 64, busyTimeout: 20 * time.Millisecond,
	})
	var sqliteErr interface{ Code() int }
	if !errors.As(err, &sqliteErr) || sqliteErr.Code()&255 != 5 || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("vacuum contention after %s: %v", time.Since(start), err)
	}
	var restored int
	if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&restored); err != nil || restored != 20000 {
		t.Fatalf("restored busy timeout = %d, %v", restored, err)
	}
}

func TestWorkspaceDefaultIncrementalVacuumPreservesExistingNone(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing bool
		want     int
	}{
		{"new", false, 2}, {"existing", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.existing {
				db, err := sql.Open("sqlite", NewLayout(root).DatabasePath)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`CREATE TABLE mode_probe(id INTEGER)`); err != nil {
					db.Close()
					t.Fatal(err)
				}
				db.Close()
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			ws, err := InitializeWorkspace(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			defer ws.Close()
			var mode int
			if err := ws.DB().QueryRowContext(ctx, `PRAGMA auto_vacuum`).Scan(&mode); err != nil || mode != tc.want {
				t.Fatalf("auto_vacuum = %d, %v, want %d", mode, err, tc.want)
			}
		})
	}
}

func TestWALWatchdogVacuumGate(t *testing.T) {
	for _, tc := range []struct {
		name       string
		wal        int64
		checkpoint walCheckpointResult
		wantCalls  int
		wasPinned  bool
	}{
		{"small tail", 16 << 20, walCheckpointResult{logFrames: 80, checkpointedFrames: 79}, 1, false},
		{"previously pinned", 16 << 20, walCheckpointResult{logFrames: 80, checkpointedFrames: 79}, 0, true},
		{"pinned", defaultWALWarnBytes + 1, walCheckpointResult{logFrames: 80, checkpointedFrames: 30}, 0, false},
		{"large", defaultWALWarnBytes + 1, walCheckpointResult{logFrames: 80, checkpointedFrames: 80}, 0, false},
		{"busy", 16 << 20, walCheckpointResult{busy: 1}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vacuum := &fakeIncrementalVacuumExecutor{}
			watchdog := &walWatchdog{
				config: sqliteMaintenanceConfig{
					warnBytes:         defaultWALWarnBytes,
					pinnedRuns:        defaultWALPinnedRuns,
					incrementalVacuum: incrementalVacuumConfig{enabled: true},
				},
				statWAL: func() (int64, error) { return tc.wal, nil },
				openExecutor: func(context.Context) (walCheckpointExecutor, error) {
					return &fakeWALExecutor{passive: tc.checkpoint}, nil
				},
				openVacuum: func(context.Context) (incrementalVacuumExecutor, error) { return vacuum, nil },
				logf:       t.Logf,
			}
			watchdog.lastPinned.Store(tc.wasPinned)
			watchdog.tick(context.Background())
			if vacuum.calls != tc.wantCalls {
				t.Fatalf("vacuum ran %d times, want %d", vacuum.calls, tc.wantCalls)
			}
		})
	}
}

func TestIncrementalVacuumAdaptiveBudgetUsesElapsedTime(t *testing.T) {
	for _, tc := range []struct {
		name      string
		pages     int
		reclaimed int64
		elapsed   time.Duration
		want      int
	}{
		{"fast full batch", 512, 512, 100 * time.Millisecond, 1024},
		{"small freelist", 512, 128, 100 * time.Millisecond, 512},
		{"steady", 1024, 1024, 350 * time.Millisecond, 1024},
		{"slow batch", 1024, 1024, 600 * time.Millisecond, 512},
		{"growth cap", 4096, 4096, 100 * time.Millisecond, 4096},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextVacuumPageBudget(tc.pages, tc.reclaimed, tc.elapsed, nil); got != tc.want {
				t.Fatalf("next budget = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestIncrementalVacuumFreelistCeiling(t *testing.T) {
	clearSQLiteMaintenanceEnv(t)
	const key = "ANX_SQLITE_INCREMENTAL_VACUUM_MAX_FREELIST_PAGES"
	config, err := loadSQLiteMaintenanceConfig()
	if err != nil || config.incrementalVacuum.maxFreelistPages != 262144 {
		t.Fatalf("default ceiling = %d, %v", config.incrementalVacuum.maxFreelistPages, err)
	}
	stats := incrementalVacuumStats{autoVacuum: 2, pageSize: 4096, pageCount: 5_000_000, freelistCount: 262144}
	if !config.incrementalVacuum.shouldReclaim(stats) {
		t.Fatal("expected reclaim at the ceiling")
	}
	stats.freelistCount = 3_880_000
	if config.incrementalVacuum.shouldReclaim(stats) {
		t.Fatal("large freelist bypassed ceiling")
	}
	t.Setenv(key, "0")
	config, err = loadSQLiteMaintenanceConfig()
	if err != nil || !config.incrementalVacuum.shouldReclaim(stats) {
		t.Fatalf("explicit zero did not remove ceiling: %v", err)
	}
}

func TestWALWatchdogSkipsOversizedFreelistAndWarnsOnce(t *testing.T) {
	clearSQLiteMaintenanceEnv(t)
	t.Setenv("ANX_SQLITE_INCREMENTAL_VACUUM_MAX_FREELIST_PAGES", " 100 ")
	t.Setenv("ANX_SQLITE_INCREMENTAL_VACUUM_MIN_FREELIST_BYTES", "1")
	config, err := loadSQLiteMaintenanceConfig()
	if err != nil {
		t.Fatal(err)
	}
	db, conn := openIncrementalVacuumTestDB(t, "INCREMENTAL")
	ctx := context.Background()
	before, err := readIncrementalVacuumStats(ctx, conn)
	if err != nil || before.freelistCount <= 100 {
		t.Fatalf("fixture freelist = %d, %v", before.freelistCount, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	w := newWALWatchdog(db, "", config)
	var logs []string
	w.logf = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	w.reclaimIncremental(ctx)
	w.reclaimIncremental(ctx)
	if len(logs) != 1 || !strings.Contains(logs[0], "max_freelist_pages=100") || !strings.Contains(logs[0], "anx-sqlite-compact offline") {
		t.Fatalf("expected one offline compaction warning, got %v", logs)
	}
	var after int64
	if err := db.QueryRow("PRAGMA freelist_count").Scan(&after); err != nil || after != before.freelistCount {
		t.Fatalf("freelist changed: %d -> %d, %v", before.freelistCount, after, err)
	}
}

func TestIncrementalVacuumCanceledBeforeStep(t *testing.T) {
	_, conn := openIncrementalVacuumTestDB(t, "INCREMENTAL")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := vacuumPages(ctx, conn, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled step: %v", err)
	}
}
