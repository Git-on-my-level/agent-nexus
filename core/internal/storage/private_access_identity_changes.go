package storage

import "strings"

func privateAccessIdentityChangeTriggers() []string {
	type identityInput struct {
		table, kind, id string
		columns         string
	}
	inputs := []identityInput{
		{"resource_handle_aliases", "@resource_type", "@resource_id", "resource_type,resource_id,alias_handle"},
		{"ra_private_provenance_tombstones", "@kind", "@id", "kind,id,ref"},
		{"work_metadata", "'card'", "@card_id", "card_id,metadata_json,authority"},
		{"ra_private_provenance_wakeups", "'wakeup'", "@id", "id,ref,navigation"},
	}
	for _, source := range privateAccessMatchSources(false) {
		switch source.Kind {
		case "thread", "board", "topic", "card", "document", "artifact", "event", "run":
			inputs = append(inputs, identityInput{source.Table, "'" + source.Kind + "'", "@" + source.ID, source.ID + ",handle"})
		case "card_revision", "document_revision":
			parent := strings.TrimSuffix(source.Kind, "_revision")
			inputs = append(inputs, identityInput{source.Table, "'" + source.Kind + "'", "@" + source.ID,
				source.ID + ",revision_number," + parent + "_id"})
		}
	}
	var programs []string
	for _, input := range inputs {
		for _, change := range []struct{ event, row string }{
			{"INSERT", "NEW"}, {"UPDATE", "NEW"}, {"DELETE", "OLD"},
		} {
			kind := strings.ReplaceAll(input.kind, "@", change.row+".")
			id := strings.ReplaceAll(input.id, "@", change.row+".")
			oldKind := strings.ReplaceAll(input.kind, "@", "OLD.")
			oldID := strings.ReplaceAll(input.id, "@", "OLD.")
			guard := "EXISTS(SELECT 1 FROM ra_private_closure WHERE (kind,id)=(" + kind + "," + id + "))"
			body := privateAccessRepublish(kind, id)
			event := change.event
			if event == "UPDATE" {
				event += " OF " + input.columns
				guard = "(" + guard + " OR EXISTS(SELECT 1 FROM ra_private_closure WHERE (kind,id)=(" + oldKind + "," + oldID + ")))"
				var changed []string
				for _, column := range strings.Split(input.columns, ",") {
					old, next := "OLD."+column, "NEW."+column
					if input.table == "work_metadata" && column == "metadata_json" {
						old = "json_extract(" + old + ",'$.source.url')"
						next = "json_extract(" + next + ",'$.source.url')"
					}
					changed = append(changed, old+" IS NOT "+next)
				}
				guard += " AND (" + strings.Join(changed, " OR ") + ")"
				// A changed key can leave the old target restricted by a
				// retained identity. Rebuild both keys from current rows.
				if oldID != id || oldKind != kind {
					body += privateAccessRepublish(oldKind, oldID)
				}
			}
			programs = append(programs, "CREATE TRIGGER ra_private_identity_"+input.table+"_"+strings.ToLower(change.event)+
				" AFTER "+event+" ON "+input.table+" WHEN "+guard+" BEGIN "+body+privateAccessIndependentQueue+" END")
		}
	}
	programs = append(programs,
		`CREATE TRIGGER ra_private_independent_message_move
AFTER UPDATE OF thread_id,type ON events
WHEN (OLD.thread_id,OLD.type) IS NOT (NEW.thread_id,NEW.type)
AND (OLD.type='message_posted' OR NEW.type='message_posted')
AND EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='event' AND id=NEW.id)
BEGIN `+privateAccessIndependentQueue+` END`)
	return append(programs, privateAccessRevisionParentTriggers()...)
}

func privateAccessRevisionParentTriggers() []string {
	programs := []string{`
CREATE VIEW ra_private_republish_revision(kind,id) AS SELECT '', '' WHERE 0;
CREATE TRIGGER ra_private_republish_revision_insert INSTEAD OF INSERT ON ra_private_republish_revision
BEGIN ` + privateAccessRepublish("NEW.kind", "NEW.id") + ` END;`}
	for _, kind := range []string{"card", "document"} {
		for _, operation := range []struct{ suffix, event, parent string }{
			{"insert", "INSERT", "r." + kind + "_id=NEW.id"},
			{"update", "UPDATE OF handle,id", "r." + kind + "_id IN (OLD.id,NEW.id)"},
			{"delete", "DELETE", "r." + kind + "_id=OLD.id"},
		} {
			revisions := `SELECT '` + kind + `_revision',r.revision_id FROM ` + kind + `_revisions r
WHERE ` + operation.parent + ` AND EXISTS(
	SELECT 1 FROM ra_private_closure c WHERE c.kind='` + kind + `_revision' AND c.id=r.revision_id
)`
			guard := "EXISTS(" + revisions + ")"
			if operation.suffix == "update" {
				guard = "(OLD.handle,OLD.id) IS NOT (NEW.handle,NEW.id) AND " + guard
			}
			programs = append(programs, "CREATE TRIGGER ra_private_revision_parent_"+kind+"_"+operation.suffix+
				" AFTER "+operation.event+" ON "+kind+"s WHEN "+guard+
				" BEGIN INSERT INTO ra_private_republish_revision "+revisions+";"+privateAccessIndependentQueue+" END")
		}
	}
	return programs
}

func privateAccessRepublish(kind, id string) string {
	return `DELETE FROM ra_private_spellings WHERE (kind,id)=(` + kind + `,` + id + `);` +
		privateAccessPublishSpellings(kind, id)
}
