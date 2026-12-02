package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/sqliteutil"
)

// Keep this additive migration outside the authority ledger. The previous
// fenced loader rejects unknown versions even when their DDL is additive.
// Keep the preview version readable after assigning the final Release A
// version at merge.
const privateAccessPreviewVersion = 167
const privateAccessReleaseAVersion = privateAccessPreviewVersion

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
		if version != privateAccessPreviewVersion && version != releaseVersion {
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
	tx, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, w.db)
	if err != nil {
		return false, err
	}
	defer cleanup()
	done, err := privateAccessProvenanceBatch(ctx, tx, limit)
	if err != nil {
		return false, err
	}
	return done, tx.Commit()
}

type privateProvenancePage struct {
	table, key, insert string
}

var privateAccessProvenancePages = []privateProvenancePage{
	{"resource_access_edges", "rowid", ""},
	{"resource_access_admission_keys", "key_id", `INSERT INTO ra_private_provenance_wakeups
SELECT id,ref,navigation,atom FROM resource_access_admission_keys
WHERE origin='historical_wakeup' AND key_id BETWEEN ? AND ? ON CONFLICT DO NOTHING`},
	{"resource_access_tombstones", "rowid", `INSERT INTO ra_private_provenance_tombstones
SELECT kind,id,ref,owner FROM resource_access_tombstones WHERE rowid BETWEEN ? AND ? ON CONFLICT DO NOTHING`},
}

func privateAccessProvenanceBatch(ctx context.Context, tx *sql.Tx, limit int) (bool, error) {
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
	if phase == 0 {
		limit = min(limit, privateAccessProvenanceEdgeChunk)
	}
	var first, last sql.NullInt64
	if err := tx.QueryRowContext(ctx, q+` ORDER BY `+page.key+` LIMIT ?)`, append(args, limit)...).Scan(&first, &last); err != nil {
		return false, err
	}
	if !last.Valid {
		_, err := tx.ExecContext(ctx, `UPDATE ra_private_migration SET phase=phase+1,cursor=NULL`)
		return phase+1 == len(privateAccessProvenancePages), err
	}
	insert := page.insert
	if phase == 0 {
		hasPM, err := sqliteTableExists(ctx, tx, "pm_records")
		if err != nil {
			return false, err
		}
		predicate := privateAccessUnrebuildable(hasPM)
		body := resourceaccess.StoredAtomBodySQL("e.target_ref", "e.ref_external", true)
		insert = `INSERT INTO ra_private_provenance_atoms
SELECT e.source_kind,e.source_id,e.target_ref,` + body + `
FROM resource_access_edges e WHERE e.rowid BETWEEN ? AND ? AND (` + predicate + `)
ON CONFLICT DO NOTHING`
	}
	if _, err := tx.ExecContext(ctx, insert, first.Int64, last.Int64); err != nil {
		return false, err
	}
	_, err := tx.ExecContext(ctx, `UPDATE ra_private_migration SET cursor=?`, last.Int64)
	return false, err
}

func privateAccessUnrebuildable(hasPM bool) string {
	// Compare against the same atoms that the canonical writers extract.
	// CAST keeps legacy BLOB/NUL bytes intact through the driver's SQL functions.
	body := resourceaccess.StoredAtomBodySQL("e.target_ref", "e.ref_external", true)
	match := func(from, condition, value string, structured bool) string {
		// A missed canonical match retains the existing edge atom. The oracle
		// deduplicates it if a canonical contributor supplies it too.
		return `EXISTS(SELECT 1 FROM (SELECT ` + value + ` input FROM ` + from + ` WHERE ` + condition + ` LIMIT 8) s
CROSS JOIN json_each(` + resourceaccess.ReferenceSQLAtoms("s.input", structured) + `) j
WHERE anx_resource_atom_key(CAST(j.value AS BLOB))=anx_resource_atom_key(` + body + `))`
	}
	var series []string
	for _, table := range []string{"series_points", "series_daily", "series_live_daily"} {
		state := "last_state"
		if table == "series_points" {
			state = "state"
		}
		series = append(series, match(table+" s",
			`s.series=json_extract(e.source_id,'$[0]') AND s.labels=json_extract(e.source_id,'$[1]')`,
			`json_array(json(s.labels),s.`+state+`)`, true))
	}
	var cases []string
	cases = append(cases, `WHEN 'series' THEN NOT (`+strings.Join(series, " OR ")+`)`)
	sources := append(append([]resourceaccess.OwnershipSource{}, resourceaccess.OwnershipSources...), resourceaccess.FilterOwnershipSources()...)
	var history []string
	for _, source := range sources {
		condition := `s.` + source.ID + `=e.source_id`
		switch source.Kind {
		case "artifact", "document_revision":
			from, where := source.Table+" s", `s.document_id=e.source_id`
			if source.Kind == "artifact" {
				from = `document_revisions r CROSS JOIN artifacts s ON s.id=r.artifact_id`
				where = `r.document_id=e.source_id`
			}
			for _, column := range source.Columns {
				value := resourceaccess.ManifestColumnSQL("s.", column)
				if source.Kind == "artifact" {
					value = `CASE WHEN NOT EXISTS(SELECT 1 FROM document_revisions other WHERE other.artifact_id=s.id AND other.document_id<>r.document_id)
AND NOT EXISTS(SELECT 1 FROM card_revisions cr WHERE cr.artifact_id=s.id) THEN ` + value + ` END`
				}
				history = append(history, match(from, where, value, strings.HasSuffix(column, "_json")))
			}
			if source.Kind == "artifact" {
				var live []string
				for _, column := range source.Columns {
					live = append(live, match(source.Table+" s", condition, resourceaccess.ManifestColumnSQL("s.", column), strings.HasSuffix(column, "_json")))
				}
				cases = append(cases, `WHEN 'artifact' THEN NOT (`+strings.Join(live, " OR ")+`)`)
				continue
			}
		case "brief_progress":
			cases = append(cases, `WHEN 'brief_progress' THEN NOT `+
				match(source.Table+" s", condition, "s.plan_provenance_json", true))
			continue
		}
		cases = append(cases, `WHEN '`+source.Kind+`' THEN NOT EXISTS(SELECT 1 FROM `+source.Table+` s WHERE `+condition+`)`)
	}
	cases = append(cases, `WHEN 'document_history' THEN NOT (`+strings.Join(history, " OR ")+`)`)
	cases = append(cases, `WHEN 'brief_loop' THEN NOT EXISTS(SELECT 1 FROM events s JOIN cards c ON c.id=substr(json_extract(s.payload_json,'$.subject_ref'),6)
WHERE s.id=substr(CAST(`+body+` AS TEXT),7) AND s.type='run_recorded' AND json_extract(s.payload_json,'$.subject_ref')='card:'||c.id AND 'loop-facts/'||c.id=e.source_id)`)
	if hasPM {
		cases = append(cases, `WHEN 'pm' THEN NOT EXISTS(SELECT 1 FROM pm_records WHERE id=e.source_id)`)
	}
	return `CASE e.source_kind ` + strings.Join(cases, " ") + ` ELSE 1 END`
}
