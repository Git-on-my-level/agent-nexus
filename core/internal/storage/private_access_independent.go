package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// privateAccessIndependentVersion is the private-access journal version that
// marks a workspace whose projection is maintained by the independent writer.
// Builds that only know the Release A journal refuse to open it.
const privateAccessIndependentVersion = 176

// The cursor names its input instead of storing an ordinal, so a binary with
// a different input list never resumes another input's cursor. The matcher
// fingerprint covers every generated program (see private_access_programs.go).
const privateAccessIndependentSchema = `
CREATE TABLE IF NOT EXISTS ra_private_independent(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
	stage INTEGER NOT NULL DEFAULT 0,
	input_name TEXT,
	cursor1,cursor2,
	revision INTEGER NOT NULL DEFAULT 0,
	scan_revision INTEGER NOT NULL DEFAULT 0,
	matcher_fingerprint TEXT
);
INSERT INTO ra_private_independent(singleton) VALUES(1) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS ra_private_series_unknown(
	series TEXT NOT NULL,labels TEXT NOT NULL,PRIMARY KEY(series,labels)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS ra_private_retired_targets(
	kind TEXT NOT NULL,id TEXT NOT NULL,PRIMARY KEY(kind,id)
) WITHOUT ROWID;
`

// PreparePrivateAccessIndependent switches a compare-mode workspace from the
// Release A feed to the independent writer. The legacy ledger stays in place
// and remains the compare baseline; Part 2 retires it.
func (w *Workspace) PreparePrivateAccessIndependent(ctx context.Context) error {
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
	// Streams whose compacted history lost contributors stay uncertain until
	// their adapter's data is deleted. The set only ever shrinks.
	if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_series_unknown
SELECT series,labels FROM resource_access_series_unknown WHERE true ON CONFLICT DO NOTHING`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE ra_private_migration SET version=?;
UPDATE ra_private_independent SET enabled=1 WHERE singleton=1;`, privateAccessIndependentVersion); err != nil {
		return err
	}
	return reinstallPrivateAccessMatcher(ctx, tx)
}

// The Release A feed copies the legacy ledger. The independent writer owns
// the projection from here on, so the copies must stop in the same commit.
func removePrivateAccessFeed(ctx context.Context, tx *sql.Tx) error {
	return dropPrivateAccessObjects(ctx, tx, `type='trigger'
AND (name GLOB 'ra_private_sync_*' OR name GLOB 'ra_private_graph_*' OR name GLOB 'ra_private_queue_*')`)
}

func dropPrivateAccessObjects(ctx context.Context, tx *sql.Tx, where string) error {
	rows, err := tx.QueryContext(ctx, `SELECT type,name FROM sqlite_schema WHERE `+where+` ORDER BY type DESC,name`)
	if err != nil {
		return err
	}
	var objects [][2]string
	for rows.Next() {
		var kind, name string
		if err := rows.Scan(&kind, &name); err != nil {
			rows.Close()
			return err
		}
		objects = append(objects, [2]string{kind, name})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, object := range objects {
		if _, err := tx.ExecContext(ctx, "DROP "+object[0]+" IF EXISTS "+quoteSQLiteIdent(object[1])); err != nil {
			return fmt.Errorf("drop private access %s %s: %w", object[0], object[1], err)
		}
	}
	return nil
}

// ensurePrivateAccessIndependentMatcher compares the installed programs with
// this binary's. Any difference, including an optional table appearing or a
// matcher edited by an earlier build, rebuilds every program and restarts the
// conservative scan in one transaction. Readers fall back while it runs.
func ensurePrivateAccessIndependentMatcher(ctx context.Context, tx *sql.Tx) error {
	var enabled bool
	var stored sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT enabled,matcher_fingerprint FROM ra_private_independent WHERE singleton=1`).
		Scan(&enabled, &stored); err != nil || !enabled {
		return err
	}
	programs, err := privateAccessMatcherProgramSet(ctx, tx)
	if err != nil {
		return err
	}
	if stored.Valid && stored.String == programs.fingerprint {
		return nil
	}
	return reinstallPrivateAccessMatcher(ctx, tx)
}

func reinstallPrivateAccessMatcher(ctx context.Context, tx *sql.Tx) error {
	programs, err := privateAccessMatcherProgramSet(ctx, tx)
	if err != nil {
		return err
	}
	if err := dropPrivateAccessObjects(ctx, tx, privateAccessMatcherObjects); err != nil {
		return err
	}
	if err := programs.install(ctx, tx); err != nil {
		return err
	}
	if err := rebuildPrivateAccessIdentities(ctx, tx); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
UPDATE ra_private_independent SET stage=0,input_name=NULL,cursor1=NULL,cursor2=NULL,
revision=revision+1,scan_revision=revision+1,matcher_fingerprint=? WHERE singleton=1;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,0) ON CONFLICT(singleton)
DO UPDATE SET phase=0,batches_completed=0,last_kind=NULL,last_id=NULL,last_unconditional=NULL,last_owner=NULL;
UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1;`, programs.fingerprint)
	return err
}

// Every object the independent writer generates. The candidate scratch table
// is always empty between statements, so it is rebuilt with the programs.
const privateAccessMatcherObjects = `(type IN ('trigger','view') AND (
	name GLOB 'ra_private_match_*' OR name GLOB 'ra_private_matcher_*' OR name GLOB 'ra_private_identity_*'
	OR name GLOB 'ra_private_independent_*' OR name GLOB 'ra_private_revision_parent_*'
	OR name GLOB 'ra_private_republish_*' OR name GLOB 'ra_private_refresh_*'
	OR name GLOB 'ra_private_pruned_artifact_*' OR name GLOB 'ra_private_receipt_visibility_*'
	OR name GLOB 'access_epoch_pm_records_*'))
OR (type='table' AND name='ra_private_match_candidates')
OR (type='index' AND name IN ('ra_private_matches_source','ra_private_identity_key'))`

const privateAccessIndependentQueue = `
UPDATE ra_private_independent SET revision=revision+1,
scan_revision=CASE WHEN NOT EXISTS(SELECT 1 FROM ra_private_pending_scan) THEN revision+1 ELSE scan_revision END
WHERE singleton=1;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2) ON CONFLICT DO NOTHING;
`

// Scope per-identity changes to a reached vertex. An insertion of the first
// closure label also queues a pass, so earlier sources can match its spelling.
// Starting any pass advances the epoch: a proof pinned while settled must not
// survive into a scan whose readers fall back.
func privateAccessIndependentQueuePrograms() []string {
	programs := []string{
		`CREATE TRIGGER ra_private_independent_reach AFTER INSERT ON ra_private_closure
WHEN (SELECT count(*) FROM (SELECT 1 FROM ra_private_closure WHERE (kind,id)=(NEW.kind,NEW.id) LIMIT 2))=1
BEGIN DELETE FROM ra_private_retired_targets WHERE (kind,id)=(NEW.kind,NEW.id);
` + privateAccessIndependentQueue + ` END`,
		`CREATE TRIGGER ra_private_independent_retract AFTER DELETE ON ra_private_closure
WHEN NOT EXISTS(SELECT 1 FROM ra_private_closure WHERE (kind,id)=(OLD.kind,OLD.id))
BEGIN INSERT INTO ra_private_retired_targets VALUES(OLD.kind,OLD.id) ON CONFLICT DO NOTHING;
` + privateAccessIndependentQueue + ` END`,
		`CREATE TRIGGER ra_private_independent_scan_epoch AFTER INSERT ON ra_private_pending_scan BEGIN
UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1;
END`,
	}
	return append(programs, privateAccessIdentityChangeTriggers()...)
}

// privateAccessIndependentSettled reports whether readers may use the
// projection alone: mode on, the independent writer enabled and no scan.
const privateAccessIndependentSettledSQL = `SELECT c.mode='on' AND i.enabled AND NOT EXISTS(SELECT 1 FROM ra_private_pending_scan)
FROM ra_private_control c CROSS JOIN ra_private_independent i WHERE c.singleton=1 AND i.singleton=1`
