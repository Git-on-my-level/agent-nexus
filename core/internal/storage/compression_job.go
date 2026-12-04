package storage

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"

	"agent-nexus-core/internal/sqliteutil"
	"agent-nexus-core/internal/storagecodec"
)

type compressionJob struct {
	db           *sql.DB
	rowClass     int
	tables       []compressionTable
	blobs        *blobScan
	blobProgress CompressionProgress
	logf         func(string, ...any)
}

func newCompressionJob(ctx context.Context, db *sql.DB, blobRoot string, logf func(string, ...any)) (*compressionJob, error) {
	job := &compressionJob{db: db, logf: logf}
	tables, err := activeCompressionTables(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, table := range tables {
		done, err := compressionClassDone(ctx, db, table.table)
		if err != nil {
			return nil, err
		}
		if !done {
			job.tables = append(job.tables, table)
		}
	}
	if blobRoot != "" {
		root, err := filepath.Abs(blobRoot)
		if err != nil {
			return nil, err
		}
		var done bool
		err = db.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM storage_compression_state WHERE class=? AND cursor=? AND done=1)`,
			blobCompressionClass, []byte(root)).Scan(&done)
		if err != nil {
			return nil, err
		}
		if !done {
			job.blobs = &blobScan{root: root}
		}
	}
	return job, nil
}

func compressionClassDone(ctx context.Context, db *sql.DB, class string) (bool, error) {
	var done bool
	err := db.QueryRowContext(ctx, `SELECT done FROM storage_compression_state WHERE class=?`, class).Scan(&done)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return done, err
}

func (j *compressionJob) close() {
	if j.blobs != nil {
		j.blobs.close()
	}
}

func (j *compressionJob) step(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, compressionTickBudget)
	defer cancel()
	if j.rowClass < len(j.tables) {
		table := j.tables[j.rowClass]
		progress, err := compressRows(ctx, j.db, table)
		if err != nil {
			return false, err
		}
		if progress.Done {
			j.rowClass++
		}
		j.report(progress)
		return false, nil
	}
	if j.blobs == nil {
		return true, nil
	}
	p, skipped, err := j.blobs.tick(ctx, j.db)
	j.blobProgress.Visited += p.Visited
	j.blobProgress.Rewritten += p.Rewritten
	j.blobProgress.BytesBefore += p.BytesBefore
	j.blobProgress.BytesAfter += p.BytesAfter
	j.blobProgress.Done = p.Done
	if skipped > 0 {
		j.logf("anx-core: storage compression stage=blob_verify skipped_hash_mismatch=%d", skipped)
	}
	j.report(p)
	if err != nil {
		return false, err
	}
	if err := j.saveBlobProgress(ctx); err != nil {
		return false, err
	}
	return p.Done, nil
}

func (j *compressionJob) report(p CompressionProgress) {
	if p.Rewritten != 0 || p.Done {
		j.logf("anx-core: storage compression class=%s visited=%d rewritten=%d bytes_before=%d bytes_after=%d done=%t",
			p.Class, p.Visited, p.Rewritten, p.BytesBefore, p.BytesAfter, p.Done)
	}
}

func (j *compressionJob) saveBlobProgress(ctx context.Context) error {
	p := j.blobProgress
	if p.Visited == 0 && !p.Done {
		return nil
	}
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, j.db)
	if err != nil {
		return err
	}
	defer cleanup()
	// The local blob class uses cursor for its root. Discard progress from a
	// different store (or from before root tracking) in the same transaction.
	root := []byte(j.blobs.root)
	if _, err := tx.ExecContext(ctx, `DELETE FROM storage_compression_state WHERE class=? AND cursor IS NOT ?`, blobCompressionClass, root); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO storage_compression_state(class,cursor,done,visited,rewritten,bytes_before,bytes_after)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(class) DO UPDATE SET done=max(done,excluded.done),visited=visited+excluded.visited,
		rewritten=rewritten+excluded.rewritten,bytes_before=bytes_before+excluded.bytes_before,bytes_after=bytes_after+excluded.bytes_after`,
		blobCompressionClass, root, p.Done, p.Visited, p.Rewritten, p.BytesBefore, p.BytesAfter)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	j.blobProgress = CompressionProgress{}
	return nil
}

// RunStorageCompression rewrites one chunk at a time while core is serving.
func (w *Workspace) RunStorageCompression(ctx context.Context, blobRoot string) {
	mode, err := storagecodec.Environment()
	if err != nil || mode != storagecodec.On {
		return
	}
	job, err := newCompressionJob(ctx, w.db, blobRoot, log.Printf)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("anx-core: read storage compression progress: %v", err)
		}
		return
	}
	defer job.close()
	if len(job.tables) == 0 && job.blobs == nil {
		return
	}
	delay := time.Second
	var nextCheckpoint time.Time
	var checkpoint walCheckpointResult
	for compactMigrationWait(ctx, delay) {
		delay = compressionPause
		probeCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		ok, err := w.compressionWALGreen(probeCtx, &nextCheckpoint, &checkpoint)
		cancel()
		if err == nil && !ok {
			delay = 2 * time.Second
			continue
		}
		if err == nil {
			var done bool
			done, err = job.step(ctx)
			if done {
				return
			}
		}
		if err != nil {
			delay = 2 * time.Second
			if !compactMigrationRetryable(err) && !errors.Is(err, context.Canceled) {
				log.Printf("anx-core: storage compression maintenance failed class_index=%d: %v", job.rowClass, err)
				delay = time.Minute
			}
		}
	}
}

func (w *Workspace) compressionWALGreen(ctx context.Context, nextCheckpoint *time.Time, checkpoint *walCheckpointResult) (bool, error) {
	warnBytes := defaultWALWarnBytes
	if watchdog := w.walWatchdog; watchdog != nil {
		warnBytes = watchdog.config.warnBytes
		if watchdog.lastPinned.Load() {
			return false, nil
		}
	}
	stat, err := os.Stat(w.layout.DatabasePath + "-wal")
	if errors.Is(err, os.ErrNotExist) || err == nil && stat.Size() == 0 {
		return true, nil
	}
	if err != nil || stat.Size() > warnBytes {
		return false, err
	}
	now := time.Now()
	if !now.Before(*nextCheckpoint) {
		result, err := compressionCheckpoint(ctx, w.db)
		if err != nil {
			return false, err
		}
		*checkpoint = result
		*nextCheckpoint = now.Add(2 * time.Second)
	}
	return checkpoint.safeForMaintenance(stat.Size(), warnBytes), nil
}

func compressionCheckpoint(ctx context.Context, db *sql.DB) (walCheckpointResult, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return walCheckpointResult{}, err
	}
	probe := sqliteWALCheckpointExecutor{conn: conn}
	defer probe.Close(ctx)
	restore, err := sqliteutil.SetConnectionBusyTimeout(ctx, conn, 0)
	if err != nil {
		return walCheckpointResult{}, err
	}
	defer restore()
	return probe.Passive(ctx)
}

func localBlobCompressionStatus(ctx context.Context, db *sql.DB) (CompressionProgress, error) {
	p := CompressionProgress{Class: blobCompressionClass}
	err := db.QueryRowContext(ctx, `SELECT done,visited,rewritten,bytes_before,bytes_after
		FROM storage_compression_state WHERE class=?`, blobCompressionClass).
		Scan(&p.Done, &p.Visited, &p.Rewritten, &p.BytesBefore, &p.BytesAfter)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return p, err
}

func verifyQuickCheck(ctx context.Context, db *sql.DB) error {
	return verifySQLiteCheck(ctx, db, "PRAGMA quick_check")
}

func verifySQLiteCheck(ctx context.Context, db *sql.DB, pragma string) error {
	rows, err := db.QueryContext(ctx, pragma)
	if err != nil {
		return err
	}
	defer rows.Close()
	var check string
	if !rows.Next() {
		return errors.Join(errors.New("SQLite check returned no result"), rows.Err())
	}
	if err := rows.Scan(&check); err != nil {
		return err
	}
	if check != "ok" || rows.Next() {
		return errors.New("SQLite check reported corruption")
	}
	return rows.Err()
}
