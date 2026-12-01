package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

const eventAliasIndexVersion = 164

const (
	eventAliasState  = "resource_access_event_alias_backfill"
	eventAliasGroup  = "resource_access_event_alias_groups"
	eventAliasMember = "resource_access_event_alias_members"
	eventAliasAttach = "resource_access_event_alias_attach"
	eventAliasKind   = resourceaccess.EventAliasGroupKind
)

// Install only empty schema and the upper watermark at startup. Historical
// events keep their serving edges until the background job replaces them.
// Replaying the migration preserves any active backfill position.
func installEventAliasIndex(ctx context.Context, tx *sql.Tx) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS ` + eventAliasGroup + `(id TEXT PRIMARY KEY,definition TEXT NOT NULL) WITHOUT ROWID`,
		`CREATE TABLE IF NOT EXISTS ` + eventAliasMember + `(event_id TEXT NOT NULL,group_id TEXT NOT NULL,PRIMARY KEY(event_id,group_id)) WITHOUT ROWID`,
		`CREATE INDEX IF NOT EXISTS idx_access_event_alias_members_group ON ` + eventAliasMember + `(group_id,event_id)`,
		`CREATE TABLE IF NOT EXISTS ` + eventAliasState + `(singleton INTEGER PRIMARY KEY CHECK(singleton=1),after_id,upper_id TEXT NOT NULL)`,
		`INSERT INTO ` + eventAliasState + `(singleton,upper_id) SELECT 1,id FROM events WHERE id IS NOT NULL ORDER BY id DESC LIMIT 1
			ON CONFLICT(singleton) DO NOTHING`,
		`CREATE TRIGGER IF NOT EXISTS access_event_alias_group_insert AFTER INSERT ON ` + eventAliasGroup + ` BEGIN
			` + accessSourceInsertPrefix + `SELECT '` + eventAliasKind + `',NEW.id,value FROM json_each(NEW.definition,'$.aliases') WHERE true` + accessSourceInsertSuffix + `
		END`,
		`CREATE VIEW IF NOT EXISTS ` + eventAliasAttach + `(event_id,group_id,definition) AS SELECT m.event_id,g.id,g.definition FROM ` + eventAliasMember + ` m JOIN ` + eventAliasGroup + ` g ON g.id=m.group_id`,
		`CREATE TRIGGER IF NOT EXISTS access_event_alias_attach_insert INSTEAD OF INSERT ON ` + eventAliasAttach + ` BEGIN
			INSERT INTO ` + eventAliasGroup + ` VALUES(NEW.group_id,NEW.definition) ON CONFLICT(id) DO NOTHING;
			SELECT CASE WHEN NOT EXISTS(SELECT 1 FROM ` + eventAliasGroup + ` WHERE id=NEW.group_id AND definition=NEW.definition)
				THEN RAISE(ABORT,'event alias group definition mismatch') END;
			INSERT INTO ` + eventAliasMember + ` VALUES(NEW.event_id,NEW.group_id) ON CONFLICT DO NOTHING;
		END`,
		`CREATE TRIGGER IF NOT EXISTS access_event_alias_member_insert AFTER INSERT ON ` + eventAliasMember + ` BEGIN
			INSERT INTO resource_access_admission_links(origin,origin_id,via_id,parent_kind,parent_id,child_kind,child_id,ledger)
				VALUES('event_alias',NEW.event_id,0,'` + eventAliasKind + `',NEW.group_id,'event',NEW.event_id,0);
		END`,
		`CREATE TRIGGER IF NOT EXISTS access_event_alias_member_delete AFTER DELETE ON ` + eventAliasMember + ` BEGIN
			DELETE FROM resource_access_admission_links WHERE origin='event_alias' AND origin_id=OLD.event_id
				AND via_id=0 AND parent_kind='` + eventAliasKind + `' AND parent_id=OLD.group_id
				AND child_kind='event' AND child_id=OLD.event_id AND ledger=0;
			DELETE FROM ` + eventAliasGroup + ` WHERE id=OLD.group_id
				AND NOT EXISTS(SELECT 1 FROM ` + eventAliasMember + ` WHERE group_id=OLD.group_id);
		END`,
		`CREATE TRIGGER IF NOT EXISTS access_event_alias_group_delete AFTER DELETE ON ` + eventAliasGroup + ` BEGIN
			DELETE FROM resource_access_edges WHERE source_kind='` + eventAliasKind + `' AND source_id=OLD.id;
		END`,
	}
	source := resourceaccess.OwnershipSource{Table: "events", Kind: "event", ID: "id", Columns: []string{"refs_json", "payload_json", "trash_reason"}}
	clear := `DELETE FROM ` + eventAliasMember + ` WHERE event_id=OLD.id;
		DELETE FROM resource_access_edges WHERE source_kind='event' AND source_id=OLD.id;`
	insert := eventAliasAttachSQL("NEW.", "", "1", false) + accessSourceInsertPrefix +
		accessSourceSelect(source, source.Columns, "NEW.", "") + ` EXCEPT SELECT 'event',NEW.id,target_ref FROM (` +
		eventAliasAtomsSQL("NEW.id") + ") WHERE true" + accessSourceInsertSuffix
	for _, op := range []string{"insert", "update", "delete"} {
		statements = append(statements, `DROP TRIGGER IF EXISTS access_events_`+op)
	}
	statements = append(statements,
		`CREATE TRIGGER access_events_insert AFTER INSERT ON events BEGIN `+insert+` END`,
		`CREATE TRIGGER access_events_update AFTER UPDATE OF id,refs_json,payload_json,trash_reason ON events BEGIN `+clear+insert+` END`,
		`CREATE TRIGGER access_events_delete AFTER DELETE ON events BEGIN `+clear+` END`,
	)
	for _, q := range statements {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("install event alias index: %w", err)
		}
	}
	if err := installResourceAccessEpochTriggers(ctx, tx, []string{eventAliasMember}); err != nil {
		return err
	}
	for _, op := range []string{"INSERT", "DELETE"} {
		if _, err := tx.ExecContext(ctx, `CREATE TRIGGER IF NOT EXISTS receipt_access_event_alias_member_`+strings.ToLower(op)+` AFTER `+op+` ON `+eventAliasMember+`
			BEGIN UPDATE receipt_access_epoch SET version=version+1 WHERE singleton=1; END`); err != nil {
			return err
		}
	}
	return nil
}

// The publication lookup is a point read on work_metadata.card_id. The
// extractor also checks the decoded card ID and the event's explicit card ref.
func eventAliasAttachSQL(prefix, from, where string, historical bool) string {
	payload := prefix + "payload_json"
	sourceRefs := func(path string) string {
		return `json_type(` + payload + `,'` + path + `.source_refs')='array' OR json_type(` + payload + `,'` + path + `.patch.source_refs')='array'`
	}
	card := `CASE WHEN json_valid(` + payload + `) THEN CASE
		WHEN ` + sourceRefs("$.payload") + ` THEN json_extract(` + payload + `,'$.payload.card_id')
		WHEN ` + sourceRefs("$") + ` THEN json_extract(` + payload + `,'$.card_id') END END`
	metadata := `(SELECT metadata_json FROM work_metadata WHERE card_id=` + card + `)`
	args := []string{payload, prefix + "refs_json", prefix + "trash_reason", metadata, card}
	for i, arg := range args {
		args[i] = "CAST(" + arg + " AS BLOB)"
	}
	groups := `json_each(anx_event_alias_groups(` + strings.Join(args, ",") + `))`
	if historical {
		// Retain old direct edges if any spelling lacks its original edge
		// or a historical wakeup key may have incomplete legacy links.
		where += ` AND NOT EXISTS(SELECT 1 FROM json_each(g.value,'$.definition.aliases') a
			WHERE NOT EXISTS(SELECT 1 FROM resource_access_edges e
				JOIN resource_access_compact_edges c ON c.edge_id=e.rowid
				WHERE e.source_kind='event' AND e.source_id=` + prefix + `id AND e.target_ref=a.value
				AND e.ref_external=0 AND c.target_key=unhex(anx_resource_atom_key(CAST(a.value AS BLOB))))
			OR EXISTS(SELECT 1 FROM resource_access_admission_keys k
				WHERE k.atom=unhex(anx_resource_atom_key(CAST(a.value AS BLOB))) AND k.origin='historical_wakeup'))`
	}
	return `INSERT INTO ` + eventAliasAttach + ` SELECT ` + prefix + `id,json_extract(g.value,'$.id'),
		json_extract(g.value,'$.definition') FROM ` + from + groups + ` g WHERE ` + where + `;`
}

func eventAliasAtomsSQL(id string) string {
	return `SELECT e.target_ref FROM ` + eventAliasMember + ` m CROSS JOIN resource_access_edges e
		ON e.source_kind='` + eventAliasKind + `' AND e.source_id=m.group_id WHERE m.event_id=` + id
}
