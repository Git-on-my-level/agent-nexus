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

// On first install, historical events keep their serving edges until the
// background job replaces them. Replay repairs shared edges and preserves
// any active backfill position.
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
		accessSourceInsertPrefix + `SELECT '` + eventAliasKind + `',g.id,a.value
			FROM ` + eventAliasGroup + ` g, json_each(g.definition,'$.aliases') a WHERE true` + accessSourceInsertSuffix,
	}
	source := resourceaccess.OwnershipSource{Table: "events", Kind: "event", ID: "id", Columns: []string{"refs_json", "payload_json", "trash_reason"}}
	clear := `DELETE FROM ` + eventAliasMember + ` WHERE event_id=OLD.id;
		DELETE FROM resource_access_edges WHERE source_kind='event' AND source_id=OLD.id;`
	attach := eventAliasAttachSQL("NEW.", "", "1", false)
	direct := accessSourceSelect(source, source.Columns, "NEW.", "") + ` EXCEPT SELECT 'event',NEW.id,target_ref FROM (` +
		eventAliasAtomsSQL("NEW.id") + ") WHERE true"
	insert := accessSourceInsertPrefix + direct + accessSourceInsertSuffix
	// Keep shared groups and direct edges that still contribute to the event.
	// Long direct atoms are compared in their stored sentinel form.
	update := attach + `DELETE FROM ` + eventAliasMember + ` WHERE event_id=OLD.id
		AND (OLD.id IS NOT NEW.id OR group_id NOT IN (
			SELECT json_extract(value,'$.id') FROM ` + eventAliasGroupsSQL("NEW.") + `));` +
		insert + `DELETE FROM resource_access_edges WHERE source_kind='event' AND source_id=OLD.id
		AND (OLD.id IS NOT NEW.id OR target_ref NOT IN (
			WITH proposed(kind,id,ref) AS (` + direct + `)
			SELECT CASE WHEN ` + resourceaccess.LongInlineAtomSQL("ref", "0") + `
				THEN ` + resourceaccess.LongAtomSentinelSQL("ref") + ` ELSE ref END FROM proposed));`
	changed := `OLD.id IS NOT NEW.id OR OLD.refs_json IS NOT NEW.refs_json
		OR OLD.payload_json IS NOT NEW.payload_json OR OLD.trash_reason IS NOT NEW.trash_reason`
	for _, op := range []string{"insert", "update", "delete"} {
		statements = append(statements, `DROP TRIGGER IF EXISTS access_events_`+op)
	}
	statements = append(statements,
		`CREATE TRIGGER access_events_insert AFTER INSERT ON events BEGIN `+attach+insert+` END`,
		`CREATE TRIGGER access_events_update AFTER UPDATE OF id,refs_json,payload_json,trash_reason ON events WHEN `+changed+` BEGIN `+update+` END`,
		`CREATE TRIGGER access_events_delete AFTER DELETE ON events BEGIN `+clear+` END`,
		`DROP TRIGGER IF EXISTS access_epoch_events_update`,
		admissionNarrowUpdateProgram("access_epoch_events_update", `CREATE TRIGGER access_epoch_events_update AFTER UPDATE ON events WHEN `+changed+`
			OR OLD.actor_id IS NOT NEW.actor_id OR OLD.archived_at IS NOT NEW.archived_at
			OR OLD.archived_by IS NOT NEW.archived_by OR OLD.created_at IS NOT NEW.created_at
			OR OLD.handle IS NOT NEW.handle OR OLD.thread_id IS NOT NEW.thread_id
			OR OLD.trashed_at IS NOT NEW.trashed_at OR OLD.trashed_by IS NOT NEW.trashed_by
			OR OLD.ts IS NOT NEW.ts OR OLD.type IS NOT NEW.type
			BEGIN UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1; END`),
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

func verifyEventAliasIndex(ctx context.Context, tx *sql.Tx) error {
	for _, object := range []struct{ kind, name, table, marker string }{
		{"table", eventAliasGroup, eventAliasGroup, ""},
		{"table", eventAliasMember, eventAliasMember, ""},
		{"index", "idx_access_event_alias_members_group", eventAliasMember, ""},
		{"view", eventAliasAttach, eventAliasAttach, eventAliasMember},
		{"trigger", "access_event_alias_attach_insert", eventAliasAttach, eventAliasGroup},
		{"trigger", "access_event_alias_group_insert", eventAliasGroup, "resource_access_edges"},
		{"trigger", "access_event_alias_group_delete", eventAliasGroup, "resource_access_edges"},
		{"trigger", "access_event_alias_member_insert", eventAliasMember, "resource_access_admission_links"},
		{"trigger", "access_event_alias_member_delete", eventAliasMember, "resource_access_admission_links"},
		{"trigger", "access_events_insert", "events", eventAliasAttach},
		{"trigger", "access_events_update", "events", eventAliasAttach},
		{"trigger", "access_events_delete", "events", eventAliasMember},
	} {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema
			WHERE type=? AND name=? AND tbl_name=? AND instr(sql,?)>0)`,
			object.kind, object.name, object.table, object.marker).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("event alias index %s missing or incomplete: %s", object.kind, object.name)
		}
	}
	var incomplete bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+eventAliasGroup+` g
		WHERE json_type(g.definition,'$.aliases') IS NOT 'array' OR json_array_length(g.definition,'$.aliases')=0
		OR EXISTS(SELECT 1 FROM json_each(g.definition,'$.aliases') a
			WHERE NOT EXISTS(SELECT 1 FROM resource_access_edges e
				WHERE e.source_kind=? AND e.source_id=g.id AND e.target_ref=a.value AND e.ref_external=0)))`,
		eventAliasKind).Scan(&incomplete); err != nil {
		return err
	}
	if incomplete {
		return fmt.Errorf("event alias group edges missing or incomplete")
	}
	return nil
}

// The publication lookup is a point read on work_metadata.card_id. The
// extractor also checks the decoded card ID and the event's explicit card ref.
func eventAliasGroupsSQL(prefix string) string {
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
	return `json_each(anx_event_alias_groups(` + strings.Join(args, ",") + `))`
}

func eventAliasAttachSQL(prefix, from, where string, historical bool) string {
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
		json_extract(g.value,'$.definition') FROM ` + from + eventAliasGroupsSQL(prefix) + ` g WHERE ` + where + `;`
}

func eventAliasAtomsSQL(id string) string {
	return `SELECT e.target_ref FROM ` + eventAliasMember + ` m CROSS JOIN resource_access_edges e
		ON e.source_kind='` + eventAliasKind + `' AND e.source_id=m.group_id WHERE m.event_id=` + id
}
