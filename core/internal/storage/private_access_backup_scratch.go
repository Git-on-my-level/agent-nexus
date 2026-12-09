package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/klauspost/compress/zstd"
)

const (
	privateAccessBackupTempEnv = "ANX_BACKUP_VERIFY_TMPDIR"
	privateAccessBackupMargin  = 8 << 30
	privateAccessBackupTempDB  = "state.sqlite"
)

func privateAccessBackupSQLite(ctx context.Context, path string) (string, func(), error) {
	if !strings.HasSuffix(path, ".zst") {
		return path, func() {}, nil
	}
	dir := os.Getenv(privateAccessBackupTempEnv)
	if dir == "" {
		dir = os.TempDir()
	}
	return inflatePrivateAccessBackup(ctx, path, dir, filesystemFreeBytes)
}

func inflatePrivateAccessBackup(ctx context.Context, path, base string, freeBytes func(string) (int64, error)) (string, func(), error) {
	base, err := filepath.Abs(base)
	if err != nil {
		return "", nil, err
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		return "", nil, fmt.Errorf("resolve backup verification scratch volume: %w", err)
	}
	dir := filepath.Join(base, fmt.Sprintf("anx-backup-verification-%d", os.Geteuid()))
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0700) {
		return "", nil, errors.New("backup verification scratch directory must be private")
	}
	// Serialize verifiers on this scratch path. The kernel releases the lock
	// on process exit, so the next verifier can remove a SIGKILL orphan.
	lease, err := acquireScopeProcessLock(filepath.Join(dir, ".lock"))
	if err != nil {
		return "", nil, fmt.Errorf("lock backup verification scratch directory: %w", err)
	}
	raw := filepath.Join(dir, privateAccessBackupTempDB)
	cleanup := func() {
		_ = os.Remove(raw)
		_ = lease.Close()
	}
	keep := false
	defer func() {
		if !keep {
			cleanup()
		}
	}()
	if err := os.Remove(raw); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", nil, fmt.Errorf("remove interrupted backup verification file: %w", err)
	}

	free, err := freeBytes(dir)
	if err != nil {
		return "", nil, fmt.Errorf("measure free space for backup verification: %w", err)
	}
	if free <= privateAccessBackupMargin {
		return "", nil, privateAccessBackupSpaceError(free)
	}
	source, err := openPrivateAccessBackupFile(path)
	if err != nil {
		return "", nil, err
	}
	defer source.Close()
	compressed := privateAccessBackupReader{ctx, source}
	reader, err := zstd.NewReader(compressed, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return "", nil, err
	}
	defer reader.Close()
	// Hosted zstd streams need not declare their decoded size. Count without
	// writing, bounded by the available space minus the safety margin.
	budget := free - privateAccessBackupMargin
	size, err := io.Copy(io.Discard, io.LimitReader(privateAccessBackupReader{ctx, reader}, budget+1))
	if err != nil {
		return "", nil, err
	}
	if size > budget {
		return "", nil, privateAccessBackupSpaceError(free)
	}
	if size == 0 {
		return "", nil, errors.New("backup SQLite payload is empty")
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return "", nil, err
	}
	if err := reader.Reset(compressed); err != nil {
		return "", nil, err
	}
	free, err = freeBytes(dir)
	if err != nil {
		return "", nil, fmt.Errorf("remeasure free space for backup verification: %w", err)
	}
	if free < privateAccessBackupMargin || size > free-privateAccessBackupMargin {
		return "", nil, privateAccessBackupSpaceError(free)
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	file, err := os.OpenFile(raw, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", nil, err
	}
	decoded := privateAccessBackupReader{ctx, reader}
	_, copyErr := io.CopyN(file, decoded, size)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return "", nil, err
	}
	var extra [1]byte
	if n, err := io.ReadFull(decoded, extra[:]); n != 0 || err != io.EOF {
		return "", nil, errors.New("backup SQLite size changed during verification")
	}
	keep = true
	return raw, cleanup, nil
}

func privateAccessBackupSpaceError(free int64) error {
	return fmt.Errorf("insufficient scratch space for backup verification: %d bytes free; need the uncompressed SQLite payload plus 8 GiB (set %s to a larger volume)",
		free, privateAccessBackupTempEnv)
}
