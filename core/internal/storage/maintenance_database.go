package storage

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
)

// OpenMaintenanceDatabase opens an existing workspace for short, SQLite-only
// operations alongside the server. It does not acquire the serving lease or run
// startup, migrations, or background jobs.
func OpenMaintenanceDatabase(workspaceRoot string, writable bool) (*sql.DB, error) {
	path, err := filepath.Abs(NewLayout(workspaceRoot).DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace database path: %w", err)
	}
	mode := "ro"
	if writable {
		mode = "rw"
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode + "&_pragma=busy_timeout(20000)&_txlock=immediate"}
	// Respect the existing journal configuration. Write transactions reserve the
	// writer before reading so concurrent WAL writers can use the busy timeout.
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}
