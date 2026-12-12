package storage

import (
	"context"
	"database/sql"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// The independent writer keeps its own navigable identity index. It has the
// columns readers use from the legacy identity table, so a settled reader can
// route by the same atom key, and it outlives the legacy ledger. Tombstone
// identities come from the private provenance copy.
const privateAccessIdentitySchema = `
CREATE TABLE IF NOT EXISTS ra_private_identities(
	origin TEXT NOT NULL,origin_id TEXT NOT NULL,kind TEXT NOT NULL,resource_id TEXT NOT NULL,ref TEXT NOT NULL,
	PRIMARY KEY(origin,origin_id,kind,resource_id,ref)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS ra_private_identity_resource ON ra_private_identities(kind,resource_id);
`

// Handle reservation seeks the projection's tombstones by kind and NOCASE ref.
const privateAccessTombstoneRefIndex = `CREATE INDEX IF NOT EXISTS ra_private_tombstone_ref ON ra_private_provenance_tombstones(kind,ref COLLATE NOCASE);`

// The expression index needs the atom-key function registered on every
// connection that writes the table, so it is created with the programs.
const privateAccessIdentityKeyIndex = `CREATE INDEX ra_private_identity_key ON ra_private_identities(kind,anx_resource_atom_key(CAST(ref AS BLOB)),resource_id)`

type privateAccessIdentitySource struct{ table, id, kind, resourceID, refs string }

func privateAccessIdentitySources() []privateAccessIdentitySource {
	var sources []privateAccessIdentitySource
	// Evidence and brief projection IDs are internal, never navigable.
	for _, s := range resourceaccess.OwnershipSources {
		if s.Kind == "work_evidence_record" || s.Kind == "work_evidence_alias" || s.Kind == "brief_progress" {
			continue
		}
		refs := "r." + s.ID
		switch s.Kind {
		case "thread", "board", "card", "topic", "document", "event", "artifact", "run":
			refs += ",r.handle"
		}
		sources = append(sources, privateAccessIdentitySource{s.Table, "r." + s.ID, "'" + s.Kind + "'", "r." + s.ID, refs})
	}
	return append(sources,
		privateAccessIdentitySource{"resource_handle_aliases", "json_array(r.resource_type,r.alias_handle)", "r.resource_type", "r.resource_id", "r.alias_handle"},
		privateAccessIdentitySource{"ra_private_provenance_tombstones", "json_array(r.kind,r.id,r.ref,r.owner)", "r.kind", "r.id", "r.ref"},
	)
}

func (s privateAccessIdentitySource) insert(prefix, from string) string {
	replace := func(v string) string { return strings.ReplaceAll(v, "r.", prefix) }
	var parts []string
	for _, ref := range strings.Split(s.refs, ",") {
		value := replace(ref)
		parts = append(parts, `SELECT '`+s.table+`',`+replace(s.id)+`,`+replace(s.kind)+`,`+replace(s.resourceID)+`,`+value+
			` FROM `+from+`(SELECT 1) WHERE COALESCE(`+value+`,'')<>''`)
	}
	return `INSERT INTO ra_private_identities(origin,origin_id,kind,resource_id,ref) ` + strings.Join(parts, " UNION ") + ` ON CONFLICT DO NOTHING;`
}

func privateAccessRevisionHandleInsert(kind, where string) string {
	return `INSERT INTO ra_private_identities(origin,origin_id,kind,resource_id,ref)
SELECT '` + kind + `_revisions_handle',r.revision_id,'` + kind + `_revision',r.revision_id,COALESCE(NULLIF(p.handle,''),p.id)||'-r'||r.revision_number
FROM ` + kind + `_revisions r JOIN ` + kind + `s p ON p.id=r.` + kind + `_id WHERE ` + where + ` ON CONFLICT DO NOTHING;`
}

// privateAccessIdentityPrograms maintain the index synchronously.
func privateAccessIdentityPrograms(present func(string) bool) []string {
	programs := []string{privateAccessIdentityKeyIndex}
	for _, s := range privateAccessIdentitySources() {
		if !present(s.table) {
			continue
		}
		clear := `DELETE FROM ra_private_identities WHERE origin='` + s.table + `' AND origin_id=` + strings.ReplaceAll(s.id, "r.", "OLD.") + `;`
		name := "ra_private_identity_index_" + s.table
		programs = append(programs,
			`CREATE TRIGGER `+name+`_insert AFTER INSERT ON `+s.table+` BEGIN `+s.insert("NEW.", "")+` END`,
			`CREATE TRIGGER `+name+`_update AFTER UPDATE ON `+s.table+` BEGIN `+clear+s.insert("NEW.", "")+` END`,
			`CREATE TRIGGER `+name+`_delete AFTER DELETE ON `+s.table+` BEGIN `+clear+` END`)
	}
	for _, kind := range []string{"document", "card"} {
		revisions, parents := kind+"_revisions", kind+"s"
		if !present(revisions) || !present(parents) {
			continue
		}
		clear := `DELETE FROM ra_private_identities WHERE origin='` + revisions + `_handle' AND origin_id=OLD.revision_id;`
		clearParent := `DELETE FROM ra_private_identities WHERE origin='` + revisions + `_handle' AND origin_id IN (SELECT revision_id FROM ` + revisions + ` WHERE ` + kind + `_id=OLD.id);`
		name := "ra_private_identity_index_" + kind + "_handles"
		programs = append(programs,
			`CREATE TRIGGER `+name+`_revision_insert AFTER INSERT ON `+revisions+` BEGIN `+privateAccessRevisionHandleInsert(kind, "r.revision_id=NEW.revision_id")+` END`,
			`CREATE TRIGGER `+name+`_revision_update AFTER UPDATE ON `+revisions+` BEGIN `+clear+privateAccessRevisionHandleInsert(kind, "r.revision_id=NEW.revision_id")+` END`,
			`CREATE TRIGGER `+name+`_revision_delete AFTER DELETE ON `+revisions+` BEGIN `+clear+` END`,
			`CREATE TRIGGER `+name+`_parent_insert AFTER INSERT ON `+parents+` BEGIN `+privateAccessRevisionHandleInsert(kind, "r."+kind+"_id=NEW.id")+` END`,
			`CREATE TRIGGER `+name+`_parent_update AFTER UPDATE OF handle,id ON `+parents+` BEGIN `+clearParent+privateAccessRevisionHandleInsert(kind, "r."+kind+"_id=NEW.id")+` END`,
			`CREATE TRIGGER `+name+`_parent_delete AFTER DELETE ON `+parents+` BEGIN `+clearParent+` END`)
	}
	return programs
}

// rebuildPrivateAccessIdentities derives the index from canonical rows in the
// transaction that installs its triggers, so no write can fall between.
func rebuildPrivateAccessIdentities(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM ra_private_identities`); err != nil {
		return err
	}
	for _, s := range privateAccessIdentitySources() {
		present, err := privateAccessSchemaHasTable(ctx, tx, s.table)
		if err != nil {
			return err
		}
		if present {
			if _, err := tx.ExecContext(ctx, s.insert("r.", s.table+" r, ")); err != nil {
				return err
			}
		}
	}
	for _, kind := range []string{"document", "card"} {
		if _, err := tx.ExecContext(ctx, privateAccessRevisionHandleInsert(kind, "true")); err != nil {
			return err
		}
	}
	return nil
}
