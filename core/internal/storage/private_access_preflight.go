package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"modernc.org/sqlite"
)

// Verify before changing the live projection by building the independent
// projection on a SQLite online backup. The serving workspace keeps its
// original reader, writer and journal until an operator runs prepare.
func (w *Workspace) verifyPrivateAccessPreflight(ctx context.Context) error {
	var epoch int64
	var ready bool
	if err := w.db.QueryRowContext(ctx, `
SELECT e.version,c.mode='compare' AND m.phase=? AND NOT EXISTS(SELECT 1 FROM ra_private_pending_scan)
FROM resource_access_epoch e CROSS JOIN ra_private_control c CROSS JOIN ra_private_migration m
WHERE e.singleton=1`, len(privateAccessProvenancePages)).Scan(&epoch, &ready); err != nil {
		return err
	}
	if !ready {
		return errors.New("preparation parity requires compare mode and completed Release A scan and provenance")
	}
	dir, err := os.MkdirTemp("", "anx-private-parity-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "state.sqlite")
	if err := copyPrivateAccessSQLite(ctx, w.db, path); err != nil {
		return err
	}
	copyDB, err := sql.Open("sqlite", sqliteDSN(path)+"&mode=rw")
	if err != nil {
		return err
	}
	defer copyDB.Close()
	copyDB.SetMaxOpenConns(1)
	copied := &Workspace{db: copyDB, offline: true}
	if err := copied.preparePrivateAccessScratch(ctx); err != nil {
		return err
	}
	for {
		done, err := copied.MaintainPrivateAccessBatch(ctx)
		if err != nil {
			return err
		}
		if done {
			break
		}
	}
	if err := copied.VerifyPrivateAccessLegacyParity(ctx); err != nil {
		return err
	}
	result, err := w.db.ExecContext(ctx, `
INSERT INTO ra_private_preflight
SELECT 1,version FROM resource_access_epoch WHERE singleton=1 AND version=?
ON CONFLICT(singleton) DO UPDATE SET authorization_epoch=excluded.authorization_epoch`, epoch)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return errors.New("workspace authorization changed during parity; stop writers and rerun verify-parity")
	}
	return err
}

func copyPrivateAccessSQLite(ctx context.Context, db *sql.DB, path string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(raw any) (err error) {
		source, ok := raw.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return fmt.Errorf("SQLite connection %T does not support online backup", raw)
		}
		backup, err := source.NewBackup(path)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, backup.Finish()) }()
		for ctx.Err() == nil {
			more, err := backup.Step(1024)
			if err != nil || !more {
				return err
			}
		}
		return ctx.Err()
	})
}
