package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMeasureEventAliasIndex is an opt-in, offline benchmark. It changes the
// supplied copy in place and leaves the worker's cursor to resume on timeout.
func TestMeasureEventAliasIndex(t *testing.T) {
	path := os.Getenv("ANX_ALIAS_INDEX_COPY")
	if path == "" {
		t.Skip("set ANX_ALIAS_INDEX_COPY to a disposable SQLite copy under /tmp")
	}
	path, err := eventAliasMeasurementPath(path)
	scopeMust(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	db, err := sql.Open("sqlite", sqliteDSN(path)+"&mode=rw")
	scopeMust(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)

	ledger := "schema_migrations"
	fenced, err := sqliteTableExists(ctx, db, "scope_schema_migrations")
	scopeMust(t, err)
	if fenced {
		ledger = "scope_schema_migrations"
	}
	var inputVersion int
	scopeMust(t, db.QueryRowContext(ctx, `SELECT max(version) FROM `+ledger).Scan(&inputVersion))
	if inputVersion < 157 || inputVersion > eventAliasIndexVersion {
		t.Fatalf("expected a workspace copy at migration 157–%d, found %d", eventAliasIndexVersion, inputVersion)
	}
	// Bring the audit copy to the immediate predecessor first so the metrics
	// exclude earlier schema changes and the separate ledger-1 retirement job.
	for _, m := range migrations {
		if m.Version > inputVersion && m.Version < eventAliasIndexVersion {
			scopeMust(t, applyMigrationToLedger(ctx, db, m, ledger))
		}
	}
	t.Logf("input_version=%d before_version=%d", inputVersion, max(inputVersion, eventAliasIndexVersion-1))
	logEventAliasMeasurement(t, ctx, db, "before")
	start := time.Now()
	scopeMust(t, applyWorkspaceMigrations(ctx, db))
	var visited, batches int
	var maxBatch time.Duration
	lastReport := start
	for {
		begin := time.Now()
		done, n, err := RebuildEventAliasBatch(ctx, db)
		if err != nil {
			t.Fatalf("rebuild after %d events and %s: %v", visited, time.Since(start).Round(time.Millisecond), err)
		}
		visited += n
		batches++
		maxBatch = max(maxBatch, time.Since(begin))
		if done {
			break
		}
		if time.Since(lastReport) >= 15*time.Second {
			t.Logf("progress events_visited=%d elapsed=%s", visited, time.Since(start).Round(time.Millisecond))
			lastReport = time.Now()
		}
	}
	t.Logf("migration_and_rebuild elapsed=%s events_visited=%d batches=%d max_batch=%s",
		time.Since(start).Round(time.Millisecond), visited, batches, maxBatch.Round(time.Millisecond))
	logEventAliasMeasurement(t, ctx, db, "after")
}

func logEventAliasMeasurement(t *testing.T, ctx context.Context, db *sql.DB, stage string) {
	t.Helper()
	var pages, free, pageSize, edges, groups, memberships int64
	scopeMust(t, db.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&pages))
	scopeMust(t, db.QueryRowContext(ctx, `PRAGMA freelist_count`).Scan(&free))
	scopeMust(t, db.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&pageSize))
	scopeMust(t, db.QueryRowContext(ctx, `SELECT count(*) FROM resource_access_edges WHERE source_kind='event'`).Scan(&edges))
	grouped, err := sqliteTableExists(ctx, db, eventAliasGroup)
	scopeMust(t, err)
	if grouped {
		scopeMust(t, db.QueryRowContext(ctx, `SELECT count(*) FROM `+eventAliasGroup).Scan(&groups))
		scopeMust(t, db.QueryRowContext(ctx, `SELECT count(*) FROM `+eventAliasMember).Scan(&memberships))
	}
	var dbstatAvailable bool
	scopeMust(t, db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_module_list WHERE name='dbstat')`).Scan(&dbstatAvailable))
	accessBytes := "unavailable"
	if dbstatAvailable {
		var size int64
		scopeMust(t, db.QueryRowContext(ctx, `SELECT coalesce(sum(s.pgsize),0) FROM dbstat s
			JOIN sqlite_schema o ON o.name=s.name WHERE o.tbl_name GLOB 'resource_access_*'`).Scan(&size))
		accessBytes = fmt.Sprint(size)
	}
	t.Logf("%s page_count=%d freelist_count=%d page_size=%d resource_access_bytes=%s event_edges=%d groups=%d memberships=%d",
		stage, pages, free, pageSize, accessBytes, edges, groups, memberships)
}

func eventAliasMeasurementPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil || !eventAliasPathBelow("/tmp", abs) {
		return "", errors.New("measurement requires a copy under /tmp")
	}
	tmp, err := filepath.EvalSymlinks("/tmp")
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	if !eventAliasPathBelow(tmp, resolved) {
		return "", errors.New("measurement copy resolves outside /tmp")
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		info, err := os.Lstat(resolved + suffix)
		if errors.Is(err, os.ErrNotExist) && suffix != "" {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", errors.New("measurement requires regular SQLite and sidecar files")
		}
	}
	return resolved, nil
}

func eventAliasPathBelow(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func TestEventAliasMeasurementRejectsUnsafePaths(t *testing.T) {
	for _, path := range []string{"/tmp", "/tmp-other/copy.sqlite", "/etc/hosts", "/tmp/../etc/hosts"} {
		if _, err := eventAliasMeasurementPath(path); err == nil {
			t.Errorf("accepted unsafe path %q", path)
		}
	}
	dir, err := os.MkdirTemp("/tmp", "anx-alias-measurement-")
	scopeMust(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	link := filepath.Join(dir, "external.sqlite")
	scopeMust(t, os.Symlink("/etc/hosts", link))
	if _, err := eventAliasMeasurementPath(link); err == nil {
		t.Error("accepted a SQLite path resolving outside /tmp")
	}
	copyPath := filepath.Join(dir, "copy.sqlite")
	scopeMust(t, os.WriteFile(copyPath, nil, 0600))
	if _, err := eventAliasMeasurementPath(copyPath); err != nil {
		t.Fatalf("rejected regular copy under /tmp: %v", err)
	}
	scopeMust(t, os.Symlink("/etc/hosts", copyPath+"-wal"))
	if _, err := eventAliasMeasurementPath(copyPath); err == nil {
		t.Error("accepted a SQLite copy with a symlinked WAL")
	}
}
