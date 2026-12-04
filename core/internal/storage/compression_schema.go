package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// Leave 166 and 167 free for the Release A journal and the stacked alias work.
const compressionVersion = 168

var storageCompressionMigration = migration{Version: compressionVersion, AfterApply: installStorageCompression, Verify: verifyStorageCompression}

var (
	manifestChangedSQL = resourceaccess.ManifestSQL("OLD.content_refs_json") + " IS NOT " + resourceaccess.ManifestSQL("NEW.content_refs_json")
	// A no-op UPDATE of refs_json can intentionally rebuild ownership (e.g.
	// detaching a document revision). Bypass only an actual encoding change.
	artifactManifestEncodingOnly = `NEW.id IS OLD.id AND NEW.refs_json IS OLD.refs_json AND NEW.metadata_json IS OLD.metadata_json
	 AND NEW.trash_reason IS OLD.trash_reason AND NEW.content_hash IS OLD.content_hash
	 AND NEW.content_refs_json IS NOT OLD.content_refs_json AND NOT (` + manifestChangedSQL + `)
	 AND NEW.content_refs_json IS NOT NULL AND OLD.content_refs_json IS NOT NULL`
)

const compressionStateDDL = `CREATE TABLE IF NOT EXISTS storage_compression_state(
	class TEXT PRIMARY KEY, cursor BLOB, ceiling BLOB, initialized INTEGER NOT NULL DEFAULT 0,
	done INTEGER NOT NULL DEFAULT 0, visited INTEGER NOT NULL DEFAULT 0, rewritten INTEGER NOT NULL DEFAULT 0,
	bytes_before INTEGER NOT NULL DEFAULT 0, bytes_after INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID`

func installStorageCompression(ctx context.Context, tx *sql.Tx) error {
	// Schema-only migration. Keep each table's trigger creation order because
	// multiple projection triggers can fire for the same statement.
	rows, err := tx.QueryContext(ctx, `SELECT type,name,tbl_name,sql FROM sqlite_schema
		WHERE sql IS NOT NULL AND (type='trigger' OR type='view') ORDER BY rowid`)
	if err != nil {
		return err
	}
	type definition struct{ kind, name, table, original, replacement string }
	var definitions []definition
	changedTables := map[string]bool{}
	// Release A introduced these programs after Phase 2 originally branched.
	// Regenerate them with manifest decoding before verifying the schema.
	historyPrograms := map[string]string{}
	for _, program := range privateAccessHistoryTriggers() {
		historyPrograms[strings.Fields(program)[2]] = program
	}
	for rows.Next() {
		var d definition
		if err := rows.Scan(&d.kind, &d.name, &d.table, &d.original); err != nil {
			rows.Close()
			return err
		}
		if program, ok := historyPrograms[d.name]; ok && d.kind == "trigger" {
			d.replacement = program
		} else {
			d.replacement, err = compressionSchemaSQL(d.name, d.original)
		}
		if err != nil {
			rows.Close()
			return err
		}
		if d.kind == "trigger" && d.replacement != d.original {
			changedTables[d.table] = true
		}
		definitions = append(definitions, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, d := range definitions {
		if d.replacement == d.original && !(d.kind == "trigger" && changedTables[d.table]) {
			continue
		}
		if _, err := tx.ExecContext(ctx, "DROP "+d.kind+` "`+strings.ReplaceAll(d.name, `"`, `""`)+`"`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, d.replacement); err != nil {
			return fmt.Errorf("install storage decoder in %s: %w", d.name, err)
		}
	}
	_, err = tx.ExecContext(ctx, compressionStateDDL)
	return err
}

// Build fresh schema with the reader helpers, and adapt already-materialized
// trigger programs on upgrade. Rewrites here match the old expression
// fragments, including the NUL-preserving casts installed by migration 60.
func compressionSchemaSQL(name, program string) (string, error) {
	if strings.Contains(program, "resource_access_atom_bodies") {
		atomBody := resourceaccess.AtomBodySQL("body", "atom_key")
		const atom = "CAST(NEW.target_ref AS BLOB)"
		const key = "unhex(anx_resource_atom_key(" + atom + "))"
		// Repeated long atoms are common. Seek the intern table before
		// evaluating zstd; SQLite evaluates VALUES before ON CONFLICT.
		insert := "SELECT " + key + ",anx_storage_pack_atom(" + atom + ") WHERE NOT EXISTS(SELECT 1 FROM resource_access_atom_bodies WHERE atom_key=" + key + ")"
		program = strings.NewReplacer(
			"SELECT body FROM resource_access_atom_bodies", "SELECT "+atomBody+" FROM resource_access_atom_bodies",
			"anx_resource_atom_key(body)", "anx_resource_atom_key("+atomBody+")",
			"anx_resource_atom_key(b.body)", "anx_resource_atom_key("+resourceaccess.AtomBodySQL("b.body", "b.atom_key")+")",
			"VALUES("+key+", "+atom+")", insert,
			"VALUES("+key+", anx_storage_pack_atom("+atom+"))", insert,
		).Replace(program)
	}
	if !strings.Contains(program, "content_refs_json") {
		return program, nil
	}
	old := resourceaccess.ManifestSQL("OLD.content_refs_json")
	newValue := resourceaccess.ManifestSQL("NEW.content_refs_json")
	program = strings.NewReplacer(
		"NEW.content_refs_json = anx_resource_without_prose(CAST(OLD.content_refs_json AS BLOB))",
		newValue+" = anx_resource_without_prose(CAST("+old+" AS BLOB))",
		"OLD.content_refs_json IS NOT NEW.content_refs_json", manifestChangedSQL,
		"anx_resource_json_refs(CAST(NEW.content_refs_json AS BLOB))", "anx_resource_json_refs(CAST("+newValue+" AS BLOB))",
		"anx_resource_json_refs(CAST(OLD.content_refs_json AS BLOB))", "anx_resource_json_refs(CAST("+old+" AS BLOB))",
	).Replace(program)
	if name == "access_artifacts_update" && !strings.Contains(program, "WHEN NOT ("+artifactManifestEncodingOnly+")") {
		head, body, ok := strings.Cut(program, " BEGIN ")
		if !ok {
			return "", fmt.Errorf("cannot locate artifact access update trigger body")
		}
		declaration, condition, hasWhen := strings.Cut(head, " WHEN ")
		program = declaration + " WHEN NOT (" + artifactManifestEncodingOnly + ")"
		if hasWhen {
			program += " AND (" + condition + ")"
		}
		program += " BEGIN " + body
	}
	return program, nil
}
