package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

const privateAccessReadIndexes = `
CREATE INDEX IF NOT EXISTS ra_private_closure_owner ON ra_private_closure(unconditional,owner,kind,id);
CREATE INDEX IF NOT EXISTS ra_private_unproven ON ra_private_change_log(kind,id) WHERE stage<3;
`

const privateAccessIndexSchema = `
CREATE TABLE ra_private_control(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	mode TEXT NOT NULL DEFAULT 'off' CHECK(mode IN ('off','compare','on')),
	generation INTEGER NOT NULL DEFAULT 0
);
INSERT INTO ra_private_control(singleton) VALUES(1);
CREATE TABLE ra_private_roots(
	kind TEXT NOT NULL, id TEXT NOT NULL, unconditional INTEGER NOT NULL, owner NOT NULL,
	PRIMARY KEY(kind,id,unconditional,owner)
) WITHOUT ROWID;
CREATE INDEX ra_private_root_owner ON ra_private_roots(unconditional,owner,kind,id);
CREATE TABLE ra_private_closure(
	kind TEXT NOT NULL, id TEXT NOT NULL, unconditional INTEGER NOT NULL, owner NOT NULL,
	PRIMARY KEY(kind,id,unconditional,owner)
) WITHOUT ROWID;
CREATE TABLE ra_private_spellings(
	kind TEXT NOT NULL, id TEXT NOT NULL, mode TEXT NOT NULL, ref TEXT NOT NULL,
	is_ref INTEGER NOT NULL, atom BLOB NOT NULL, prose_atom BLOB NOT NULL,
	PRIMARY KEY(kind,id,mode,ref,is_ref)
) WITHOUT ROWID;
CREATE INDEX ra_private_spelling_atom ON ra_private_spellings(atom,mode,kind,id);
CREATE INDEX ra_private_spelling_ref ON ra_private_spellings(ref,is_ref,mode,kind,id);
CREATE INDEX ra_private_spelling_prose ON ra_private_spellings(prose_atom,is_ref,mode,kind,id,ref);
CREATE TABLE ra_private_prose_prefixes(
	atom BLOB PRIMARY KEY, spellings INTEGER NOT NULL CHECK(spellings>0)
) WITHOUT ROWID;
CREATE TABLE ra_private_matches(
	source_kind TEXT NOT NULL, source_id TEXT NOT NULL,
	target_kind TEXT NOT NULL, target_id TEXT NOT NULL,
	PRIMARY KEY(target_kind,target_id,source_kind,source_id)
) WITHOUT ROWID;
CREATE TABLE ra_private_pending_scan(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	phase INTEGER NOT NULL DEFAULT 0, batches_completed INTEGER NOT NULL DEFAULT 0,
	last_kind, last_id, last_unconditional, last_owner
);
CREATE TABLE ra_private_change_log(
	kind TEXT NOT NULL, id TEXT NOT NULL,
	stage INTEGER NOT NULL DEFAULT 0, cursor1, cursor2,
	PRIMARY KEY(kind,id)
) WITHOUT ROWID;
`

func installPrivateAccessIndex(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, privateAccessIndependentSchema+privateAccessCutoverEvidenceSchema+privateAccessDropJournal); err != nil {
		return err
	}
	exists, err := sqliteTableExists(ctx, tx, "ra_private_control")
	if err != nil {
		return err
	}
	if exists {
		if _, err := tx.ExecContext(ctx, privateAccessReadIndexes); err != nil {
			return err
		}
		if err := upgradePrivateAccessHistoryTriggers(ctx, tx); err != nil {
			return err
		}
		return upgradePrivateAccessIndependentMatcher(ctx, tx)
	}
	if _, err := tx.ExecContext(ctx, privateAccessIndexSchema+privateAccessReadIndexes); err != nil {
		return err
	}
	for _, trigger := range privateAccessWriteTriggers() {
		if _, err := tx.ExecContext(ctx, trigger); err != nil {
			return fmt.Errorf("install private access writer: %w", err)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ra_private_pending_scan(singleton) VALUES(1)`)
	return err
}

// During the rollback window the selected writer already runs the Go atom
// extractor, resolves exact/prose and structural contributions, and retracts
// memberships by walking from surviving declarations. Project those resolved
// deltas in the same transaction. Attaching to the output relations also
// covers maintenance, imports and writes from a rolled-back binary.
func privateAccessWriteTriggers() []string {
	var triggers []string
	for _, relation := range []struct {
		old, next string
		selected  bool
	}{
		{"resource_access_admission_roots", "ra_private_roots", false},
		{"resource_access_admission_owners", "ra_private_closure", true},
	} {
		insert := `INSERT INTO ` + relation.next + ` VALUES(NEW.kind,NEW.id,NEW.unconditional,NEW.owner) ON CONFLICT DO NOTHING;`
		remove := `DELETE FROM ` + relation.next + ` WHERE kind=OLD.kind AND id=OLD.id AND unconditional=OLD.unconditional AND owner IS OLD.owner;`
		when := func(row string) string {
			if !relation.selected {
				return "1"
			}
			return row + ".ledger=2"
		}
		triggers = append(triggers,
			`CREATE TRIGGER ra_private_sync_`+relation.next+`_insert AFTER INSERT ON `+relation.old+` WHEN `+when("NEW")+` BEGIN `+insert+` END`,
			`CREATE TRIGGER ra_private_sync_`+relation.next+`_delete AFTER DELETE ON `+relation.old+` WHEN `+when("OLD")+` BEGIN `+remove+` END`)
		// Contribution counts do not change a label. Direct updates of label
		// keys are unsupported by the legacy writers but remain safe for imports.
		insert = strings.Replace(insert, `VALUES(NEW.kind,NEW.id,NEW.unconditional,NEW.owner)`, `SELECT NEW.kind,NEW.id,NEW.unconditional,NEW.owner WHERE `+when("NEW"), 1)
		remove = strings.TrimSuffix(remove, ";") + " AND " + when("OLD") + ";"
		columns := "kind,id,unconditional,owner"
		changed := "(OLD.kind,OLD.id,OLD.unconditional,OLD.owner) IS NOT (NEW.kind,NEW.id,NEW.unconditional,NEW.owner)"
		if relation.selected {
			columns += ",ledger"
			changed += " OR OLD.ledger IS NOT NEW.ledger"
		}
		triggers = append(triggers, `CREATE TRIGGER ra_private_sync_`+relation.next+`_update AFTER UPDATE OF `+columns+` ON `+relation.old+` WHEN `+changed+` BEGIN `+remove+insert+` END`)
	}

	insertMatch := `INSERT INTO ra_private_matches VALUES(NEW.child_kind,NEW.child_id,NEW.parent_kind,NEW.parent_id) ON CONFLICT DO NOTHING;`
	deleteMatch := `DELETE FROM ra_private_matches WHERE
(target_kind,target_id,source_kind,source_id)=(OLD.parent_kind,OLD.parent_id,OLD.child_kind,OLD.child_id)
AND NOT EXISTS(SELECT 1 FROM resource_access_admission_graph g WHERE
(g.child_kind,g.child_id)=(OLD.child_kind,OLD.child_id) AND g.ledger IN (0,2)
AND (g.parent_kind,g.parent_id)=(OLD.parent_kind,OLD.parent_id));`
	triggers = append(triggers,
		`CREATE TRIGGER ra_private_graph_insert AFTER INSERT ON resource_access_admission_graph
WHEN NEW.ledger IN (0,2) AND EXISTS(SELECT 1 FROM ra_private_closure WHERE kind=NEW.parent_kind AND id=NEW.parent_id)
BEGIN `+insertMatch+` END`,
		`CREATE TRIGGER ra_private_graph_delete AFTER DELETE ON resource_access_admission_graph
WHEN OLD.ledger IN (0,2) BEGIN `+deleteMatch+` END`)

	// Keep the selector prefix counts independently. Unused branches never
	// need to scan a workspace vocabulary to reject an unrelated prose atom.
	prefixes := func(row string) string {
		return `SELECT unhex(value) FROM json_each(` + resourceaccess.ProsePrefixesSQL(row+".ref") + `)`
	}
	triggers = append(triggers,
		`CREATE TRIGGER ra_private_prefix_insert AFTER INSERT ON ra_private_spellings WHEN NEW.mode='selector' AND NEW.is_ref=1 BEGIN
INSERT INTO ra_private_prose_prefixes SELECT p.*,1 FROM (`+prefixes("NEW")+`) p WHERE true ON CONFLICT(atom) DO UPDATE SET spellings=spellings+1;
END`,
		`CREATE TRIGGER ra_private_prefix_delete AFTER DELETE ON ra_private_spellings WHEN OLD.mode='selector' AND OLD.is_ref=1 BEGIN
DELETE FROM ra_private_prose_prefixes WHERE atom IN (`+prefixes("OLD")+`) AND spellings=1;
UPDATE ra_private_prose_prefixes SET spellings=spellings-1 WHERE atom IN (`+prefixes("OLD")+`) AND spellings>1;
END`)
	triggers = append(triggers, `CREATE TRIGGER ra_private_mode_epoch AFTER UPDATE OF mode ON ra_private_control
WHEN OLD.mode IS NOT NEW.mode BEGIN
UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1;
END`, `CREATE TRIGGER ra_private_scan_generation AFTER INSERT ON ra_private_pending_scan BEGIN
UPDATE ra_private_control SET generation=generation+1 WHERE singleton=1;
END`)
	triggers = append(triggers, privateAccessQueueTriggers()...)
	return append(triggers, privateAccessHistoryTriggers()...)
}

func privateAccessQueueTriggers() []string {
	var triggers []string
	for _, input := range []struct{ table, id string }{
		{"ra_private_closure", "id"},
		{"ra_private_roots", "id"},
		{"resource_access_identities", "resource_id"},
		{"ra_private_provenance_wakeups", "id"},
	} {
		for _, change := range []struct{ event, row string }{
			{"INSERT", "NEW"},
			{"DELETE", "OLD"},
		} {
			kind := change.row + ".kind"
			id := change.row + "." + input.id
			when := ""
			switch input.table {
			case "resource_access_identities":
				when = ` WHEN EXISTS(SELECT 1 FROM ra_private_closure WHERE kind=` + kind + ` AND id=` + id + `)`
			case "ra_private_provenance_wakeups":
				kind = "'wakeup'"
				when = ` WHEN EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='wakeup' AND id=` + id + `)`
			}
			triggers = append(triggers, `CREATE TRIGGER ra_private_queue_`+input.table+`_`+strings.ToLower(change.event)+
				` AFTER `+change.event+` ON `+input.table+when+` BEGIN `+privateAccessEnqueueSQL(kind, id)+` END`)
		}
	}
	for _, change := range []struct{ event, conditions string }{
		{"INSERT", "NEW.authority<>'nexus'"},
		{"UPDATE OF metadata_json,authority", "(OLD.authority IS NOT NEW.authority OR json_extract(OLD.metadata_json,'$.source.url') IS NOT json_extract(NEW.metadata_json,'$.source.url'))"},
		{"DELETE", "OLD.authority<>'nexus'"},
	} {
		op, _, _ := strings.Cut(change.event, " ")
		id := "NEW.card_id"
		if op == "DELETE" {
			id = "OLD.card_id"
		}
		triggers = append(triggers, `CREATE TRIGGER ra_private_queue_source_url_`+strings.ToLower(op)+` AFTER `+change.event+
			` ON work_metadata WHEN `+change.conditions+` AND EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='card' AND id=`+id+`)
BEGIN `+privateAccessEnqueueSQL("'card'", id)+` END`)
	}
	return triggers
}

func privateAccessEnqueueSQL(kind, id string) string {
	return `INSERT INTO ra_private_change_log(kind,id) VALUES(` + kind + `,` + id + `)
ON CONFLICT(kind,id) DO UPDATE SET stage=0,cursor1=NULL,cursor2=NULL WHERE stage<>0;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2) ON CONFLICT DO NOTHING;`
}
