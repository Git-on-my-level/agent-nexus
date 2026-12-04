package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/testutil/perfguard"
	"modernc.org/sqlite"
)

func TestPrivateAccessCopyScanCommitsOnCancelAndResumes(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	_, err := ws.DB().Exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}')`)
	scopeMust(t, err)
	source := ws.Layout().DatabasePath
	scopeMust(t, ws.Close())
	digest, err := privateAccessFileDigest(ctx, source)
	scopeMust(t, err)
	root, cleanup, err := privateAccessParityScratch(filepath.Join(t.TempDir(), "scratch"))
	scopeMust(t, err)
	defer cleanup()
	report := func(PrivateAccessCopyParityProgress) error { return nil }
	scopeMust(t, stagePrivateAccessParitySource(ctx, source, root, report))
	copyWS, err := initializeWorkspace(ctx, root, workspaceInitOptions{offline: true})
	scopeMust(t, err)
	if copyWS.walWatchdog != nil || copyWS.db.Stats().MaxOpenConnections != 1 {
		t.Fatal("qualification must use a single writer and no serving watchdog")
	}
	scopeMust(t, copyWS.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, copyWS, true)
	drainPrivateAccessMatcher(t, copyWS, false)
	scopeMust(t, copyWS.preparePrivateAccessScratch(ctx))
	path := copyWS.Layout().DatabasePath
	scopeMust(t, copyWS.Close())

	db, capture, err := perfguard.Open(sqliteDSN(path))
	scopeMust(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	copyWS = &Workspace{db: db, offline: true}
	cancelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var begins int
	capture.BeforeBeginConn(func(txCtx context.Context, conn driver.Conn, _ driver.TxOptions) {
		begins++
		rows, err := conn.(driver.QueryerContext).QueryContext(txCtx, "PRAGMA busy_timeout", nil)
		scopeMust(t, err)
		values := make([]driver.Value, 1)
		scopeMust(t, rows.Next(values))
		scopeMust(t, rows.Close())
		if values[0] != int64(50) {
			t.Fatalf("qualification busy timeout=%v, want 50 ms", values[0])
		}
		if begins == 2 {
			cancel()
		}
	})
	err = copyWS.drainPrivateAccessCopyParity(cancelCtx, "independent_projection", copyWS.MaintainPrivateAccessBatch, report)
	if !errors.Is(err, context.Canceled) || begins != 2 {
		t.Fatalf("mid-transaction cancellation: begins=%d err=%v", begins, err)
	}
	var batches int
	scopeMust(t, db.QueryRow(`SELECT batches_completed FROM ra_private_pending_scan`).Scan(&batches))
	if batches != 2 {
		t.Fatalf("canceled batch failed to commit its progress: batches=%d", batches)
	}
	scopeMust(t, db.Close())
	var final PrivateAccessCopyParityProgress
	scopeMust(t, RunPrivateAccessCopyParity(ctx, source, root, func(progress PrivateAccessCopyParityProgress) error {
		if progress.Phase == "independent_projection" && progress.Stage == 0 && progress.Input < 2 {
			t.Fatalf("resume rewound committed progress: %+v", progress)
		}
		final = progress
		return nil
	}))
	if !final.Complete || final.Evaluated == 0 {
		t.Fatalf("resumed qualification did not finish: %+v", final)
	}
	after, err := privateAccessFileDigest(ctx, source)
	scopeMust(t, err)
	if digest != after {
		t.Fatal("qualification changed its source")
	}
}

func TestPrivateAccessScanContendsWithServingVacuumWriter(t *testing.T) {
	t.Setenv("ANX_SQLITE_WAL_WATCHDOG", "true")
	t.Setenv("ANX_SQLITE_WAL_WATCHDOG_INTERVAL", "1h")
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	executor, err := ws.walWatchdog.openVacuum(ctx)
	scopeMust(t, err)
	defer executor.Close(ctx)
	conn := executor.(*sqliteIncrementalVacuumExecutor).conn
	// Hold the actual watchdog connection's writer reservation across scan
	// admission to reproduce the old qualification path's lock race.
	_, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE")
	scopeMust(t, err)
	defer conn.ExecContext(ctx, "ROLLBACK")
	_, err = conn.ExecContext(ctx, "PRAGMA incremental_vacuum(1)")
	scopeMust(t, err)
	_, err = ws.maintainPrivateAccessScan(ctx, 1)
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) || sqliteErr.Code() != 5 {
		t.Fatalf("simultaneous scan and vacuum writers: %v", err)
	}
}

func TestPrivateAccessOfflineBatchAdaptsBeyondServingLimit(t *testing.T) {
	const maximum = 2048
	var batch adaptiveMaintenanceBatch
	var rows int
	chunk := func(_ context.Context, limit int) (bool, error) {
		rows = limit
		return false, nil
	}
	for i := 0; i < 16*4+1; i++ {
		_, err := batch.runWithCeiling(context.Background(), maximum, maximum, time.Hour, chunk)
		scopeMust(t, err)
	}
	if rows != maximum {
		t.Fatalf("fast batches reached %d rows, want %d", rows, maximum)
	}
	_, err := batch.runWithCeiling(context.Background(), maximum, maximum, 0, chunk)
	scopeMust(t, err)
	_, err = batch.runWithCeiling(context.Background(), maximum, maximum, time.Hour, chunk)
	scopeMust(t, err)
	if rows != maximum/2 {
		t.Fatalf("overrun reduced the next batch to %d rows, want %d", rows, maximum/2)
	}
}

func TestPrivateAccessCopyParityResumesRelationCursor(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	_, err := ws.DB().Exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}')`)
	scopeMust(t, err)
	source := ws.Layout().DatabasePath
	scopeMust(t, ws.Close())
	before, err := privateAccessFileDigest(ctx, source)
	scopeMust(t, err)
	scopeMust(t, os.Chmod(source, 0400))
	root := filepath.Join(t.TempDir(), "scratch")
	pause := errors.New("pause after a committed comparison page")
	err = RunPrivateAccessCopyParity(ctx, source, root, func(progress PrivateAccessCopyParityProgress) error {
		if progress.Relation == "closure" {
			return pause
		}
		return nil
	})
	if !errors.Is(err, pause) {
		t.Fatalf("expected interrupted parity, got %v", err)
	}
	db, err := sql.Open("sqlite", sqliteReadOnlyDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	var relation, evaluated int
	scopeMust(t, db.QueryRow(`SELECT relation,evaluated FROM ra_private_copy_parity_v2`).Scan(&relation, &evaluated))
	scopeMust(t, db.Close())
	if relation < 1 || evaluated < 1 {
		t.Fatalf("missing durable cursor: relation=%d evaluated=%d", relation, evaluated)
	}
	var final PrivateAccessCopyParityProgress
	scopeMust(t, RunPrivateAccessCopyParity(ctx, source, root, func(progress PrivateAccessCopyParityProgress) error {
		if progress.Relation == "root" {
			t.Fatal("resumed parity repeated a completed relation")
		}
		final = progress
		return nil
	}))
	if !final.Complete || final.Evaluated <= 0 || final.Decisions <= 0 {
		t.Fatalf("copy parity did not complete: %+v", final)
	}
	after, err := privateAccessFileDigest(ctx, source)
	scopeMust(t, err)
	if before != after {
		t.Fatal("qualification changed its source")
	}
}

func TestPrivateAccessCopyParityCountsDuplicatesAcrossPageBoundary(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	drainPrivateAccessMatcher(t, ws, false)
	_, err := ws.DB().Exec(`
UPDATE ra_private_control SET mode='compare';
ALTER TABLE resource_access_admission_roots RENAME TO actual_roots;
ALTER TABLE ra_private_roots RENAME TO actual_private_roots;
CREATE TABLE resource_access_admission_roots(kind TEXT,id TEXT,unconditional INTEGER,owner TEXT);
CREATE TABLE ra_private_roots(kind TEXT,id TEXT,unconditional INTEGER,owner TEXT);
CREATE INDEX copy_test_legacy ON resource_access_admission_roots(kind,id,unconditional,owner);
CREATE INDEX copy_test_private ON ra_private_roots(kind,id,unconditional,owner);
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
INSERT INTO resource_access_admission_roots SELECT 'test',printf('%04d',i),0,'owner' FROM n;
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<=?)
INSERT INTO resource_access_admission_roots SELECT 'test','last',0,'owner' FROM n;
INSERT INTO ra_private_roots SELECT * FROM resource_access_admission_roots;
DELETE FROM ra_private_roots WHERE rowid=(SELECT max(rowid) FROM ra_private_roots);
`, privateAccessParityPageSize, privateAccessParityPageSize)
	scopeMust(t, err)
	report := func(PrivateAccessCopyParityProgress) error { return nil }
	if err := ws.comparePrivateAccessCopyPages(ctx, report); err == nil || !strings.Contains(err.Error(), "root parity mismatch") {
		t.Fatalf("extra duplicate was skipped at the page cursor: %v", err)
	}
	_, err = ws.DB().Exec(`INSERT INTO ra_private_roots VALUES('test','last',0,'owner')`)
	scopeMust(t, err)
	scopeMust(t, ws.comparePrivateAccessCopyPages(ctx, report))
	var evaluated int64
	scopeMust(t, ws.DB().QueryRow(`SELECT evaluated FROM ra_private_copy_parity_v2`).Scan(&evaluated))
	if evaluated != 2*privateAccessParityPageSize+1 {
		t.Fatalf("evaluated %d facts, expected every duplicate and unique key", evaluated)
	}
}
