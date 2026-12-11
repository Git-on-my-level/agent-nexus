package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// errBackupScratchNotPrivate is the privacy failure for a scratch path this
// process must not use. Callers may fall back to a new directory; other
// errors are returned as-is.
var errBackupScratchNotPrivate = errors.New("backup verification scratch directory must be private")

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
	return inflatePrivateAccessBackup(ctx, path, dir, privateAccessBackupFreeBytes)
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
	dir, ephemeral, err := preparePrivateAccessBackupScratch(base)
	if err != nil {
		return "", nil, err
	}
	// Serialize verifiers on this scratch path. The kernel releases the lock
	// on process exit, so the next verifier can remove a SIGKILL orphan.
	lease, err := acquireScopeProcessLock(filepath.Join(dir, ".lock"))
	if err != nil {
		removePrivateAccessBackupScratch(dir, ephemeral)
		return "", nil, fmt.Errorf("lock backup verification scratch directory: %w", err)
	}
	raw := filepath.Join(dir, privateAccessBackupTempDB)
	cleanup := func() {
		_ = os.Remove(raw)
		_ = lease.Close()
		removePrivateAccessBackupScratch(dir, ephemeral)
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
	if err := securePrivateAccessBackupPayload(raw); err != nil {
		_ = file.Close()
		_ = os.Remove(raw)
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

// preparePrivateAccessBackupScratch returns a directory owned by the current
// user that other accounts cannot read. Mode 0700 does not prove ownership,
// and on Windows os.Geteuid is always -1, so the predictable name is per
// user and a path this user does not own is not used. Verification continues
// in a unique directory on the same volume; a pre-created path cannot block
// pinning or receive the decoded database.
func preparePrivateAccessBackupScratch(base string) (string, bool, error) {
	name, err := privateAccessBackupScratchName()
	if err != nil {
		return "", false, err
	}
	dir := filepath.Join(base, name)
	err = os.Mkdir(dir, 0700)
	if err == nil {
		// Umask can clear owner bits. The directory is empty and ours.
		if err := os.Chmod(dir, 0700); err != nil {
			_ = os.Remove(dir)
			return "", false, err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return "", false, err
	}
	if err := securePrivateAccessBackupScratch(dir); err != nil {
		if !errors.Is(err, errBackupScratchNotPrivate) {
			return "", false, err
		}
		return fallbackPrivateAccessBackupScratch(base)
	}
	return dir, false, nil
}

func fallbackPrivateAccessBackupScratch(base string) (string, bool, error) {
	dir, err := os.MkdirTemp(base, "anx-backup-verification-")
	if err != nil {
		return "", false, err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		_ = os.Remove(dir)
		return "", false, err
	}
	if err := securePrivateAccessBackupScratch(dir); err != nil {
		_ = os.Remove(dir)
		return "", false, err
	}
	return dir, true, nil
}

func removePrivateAccessBackupScratch(dir string, ephemeral bool) {
	if !ephemeral {
		return
	}
	_ = os.Remove(filepath.Join(dir, ".lock"))
	_ = os.Remove(dir)
}
