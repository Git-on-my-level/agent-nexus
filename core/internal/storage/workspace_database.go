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

func initializeWorkspaceDatabase(ctx context.Context, path string) error {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".state-new-*")
	if err != nil {
		return err
	}
	draft := file.Name()
	defer os.Remove(draft)
	if err := file.Close(); err != nil {
		return err
	}

	// Initialize the header before WAL or any tables exist. Do this once,
	// outside the serving DSN so newly opened pool connections do not take
	// a write lock to reapply the pragma.
	dsn := url.URL{Scheme: "file", Path: draft, RawQuery: "mode=rw&_pragma=auto_vacuum(INCREMENTAL)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return err
	}
	_, writeErr := db.ExecContext(ctx, "PRAGMA user_version=0")
	if err := errors.Join(writeErr, db.Close()); err != nil {
		return fmt.Errorf("initialize sqlite database header: %w", err)
	}

	// Publish without overwriting a database created by a concurrent opener.
	if err := os.Link(draft, path); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("publish initialized sqlite database: %w", err)
	}
	return nil
}
