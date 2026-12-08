package storage

import (
	"agent-nexus-core/internal/resourceaccess"
	"context"
	"database/sql"
	"strings"
)

// The root is an ordinary exact atom, so both the legacy and private index
// readers follow it with their existing ownership graph. The previous writer
// leaves the column NULL and uses the original authorization scan.
var cardUpdateManifestMigration = migration{
	Version: 170,
	Statements: []string{
		`CREATE TABLE IF NOT EXISTS card_update_manifest_nodes (
			id TEXT PRIMARY KEY,
			atoms_json TEXT NOT NULL,
			extension_depth INTEGER NOT NULL DEFAULT 0
		) WITHOUT ROWID`,
	},
	AfterApply: installCardUpdateManifest,
}

func installCardUpdateManifest(ctx context.Context, tx *sql.Tx) error {
	hasColumn, err := sqliteTableHasColumn(ctx, tx, "events", "card_update_manifest")
	if err != nil {
		return err
	}
	if !hasColumn {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE events ADD COLUMN card_update_manifest TEXT REFERENCES card_update_manifest_nodes(id)`); err != nil {
			return err
		}
	}
	hasDepth, err := sqliteTableHasColumn(ctx, tx, resourceaccess.CardUpdateManifestSource.Table, "extension_depth")
	if err != nil {
		return err
	}
	if !hasDepth {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE card_update_manifest_nodes ADD COLUMN extension_depth INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	// A no-op update is a supported way to rebuild derived edges. Changing
	// a node in place would change the historical authority of every parent.
	for _, q := range []string{
		`CREATE TRIGGER IF NOT EXISTS card_update_manifest_immutable BEFORE UPDATE ON card_update_manifest_nodes
 WHEN NEW.id IS NOT OLD.id OR NEW.atoms_json IS NOT OLD.atoms_json OR NEW.extension_depth IS NOT OLD.extension_depth
 BEGIN SELECT RAISE(ABORT,'immutable card update manifest'); END`,
		`CREATE TRIGGER IF NOT EXISTS card_update_manifest_retain BEFORE DELETE ON card_update_manifest_nodes
 BEGIN SELECT RAISE(ABORT,'immutable card update manifest'); END`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	if err := installExternalAtomTriggers(ctx, tx); err != nil {
		return err
	}
	if err := installResourceAccessSourceEdges(ctx, tx, []resourceaccess.OwnershipSource{resourceaccess.CardUpdateManifestSource}); err != nil {
		return err
	}
	if err := installCardUpdateEventAccess(ctx, tx); err != nil {
		return err
	}
	if err := installEvidenceKeyDeltas(ctx, tx); err != nil {
		return err
	}
	return installMetadataEdgeDelta(ctx, tx)
}

func installCardUpdateEventAccess(ctx context.Context, tx *sql.Tx) error {
	source := resourceaccess.EventOwnershipSource
	columns := source.Columns
	insert := accessSourceInsertWithColumn(source, columns, cardUpdateAccessColumnSQL)
	const clear = "DELETE FROM resource_access_edges WHERE source_kind='event' AND source_id=OLD.id;"
	for _, statement := range []string{
		`DROP TRIGGER IF EXISTS access_events_insert`,
		`DROP TRIGGER IF EXISTS access_events_update`,
		`CREATE TRIGGER access_events_insert AFTER INSERT ON events BEGIN ` + insert("NEW.", "") + ` END`,
		`CREATE TRIGGER access_events_update AFTER UPDATE OF id,card_update_manifest,` + strings.Join(columns, ",") +
			` ON events BEGIN ` + clear + insert("NEW.", "") + ` END`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// The manifest fits the exact atom graph even when the event is a legacy row
// without a root. Repeat the selection when the triggers are rebuilt.
func cardUpdateAccessColumnSQL(prefix, column string) string {
	switch column {
	case "refs_json":
		return resourceaccess.CardUpdateManifestRefsSQL(prefix)
	case "payload_json":
		return "CASE WHEN " + prefix + "card_update_manifest IS NOT NULL THEN json_array(" + prefix +
			"card_update_manifest) ELSE " + resourceaccess.ManifestColumnSQL(prefix, column) + " END"
	}
	return resourceaccess.ManifestColumnSQL(prefix, column)
}
