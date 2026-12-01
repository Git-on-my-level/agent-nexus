package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	blobs        *blobScan
	blobProgress CompressionProgress
	logf         func(string, ...any)
}

func newCompressionJob(db *sql.DB, blobRoot string, logf func(string, ...any)) *compressionJob {
	job := &compressionJob{db: db, logf: logf}
	if blobRoot != "" {
		job.blobs = &blobScan{root: filepath.Clean(blobRoot)}
	}
	return job
}

func (j *compressionJob) close() {
	if j.blobs != nil {
		j.blobs.close()
	}
}

func (j *compressionJob) step(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, compressionTickBudget)
	defer cancel()
	if j.rowClass < len(compressionTables) {
		table := compressionTables[j.rowClass]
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
	_, err = tx.ExecContext(ctx, `INSERT INTO storage_compression_state(class,done,visited,rewritten,bytes_before,bytes_after)
		VALUES(?,?,?,?,?,?) ON CONFLICT(class) DO UPDATE SET done=excluded.done,visited=visited+excluded.visited,
		rewritten=rewritten+excluded.rewritten,bytes_before=bytes_before+excluded.bytes_before,bytes_after=bytes_after+excluded.bytes_after`,
		blobCompressionClass, p.Done, p.Visited, p.Rewritten, p.BytesBefore, p.BytesAfter)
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
	job := newCompressionJob(w.db, blobRoot, log.Printf)
	defer job.close()
	delay := time.Second
	for compactMigrationWait(ctx, delay) {
		delay = compressionPause
		probeCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		ok, err := compressionWALGreen(probeCtx, w.db, w.layout.DatabasePath+"-wal")
		cancel()
		if err == nil && !ok {
			delay = time.Second
			continue
		}
		if err == nil {
			var done bool
			done, err = job.step(ctx)
			if done {
				return
			}
		}
		if err != nil && !compactMigrationRetryable(err) && !errors.Is(err, context.Canceled) {
			log.Printf("anx-core: storage compression maintenance failed class_index=%d: %v", job.rowClass, err)
			delay = time.Minute
		}
	}
}

func compressionWALGreen(ctx context.Context, db *sql.DB, path string) (bool, error) {
	stat, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && stat.Size() == 0 {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// The WAL's allocated length may stay large after a reset. Measure active
	// frames as well, but avoid repeatedly checkpointing a very large WAL.
	if stat.Size() > defaultWALWarnBytes {
		return false, nil
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	restore, err := sqliteutil.SetConnectionBusyTimeout(ctx, conn, 0)
	if err != nil {
		return false, err
	}
	defer restore()
	probe := sqliteWALCheckpointExecutor{conn: conn}
	p, err := probe.Passive(ctx)
	return p.busy == 0 && p.logFrames == p.checkpointedFrames, err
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
	var check string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return fmt.Errorf("sqlite quick_check: %s", check)
	}
	return nil
}
