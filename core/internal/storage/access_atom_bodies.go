package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storagecodec"
)

// Migration 156 stores each distinct long authorization atom once. The edge
// row and its unique index keep a fixed-size sentinel, so a message repeated
// across hundreds of events no longer copies its prose into every b-tree.
// Exact-key lookups use the digest embedded in the sentinel, which is the
// digest of the original atom. Prose matching reads the shared body. A missing
// body fails closed. Short atoms, including a legacy ID that only looks like a
// sentinel, stay inline.

const longAtomBatch = 64

func externalizeLongAccessAtomsChunk(ctx context.Context, tx *sql.Tx) (bool, error) {
	ready, err := atomExternalizeReady(ctx, tx)
	if err != nil {
		return false, err
	}
	if !ready {
		if err := installLongAtomStorage(ctx, tx); err != nil {
			return false, err
		}
	}
	n, err := externalizeLongAtomBatch(ctx, tx, longAtomBatch)
	if err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	if err := deleteUnreferencedAtomBodies(ctx, tx); err != nil {
		return false, err
	}
	return true, nil
}

type mentionEdgeProgram struct{ buckets, resolve, compact string }

func mentionEdgeProgramFor(atom, key, match string) mentionEdgeProgram {
	return mentionEdgeProgram{
		buckets: `INSERT INTO resource_access_mention_buckets SELECT NEW.rowid,j.value FROM json_each(anx_resource_mention_buckets(CAST(` + atom + ` AS BLOB))) j WHERE true ON CONFLICT DO NOTHING;`,
		resolve: `INSERT INTO resource_access_mentions SELECT NEW.rowid,i.identity_id,NEW.source_kind,NEW.source_id FROM resource_access_mention_buckets b JOIN resource_access_identities i ON i.bucket=b.bucket WHERE b.edge_id=NEW.rowid AND ` + match + ` ON CONFLICT DO NOTHING;`,
		compact: `INSERT INTO resource_access_compact_edges VALUES(NEW.rowid,unhex(` + key + `)) ON CONFLICT DO NOTHING;`,
	}
}

func (p mentionEdgeProgram) body() string { return p.buckets + p.compact + p.resolve }

func mentionEdgeTrigger(name, op, when, body string) string {
	return `CREATE TRIGGER ` + name + ` AFTER ` + op + ` ON resource_access_edges` + when + ` BEGIN ` + body + ` END`
}

func atomExternalizeReady(ctx context.Context, tx *sql.Tx) (bool, error) {
	var ready bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='access_atom_externalize_insert')`).Scan(&ready)
	return ready, err
}

func installLongAtomStorage(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS resource_access_atom_bodies(atom_key BLOB PRIMARY KEY, body BLOB NOT NULL) WITHOUT ROWID`); err != nil {
		return fmt.Errorf("create access atom bodies: %w", err)
	}
	hasColumn, err := sqliteTableHasColumn(ctx, tx, "resource_access_edges", "ref_external")
	if err != nil {
		return err
	}
	if !hasColumn {
		// Constant default: SQLite adds the column without rewriting existing rows.
		if _, err := tx.ExecContext(ctx, `ALTER TABLE resource_access_edges ADD COLUMN ref_external INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add access atom flag: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_access_edges_external_ref ON resource_access_edges(target_ref) WHERE ref_external=1`); err != nil {
		return fmt.Errorf("index external access atoms: %w", err)
	}
	// Writers must understand sentinels before any long row is rewritten.
	if err := reinstallMentionEdgeWriters(ctx, tx); err != nil {
		return err
	}
	if err := reinstallIdentityAtomTrigger(ctx, tx); err != nil {
		return err
	}
	if err := reinstallReceiptAccessTriggers(ctx, tx); err != nil {
		return err
	}
	if err := reinstallSeriesAtomTriggers(ctx, tx); err != nil {
		return err
	}

	return installExternalAtomTriggers(ctx, tx)
}

func installExternalAtomTriggers(ctx context.Context, tx *sql.Tx) error {
	hasManifest, err := sqliteTableExists(ctx, tx, resourceaccess.CardUpdateManifestSource.Table)
	if err != nil {
		return err
	}
	for _, q := range externalAtomTriggerStatements(hasManifest) {
		if storagecodec.StorageCompressionPhase2 && hasManifest {
			q, err = compressionSchemaSQL("access_atom", q)
			if err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("install access atom triggers: %w", err)
		}
	}
	return nil
}

func reinstallIdentityAtomTrigger(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "resource_access_identities")
	if err != nil || !exists {
		return err
	}
	match := resourceaccess.ProvedTextReferenceMatchSQL("e.target_ref", "(NEW.kind||':'||NEW.ref)", storagecodec.StorageCompressionPhase2)
	for _, q := range []string{
		`DROP TRIGGER IF EXISTS access_identity_insert`,
		`CREATE TRIGGER access_identity_insert AFTER INSERT ON resource_access_identities BEGIN
		 INSERT INTO resource_access_mentions SELECT b.edge_id,NEW.identity_id,e.source_kind,e.source_id FROM resource_access_mention_buckets b JOIN resource_access_edges e ON e.rowid=b.edge_id
		 WHERE b.bucket=NEW.bucket AND ` + match + ` ON CONFLICT DO NOTHING; END`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("reinstall identity atom trigger: %w", err)
		}
	}
	return nil
}

func reinstallSeriesAtomTriggers(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "resource_access_series_refs")
	if err != nil || !exists {
		return err
	}
	for _, q := range seriesRefEdgeStatements(true, false) {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("reinstall series atom triggers: %w", err)
		}
	}
	return nil
}

func seriesRefEdgeStatements(external, backfill bool) []string {
	insert := func(prefix, from string) string {
		return `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) SELECT 'series',json_array(` + prefix + `series,` + prefix + `labels),` + prefix + `target_ref FROM ` + from + `(SELECT 1) WHERE true ON CONFLICT DO NOTHING;`
	}
	match := "target_ref=OLD.target_ref"
	if external {
		match = resourceaccess.EdgeMatchesOriginalAtomSQL("target_ref", "ref_external", "OLD.target_ref")
	}
	del := `DELETE FROM resource_access_edges WHERE source_kind='series' AND source_id=json_array(OLD.series,OLD.labels) AND ` + match + `;`
	var out []string
	if backfill {
		out = append(out, insert("r.", "resource_access_series_refs r, "))
	}
	return append(out,
		`DROP TRIGGER IF EXISTS mention_series_refs_insert`,
		`DROP TRIGGER IF EXISTS mention_series_refs_delete`,
		`DROP TRIGGER IF EXISTS mention_series_refs_update`,
		`CREATE TRIGGER mention_series_refs_insert AFTER INSERT ON resource_access_series_refs BEGIN `+insert("NEW.", "")+` END`,
		`CREATE TRIGGER mention_series_refs_delete AFTER DELETE ON resource_access_series_refs BEGIN `+del+` END`,
		`CREATE TRIGGER mention_series_refs_update AFTER UPDATE ON resource_access_series_refs BEGIN `+del+insert("NEW.", "")+` END`,
	)
}

func externalAtomTriggerStatements(hasManifest bool) []string {
	sentinel := resourceaccess.LongAtomSentinelSQL("NEW.target_ref")
	long := resourceaccess.LongInlineAtomSQL("NEW.target_ref", "NEW.ref_external")
	body := `INSERT INTO resource_access_atom_bodies(atom_key, body) VALUES(unhex(anx_resource_atom_key(CAST(NEW.target_ref AS BLOB))), CAST(NEW.target_ref AS BLOB)) ON CONFLICT(atom_key) DO NOTHING;`
	// Omit the primary key. A replayed pre-stable edges table has only rowid,
	// and an omitted INTEGER PRIMARY KEY is visible to BEFORE INSERT as -1.
	insert := `INSERT INTO resource_access_edges(source_kind, source_id, target_ref, ref_external) VALUES(NEW.source_kind, NEW.source_id, ` + sentinel + `, 1) ON CONFLICT(source_kind, source_id, target_ref) DO NOTHING;`
	collide := `SELECT CASE WHEN changes()=0 AND EXISTS(SELECT 1 FROM resource_access_edges WHERE source_kind=NEW.source_kind AND source_id=NEW.source_id AND target_ref=` + sentinel + ` AND ref_external=0) THEN RAISE(ABORT, 'access atom sentinel collided') END;`
	limit := strconv.Itoa(resourceaccess.LongAtomBytes)
	shape := "length(OLD.target_ref)=" + strconv.Itoa(resourceaccess.AtomBodyRefLen()) + " AND substr(OLD.target_ref,1," + strconv.Itoa(len(resourceaccess.AtomBodyPrefix)) + ")='" + resourceaccess.AtomBodyPrefix + "'"
	gc := `DELETE FROM resource_access_atom_bodies WHERE atom_key=unhex(substr(OLD.target_ref,` + strconv.Itoa(len(resourceaccess.AtomBodyPrefix)+1) + `)) AND NOT EXISTS(SELECT 1 FROM resource_access_edges WHERE ref_external=1 AND target_ref=OLD.target_ref)`
	if hasManifest {
		gc += cardUpdateManifestAtomGCGuard
	}
	gc += ";"
	// Fire only for sentinel-shaped text. The body proof stays in the body so
	// ordinary edge inserts do not query resource_access_atom_bodies.
	promoteWhen := `length(NEW.target_ref)=` + strconv.Itoa(resourceaccess.AtomBodyRefLen()) + ` AND substr(NEW.target_ref,1,` + strconv.Itoa(len(resourceaccess.AtomBodyPrefix)) + `)='` + resourceaccess.AtomBodyPrefix + `' AND NEW.ref_external=0`
	proofBody := "body"
	if storagecodec.StorageCompressionPhase2 {
		proofBody = resourceaccess.AtomBodySQL("body", "atom_key")
	}
	promote := `INSERT INTO resource_access_edges(source_kind, source_id, target_ref, ref_external) SELECT NEW.source_kind, NEW.source_id, NEW.target_ref, 1 WHERE EXISTS(SELECT 1 FROM resource_access_atom_bodies WHERE atom_key=unhex(substr(NEW.target_ref,` + strconv.Itoa(len(resourceaccess.AtomBodyPrefix)+1) + `)) AND anx_resource_atom_key(` + proofBody + `)=lower(substr(NEW.target_ref,` + strconv.Itoa(len(resourceaccess.AtomBodyPrefix)+1) + `))) ON CONFLICT(source_kind, source_id, target_ref) DO NOTHING;`
	return []string{
		`DROP TRIGGER IF EXISTS access_atom_externalize_insert`,
		`DROP TRIGGER IF EXISTS access_atom_promote_sentinel`,
		`DROP TRIGGER IF EXISTS access_atom_externalize_update`,
		`DROP TRIGGER IF EXISTS access_atom_body_gc_delete`,
		`DROP TRIGGER IF EXISTS access_atom_body_gc_update`,
		`CREATE TRIGGER access_atom_promote_sentinel BEFORE INSERT ON resource_access_edges WHEN ` + promoteWhen + ` BEGIN ` + promote + ` SELECT CASE WHEN changes()>0 THEN RAISE(IGNORE) END; END`,
		`CREATE TRIGGER access_atom_externalize_insert BEFORE INSERT ON resource_access_edges WHEN ` + long + ` BEGIN ` + body + insert + collide + ` SELECT RAISE(IGNORE); END`,
		`CREATE TRIGGER access_atom_externalize_update AFTER UPDATE OF target_ref ON resource_access_edges WHEN ` + long + ` BEGIN ` + body +
			`UPDATE resource_access_edges SET target_ref=` + sentinel + `, ref_external=1 WHERE rowid=NEW.rowid AND NOT EXISTS(SELECT 1 FROM resource_access_edges e WHERE e.rowid<>NEW.rowid AND e.source_kind=NEW.source_kind AND e.source_id=NEW.source_id AND e.target_ref=` + sentinel + `);` +
			`SELECT CASE WHEN EXISTS(SELECT 1 FROM resource_access_edges WHERE rowid=NEW.rowid AND ref_external=0 AND length(CAST(target_ref AS BLOB))>` + limit + `) THEN RAISE(ABORT, 'access atom sentinel collided') END; END`,
		`CREATE TRIGGER access_atom_body_gc_delete AFTER DELETE ON resource_access_edges WHEN OLD.ref_external=1 AND ` + shape + ` BEGIN ` + gc + ` END`,
		`CREATE TRIGGER access_atom_body_gc_update AFTER UPDATE OF target_ref, ref_external ON resource_access_edges WHEN OLD.ref_external=1 AND ` + shape + ` AND (OLD.target_ref IS NOT NEW.target_ref OR OLD.ref_external IS NOT NEW.ref_external) BEGIN ` + gc + ` END`,
	}
}

func externalizeLongAtomBatch(ctx context.Context, tx *sql.Tx, limit int) (int, error) {
	page := `SELECT rowid FROM resource_access_edges WHERE ` + resourceaccess.LongInlineAtomSQL("target_ref", "ref_external") + ` ORDER BY rowid LIMIT ?`
	if _, err := tx.ExecContext(ctx, `INSERT INTO resource_access_atom_bodies(atom_key, body)
		SELECT unhex(anx_resource_atom_key(CAST(target_ref AS BLOB))), CAST(target_ref AS BLOB)
		FROM resource_access_edges WHERE rowid IN (`+page+`) ON CONFLICT(atom_key) DO NOTHING`, limit); err != nil {
		return 0, fmt.Errorf("store long access atoms: %w", err)
	}
	result, err := tx.ExecContext(ctx, `UPDATE resource_access_edges
		SET target_ref=`+resourceaccess.LongAtomSentinelSQL("target_ref")+`, ref_external=1
		WHERE rowid IN (`+page+`)`, limit)
	if err != nil {
		return 0, fmt.Errorf("externalize long access atoms: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

const cardUpdateManifestAtomGCGuard = ` AND NOT EXISTS(SELECT 1 FROM card_update_manifest_nodes
	WHERE id='` + resourceaccess.CardUpdateManifestAtomPrefix + `'||lower(hex(resource_access_atom_bodies.atom_key)))`

func deleteUnreferencedAtomBodies(ctx context.Context, tx *sql.Tx) error {
	hasManifest, err := sqliteTableExists(ctx, tx, resourceaccess.CardUpdateManifestSource.Table)
	if err != nil {
		return err
	}
	query := `DELETE FROM resource_access_atom_bodies WHERE NOT EXISTS(
		SELECT 1 FROM resource_access_edges
		WHERE ref_external=1 AND target_ref=?||lower(hex(resource_access_atom_bodies.atom_key))
	)`
	if hasManifest {
		query += cardUpdateManifestAtomGCGuard
	}
	if _, err := tx.ExecContext(ctx, query, resourceaccess.AtomBodyPrefix); err != nil {
		return fmt.Errorf("reclaim unreferenced access atoms: %w", err)
	}
	return nil
}

// verifyExternalizedAccessAtomSchema is the boot check for a recorded 156. It
// reads only sqlite_schema: the externalize/promote/GC triggers, the body
// table, the flag column and its partial index. Those triggers keep every new
// or rewritten edge externalized, so rescanning edges on each boot (tens of
// seconds on large workspaces) proves nothing new. Row-level checks live in
// auditExternalizedAccessAtoms.
func verifyExternalizedAccessAtomSchema(ctx context.Context, tx *sql.Tx) error {
	var triggers int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_schema WHERE type='trigger' AND tbl_name='resource_access_edges' AND name IN
		('access_atom_externalize_insert','access_atom_promote_sentinel','access_atom_externalize_update','access_atom_body_gc_delete','access_atom_body_gc_update')`).Scan(&triggers); err != nil {
		return err
	}
	if triggers != 5 {
		return errors.New("access atom externalize trigger missing")
	}
	for _, check := range []struct{ name, query string }{
		{"body table", `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='resource_access_atom_bodies')`},
		{"external flag", `SELECT EXISTS(SELECT 1 FROM pragma_table_info('resource_access_edges') WHERE name='ref_external')`},
		{"external index", `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='index' AND name='idx_access_edges_external_ref' AND tbl_name='resource_access_edges')`},
	} {
		var ok bool
		if err := tx.QueryRowContext(ctx, check.query).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("access atom externalization schema missing: %s", check.name)
		}
	}
	return nil
}

// auditExternalizedAccessAtoms proves the row-level result: no long atom left
// inline and every sentinel backed by its body and compact key. It runs when
// 156 completes and on explicit audit, not at boot.
func auditExternalizedAccessAtoms(ctx context.Context, tx *sql.Tx) error {
	if err := verifyExternalizedAccessAtomSchema(ctx, tx); err != nil {
		return err
	}
	// External rows are the only ones this migration rewrites. The partial index
	// makes the check independent of how many short edges the workspace has.
	start := strconv.Itoa(len(resourceaccess.AtomBodyPrefix) + 1)
	checks := []struct{ name, query string }{
		{"long inline atom", `SELECT EXISTS(SELECT 1 FROM resource_access_edges WHERE ` + resourceaccess.LongInlineAtomSQL("target_ref", "ref_external") + `)`},
		{"external body", `SELECT EXISTS(SELECT 1 FROM resource_access_edges e INDEXED BY idx_access_edges_external_ref WHERE e.ref_external=1 AND NOT EXISTS(
			SELECT 1 FROM resource_access_atom_bodies b WHERE b.atom_key=unhex(substr(e.target_ref,` + start + `))
			AND anx_resource_atom_key(` + resourceaccess.AtomBodySQL("b.body", "b.atom_key") + `)=lower(substr(e.target_ref,` + start + `))))`},
		{"compact key", `SELECT EXISTS(SELECT 1 FROM resource_access_edges e INDEXED BY idx_access_edges_external_ref
			JOIN resource_access_compact_edges c ON c.edge_id=e.rowid
			WHERE e.ref_external=1 AND c.target_key!=unhex(substr(e.target_ref,` + start + `)))`},
	}
	for _, check := range checks {
		var failed bool
		if err := tx.QueryRowContext(ctx, check.query).Scan(&failed); err != nil {
			return err
		}
		if failed {
			return fmt.Errorf("access atom externalization failed: %s", check.name)
		}
	}
	return nil
}
