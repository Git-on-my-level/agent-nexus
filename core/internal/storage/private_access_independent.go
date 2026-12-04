package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const privateAccessIndependentVersion = 169

const privateAccessIndependentSchema = `
CREATE TABLE IF NOT EXISTS ra_private_independent(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
	stage INTEGER NOT NULL DEFAULT 0,
	input INTEGER NOT NULL DEFAULT 0,
	cursor1,cursor2,
	revision INTEGER NOT NULL DEFAULT 0,
	scan_revision INTEGER NOT NULL DEFAULT 0,
	legacy_parity_epoch INTEGER
);
INSERT INTO ra_private_independent(singleton) VALUES(1) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS ra_private_retired_targets(
	kind TEXT NOT NULL,id TEXT NOT NULL,PRIMARY KEY(kind,id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS ra_private_preflight(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	authorization_epoch INTEGER NOT NULL
);
`

// preparePrivateAccessScratch builds the independent projection on a
// disposable qualification database. The operator path verifies recovery
// evidence in the same transaction as the transition.
func (w *Workspace) preparePrivateAccessScratch(ctx context.Context) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := preparePrivateAccessIndependentTx(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func preparePrivateAccessIndependentTx(ctx context.Context, tx *sql.Tx) error {
	var enabled, pending, provenanceReady bool
	var mode string
	if err := tx.QueryRowContext(ctx, `
SELECT c.mode,i.enabled,EXISTS(SELECT 1 FROM ra_private_pending_scan),m.phase=?
FROM ra_private_control c CROSS JOIN ra_private_independent i CROSS JOIN ra_private_migration m`,
		len(privateAccessProvenancePages)).Scan(&mode, &enabled, &pending, &provenanceReady); err != nil {
		return err
	}
	if enabled {
		return nil
	}
	if mode == "on" || pending || !provenanceReady {
		return errors.New("finish the Release A scan and provenance copy, then use compare mode to prepare the independent writer")
	}
	if err := removePrivateAccessFeed(ctx, tx); err != nil {
		return err
	}
	if err := installPrivateAccessMatcher(ctx, tx); err != nil {
		return err
	}
	if err := installPrivateAccessIndependentQueue(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE ra_private_migration SET version=?;
UPDATE ra_private_independent SET enabled=1,revision=1 WHERE singleton=1;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,0);`, privateAccessIndependentVersion); err != nil {
		return err
	}
	return nil
}

func removePrivateAccessFeed(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type='trigger'
AND (name GLOB 'ra_private_sync_*' OR name GLOB 'ra_private_graph_*' OR name GLOB 'ra_private_queue_*')`)
	if err != nil {
		return err
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		names = append(names, name)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, err := tx.ExecContext(ctx, "DROP TRIGGER "+quoteSQLiteIdent(name)); err != nil {
			return fmt.Errorf("detach private projection trigger %s: %w", name, err)
		}
	}
	return nil
}

const privateAccessIndependentQueue = `
UPDATE ra_private_independent SET revision=revision+1,
scan_revision=CASE WHEN NOT EXISTS(SELECT 1 FROM ra_private_pending_scan) THEN revision+1 ELSE scan_revision END
WHERE singleton=1;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2) ON CONFLICT DO NOTHING;
`

// Scope per-identity changes to a reached vertex. An insertion of the first
// closure label also queues a pass, so earlier sources can match its spelling.
func installPrivateAccessIndependentQueue(ctx context.Context, tx *sql.Tx) error {
	programs := []string{
		`CREATE TRIGGER ra_private_independent_reach AFTER INSERT ON ra_private_closure
WHEN (SELECT count(*) FROM (SELECT 1 FROM ra_private_closure WHERE (kind,id)=(NEW.kind,NEW.id) LIMIT 2))=1
BEGIN DELETE FROM ra_private_retired_targets WHERE (kind,id)=(NEW.kind,NEW.id);
` + privateAccessIndependentQueue + ` END`,
		`CREATE TRIGGER ra_private_independent_retract AFTER DELETE ON ra_private_closure
WHEN NOT EXISTS(SELECT 1 FROM ra_private_closure WHERE (kind,id)=(OLD.kind,OLD.id))
BEGIN INSERT INTO ra_private_retired_targets VALUES(OLD.kind,OLD.id) ON CONFLICT DO NOTHING;
` + privateAccessIndependentQueue + ` END`,
	}
	programs = append(programs, privateAccessIdentityChangeTriggers()...)
	for _, program := range programs {
		if _, err := tx.ExecContext(ctx, program); err != nil {
			return err
		}
	}
	return nil
}
