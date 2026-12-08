package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

func initializeWorkspaceDatabase(ctx context.Context, path string) (bool, error) {
	return initializeWorkspaceDatabaseWithLink(ctx, path, os.Link)
}

// The bool reports that this call published a new empty header. Callers may
// replace that file before the first connection opens; an existing database
// is left untouched.
func initializeWorkspaceDatabaseWithLink(ctx context.Context, path string, link func(string, string) error) (bool, error) {
	info, err := os.Stat(path)
	if err == nil && info.Size() > 0 || err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	dir := filepath.Dir(path)
	// Serialize creation with another core while a fallback destination is
	// visible with an empty header. Existing databases take no extra lock.
	lease, err := acquireScopeProcessLock(filepath.Join(dir, ".scope-serving.lock"))
	if err != nil {
		return false, err
	}
	defer lease.Close()
	info, err = os.Stat(path)
	if err == nil {
		if info.Size() == 0 {
			return true, initializeWorkspaceHeader(ctx, path)
		}
		return false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	draftDir, err := os.MkdirTemp(dir, ".state-new-*")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(draftDir)
	draft := filepath.Join(draftDir, filepath.Base(path))
	if err := createEmptyWorkspaceDatabase(draft); err != nil {
		return false, err
	}
	if err := initializeWorkspaceHeader(ctx, draft); err != nil {
		return false, err
	}
	// Publish without overwriting a database created by a concurrent opener.
	linkErr := link(draft, path)
	if errors.Is(linkErr, os.ErrExist) {
		return false, nil
	}
	if linkErr == nil {
		return true, nil
	}
	// Some filesystems refuse hardlinks. Keep the same creation mode (0644 before umask, as SQLite itself creates it) and
	// reserve the destination exclusively before initializing it in place.
	if err := createEmptyWorkspaceDatabase(path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return false, nil
		}
		return false, fmt.Errorf("publish initialized sqlite database: %w", errors.Join(linkErr, err))
	}
	return true, initializeWorkspaceHeader(ctx, path)
}

func createEmptyWorkspaceDatabase(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

func initializeWorkspaceHeader(ctx context.Context, path string) error {
	// Set the mode before WAL or any tables exist. Keep this pragma out of
	// the serving DSN so pooled connections never reapply it.
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_pragma=auto_vacuum(INCREMENTAL)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return err
	}
	_, writeErr := db.ExecContext(ctx, "PRAGMA user_version=0")
	if err := errors.Join(writeErr, db.Close()); err != nil {
		return fmt.Errorf("initialize sqlite database header: %w", err)
	}
	return nil
}
