package storage

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/sqliteutil"
)

const blobCompressionClass = "local_blobs"

// Walk the store in bounded directory reads. Only the two supported layouts
// are traversed. Unrelated files and staging files are ignored.
type blobScan struct {
	root     string
	dirs     []*os.File
	entries  [][]os.DirEntry
	pending  string
	started  bool
	examined int
}

func (s *blobScan) close() {
	for _, dir := range s.dirs {
		_ = dir.Close()
	}
	s.dirs = nil
}

func (s *blobScan) open(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	s.dirs = append(s.dirs, f)
	s.entries = append(s.entries, nil)
	return nil
}

func (s *blobScan) next(ctx context.Context) (string, bool, error) {
	if !s.started {
		if err := s.open(s.root); err != nil {
			return "", errors.Is(err, os.ErrNotExist), err
		}
		s.started = true
	}
	for len(s.dirs) > 0 && s.examined < compressionRowLimit {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		top := len(s.dirs) - 1
		dir := s.dirs[top]
		batch := s.entries[top]
		if len(batch) == 0 {
			var err error
			batch, err = dir.ReadDir(32)
			if errors.Is(err, io.EOF) {
				_ = dir.Close()
				s.dirs = s.dirs[:top]
				s.entries = s.entries[:top]
				continue
			}
			if err != nil {
				return "", false, err
			}
		}
		entry := batch[0]
		s.entries[top] = batch[1:]
		s.examined++
		name := entry.Name()
		path := filepath.Join(dir.Name(), name)
		if top < 2 && entry.IsDir() && isHexName(name, 2) {
			if err := s.open(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", false, err
			}
		} else if (top == 0 || top == 2) && entry.Type().IsRegular() && isHexName(name, 64) {
			if top == 0 || (s.dirs[1].Name() == filepath.Join(s.root, name[:2]) && filepath.Base(dir.Name()) == name[2:4]) {
				return path, false, nil
			}
		}
	}
	return "", len(s.dirs) == 0, nil
}

func isHexName(name string, size int) bool {
	if len(name) != size || strings.ToLower(name) != name {
		return false
	}
	_, err := hex.DecodeString(name)
	return err == nil
}

func (s *blobScan) tick(ctx context.Context, db *sql.DB) (CompressionProgress, int, error) {
	p := CompressionProgress{Class: blobCompressionClass}
	var skipped int
	var bytesRead int64
	s.examined = 0
	// Every file is indivisible. Yield after 16 objects or 4 MiB of read
	// input, whichever comes first. Compression and fsync run outside SQLite.
	for p.Visited < 16 && bytesRead < compressionByteLimit {
		if s.pending == "" {
			path, done, err := s.next(ctx)
			if errors.Is(err, os.ErrNotExist) && done {
				p.Done = true
				return p, skipped, nil
			}
			if err != nil || path == "" {
				p.Done = done
				return p, skipped, err
			}
			s.pending = path
		}
		before, after, read, mismatch, err := compressBlob(ctx, db, s.pending)
		if err != nil {
			return p, skipped, err
		}
		bytesRead += read
		s.pending = ""
		p.Visited++
		if mismatch {
			skipped++
		}
		if before != 0 {
			p.Rewritten++
			p.BytesBefore += before
			p.BytesAfter += after
		}
	}
	return p, skipped, nil
}

func compressBlob(ctx context.Context, db *sql.DB, path string) (before, after, bytesRead int64, mismatch bool, err error) {
	rewrite, bytesRead, mismatch, err := blob.PrepareLocalRewrite(ctx, path, filepath.Base(path))
	if rewrite == nil {
		return 0, 0, bytesRead, mismatch, err
	}
	defer rewrite.Close()
	before, after, err = publishCompressedBlob(ctx, db, rewrite)
	return before, after, bytesRead, false, err
}

func publishCompressedBlob(ctx context.Context, db *sql.DB, rewrite *blob.LocalRewrite) (before, after int64, err error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, db)
	if err != nil {
		return 0, 0, err
	}
	defer cleanup()
	// Acquire the shared SQLite write lock even when opened with a deferred
	// connector. This UPDATE matches zero rows and never fires a trigger.
	if _, err := tx.ExecContext(ctx, `UPDATE storage_compression_state SET done=done WHERE 0`); err != nil {
		return 0, 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	published, err := rewrite.Publish()
	cleanup()
	if err != nil || !published {
		return 0, 0, err
	}
	return rewrite.Before, rewrite.After, rewrite.SyncDirectory()
}
