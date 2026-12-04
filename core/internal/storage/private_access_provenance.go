package storage

import (
	"context"
	"database/sql"
	"fmt"

	"agent-nexus-core/internal/resourceaccess"
)

// Keep this additive migration outside the authority ledger. The previous
// fenced loader rejects unknown versions even when their DDL is additive.
// Keep the preview version readable after assigning the final Release A
// version at merge.
const privateAccessPreviewVersion = 167
const privateAccessReleaseAVersion = 166

const privateAccessChunk = 128
const privateAccessProvenanceEdgeChunk = 16 // Edge pages can decode multiple contributors per row.

const privateAccessProvenanceSchema = `
CREATE TABLE ra_private_migration(
	version INTEGER PRIMARY KEY, phase INTEGER NOT NULL DEFAULT 0, cursor INTEGER
);
CREATE TABLE ra_private_provenance_atoms(
	source_kind TEXT NOT NULL, source_id TEXT NOT NULL,
	stored_ref TEXT COLLATE NOCASE NOT NULL, atom BLOB NOT NULL,
	PRIMARY KEY(source_kind,source_id,stored_ref)
) WITHOUT ROWID;
CREATE TABLE ra_private_provenance_wakeups(
	id TEXT NOT NULL, ref TEXT NOT NULL, navigation INTEGER NOT NULL, atom BLOB NOT NULL,
	PRIMARY KEY(id,ref,navigation,atom)
) WITHOUT ROWID;
CREATE TABLE ra_private_provenance_tombstones(
	kind TEXT NOT NULL, id TEXT NOT NULL, ref TEXT NOT NULL, owner TEXT NOT NULL,
	PRIMARY KEY(kind,id,ref,owner)
) WITHOUT ROWID;
CREATE TRIGGER ra_private_provenance_atom_delete AFTER DELETE ON resource_access_edges BEGIN
	DELETE FROM ra_private_provenance_atoms WHERE source_kind=OLD.source_kind
	AND source_id=OLD.source_id AND stored_ref=OLD.target_ref;
END;
CREATE TRIGGER ra_private_provenance_tombstone_insert AFTER INSERT ON resource_access_tombstones BEGIN
	INSERT INTO ra_private_provenance_tombstones VALUES(NEW.kind,NEW.id,NEW.ref,NEW.owner) ON CONFLICT DO NOTHING;
END;
CREATE TRIGGER ra_private_provenance_tombstone_delete AFTER DELETE ON resource_access_tombstones BEGIN
	DELETE FROM ra_private_provenance_tombstones WHERE (kind,id,ref,owner)=(OLD.kind,OLD.id,OLD.ref,OLD.owner);
END;
CREATE TRIGGER ra_private_provenance_tombstone_update AFTER UPDATE ON resource_access_tombstones BEGIN
	DELETE FROM ra_private_provenance_tombstones WHERE (kind,id,ref,owner)=(OLD.kind,OLD.id,OLD.ref,OLD.owner);
	INSERT INTO ra_private_provenance_tombstones VALUES(NEW.kind,NEW.id,NEW.ref,NEW.owner) ON CONFLICT DO NOTHING;
END;
CREATE TRIGGER ra_private_provenance_wakeup_insert AFTER INSERT ON resource_access_admission_keys
WHEN NEW.origin='historical_wakeup' BEGIN
	INSERT INTO ra_private_provenance_wakeups VALUES(NEW.id,NEW.ref,NEW.navigation,NEW.atom) ON CONFLICT DO NOTHING;
END;
CREATE TRIGGER ra_private_provenance_wakeup_delete AFTER DELETE ON resource_access_admission_keys
WHEN OLD.origin='historical_wakeup' BEGIN
	DELETE FROM ra_private_provenance_wakeups WHERE (id,ref,navigation,atom)=(OLD.id,OLD.ref,OLD.navigation,OLD.atom);
END;
`

// InitializePrivateAccessIndex runs before serving. The history copy runs
// after startup, so opening a large workspace requires only additive DDL.
func (w *Workspace) InitializePrivateAccessIndex(ctx context.Context) error {
	return initializePrivateAccessIndex(ctx, w.db)
}

func initializePrivateAccessIndex(ctx context.Context, db *sql.DB) error {
	return initializePrivateAccessIndexAtVersion(ctx, db, privateAccessReleaseAVersion)
}

func initializePrivateAccessIndexAtVersion(ctx context.Context, db *sql.DB, releaseVersion int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	exists, err := sqliteTableExists(ctx, tx, "ra_private_migration")
	if err != nil {
		return err
	}
	if exists {
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT version FROM ra_private_migration`).Scan(&version); err != nil {
			return err
		}
		if version != privateAccessPreviewVersion && version != releaseVersion &&
			!(version == privateAccessIndependentVersion && releaseVersion == privateAccessReleaseAVersion) {
			return fmt.Errorf("unsupported private access journal version %d; open this workspace with an Agent Nexus build that supports that journal version", version)
		}
		if err := installPrivateAccessIndex(ctx, tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	finish := reportMigrationProgress(ctx, releaseVersion)
	defer finish()
	if _, err := tx.ExecContext(ctx, privateAccessProvenanceSchema); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_migration(version) VALUES(?)`, releaseVersion); err != nil {
		return err
	}
	if err := installPrivateAccessIndex(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// The page and its progress commit together. Fetch at most one bounded page
// even when it contains no historical inputs.
func (w *Workspace) MaintainPrivateAccessProvenanceBatch(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	var phase int
	if err := w.db.QueryRowContext(ctx, `SELECT phase FROM ra_private_migration`).Scan(&phase); err != nil || phase == len(privateAccessProvenancePages) {
		return err == nil, err
	}
	limit := privateAccessChunk
	if phase == 0 {
		limit = privateAccessProvenanceEdgeChunk
	}
	return w.privateAccessHistoryBatch.runFor(ctx, limit, privateAccessWorkBudget, w.maintainPrivateAccessProvenance)
}

func (w *Workspace) maintainPrivateAccessProvenance(ctx context.Context, limit int) (bool, error) {
	tx, cleanup, err := w.beginPrivateAccessBatch(ctx)
	if err != nil {
		return false, err
	}
	defer cleanup()
	done, err := privateAccessProvenanceBatch(ctx, tx, limit, &w.privateAccessHistoryKeys)
	if err != nil {
		return false, err
	}
	return done, tx.Commit()
}

type privateProvenancePage struct {
	table, key, insert string
}

var privateAccessProvenancePages = [resourceaccess.PrivateAccessProvenanceComplete]privateProvenancePage{
	resourceaccess.PrivateAccessProvenanceAtoms: {"resource_access_edges", "rowid", ""},
	// Seek the integer primary key to bound the filtered copy per page.
	resourceaccess.PrivateAccessProvenanceWakeups: {"resource_access_admission_keys", "key_id", `INSERT INTO ra_private_provenance_wakeups
SELECT id,ref,navigation,atom FROM resource_access_admission_keys NOT INDEXED
WHERE origin='historical_wakeup' AND key_id BETWEEN ? AND ? ON CONFLICT DO NOTHING`},
	resourceaccess.PrivateAccessProvenanceTombstones: {"resource_access_tombstones", "rowid", `INSERT INTO ra_private_provenance_tombstones
SELECT kind,id,ref,owner FROM resource_access_tombstones WHERE rowid BETWEEN ? AND ? ON CONFLICT DO NOTHING`},
}

func privateAccessProvenanceBatch(ctx context.Context, tx *sql.Tx, limit int, cache *privateAccessProvenanceCache) (bool, error) {
	var phase int
	var cursor sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT phase,cursor FROM ra_private_migration`).Scan(&phase, &cursor); err != nil {
		return false, err
	}
	if phase == len(privateAccessProvenancePages) {
		return true, nil
	}
	if phase < 0 || phase > len(privateAccessProvenancePages) {
		return false, fmt.Errorf("invalid private access provenance phase %d", phase)
	}
	page := privateAccessProvenancePages[phase]
	q := `SELECT min(k),max(k) FROM (SELECT ` + page.key + ` k FROM ` + page.table
	var args []any
	if cursor.Valid {
		q += ` WHERE ` + page.key + `>?`
		args = append(args, cursor.Int64)
	}
	var first, last sql.NullInt64
	if err := tx.QueryRowContext(ctx, q+` ORDER BY `+page.key+` LIMIT ?)`, append(args, limit)...).Scan(&first, &last); err != nil {
		return false, err
	}
	if !last.Valid {
		if phase == 0 {
			cache.clear()
		}
		_, err := tx.ExecContext(ctx, `UPDATE ra_private_migration SET phase=phase+1,cursor=NULL`)
		return phase+1 == len(privateAccessProvenancePages), err
	}
	if phase == 0 {
		hasPM, err := sqliteTableExists(ctx, tx, "pm_records")
		if err != nil {
			return false, err
		}
		if err := copyPrivateAccessProvenanceAtoms(ctx, tx, first.Int64, last.Int64, hasPM, cache); err != nil {
			return false, err
		}
	} else if _, err := tx.ExecContext(ctx, page.insert, first.Int64, last.Int64); err != nil {
		return false, err
	}
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_migration SET cursor=?`, last.Int64)
	return false, err
}
