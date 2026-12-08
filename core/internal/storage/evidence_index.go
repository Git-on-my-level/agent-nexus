package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// The index is a rebuildable projection, updated in the canonical write's
// transaction. Reads look up exact keys; no workspace metadata scan is needed.
func applyMigration65EvidenceIndex(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "work_metadata")
	if err != nil || !exists {
		return err
	}
	cardsExist, err := sqliteTableExists(ctx, tx, "cards")
	if err != nil {
		return err
	}
	if cardsExist {
		if _, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_cards_read_thread ON cards(COALESCE(NULLIF(trim(thread_id),''),trim(parent_thread_id)))`); err != nil {
			return err
		}
	}
	statements := []string{
		`DROP INDEX IF EXISTS idx_work_source_url;`,
		`CREATE INDEX idx_work_source_url ON work_metadata(json_extract(metadata_json,'$.source.url'),card_id);`,

		`DROP TRIGGER IF EXISTS work_evidence_metadata_insert;`,
		`DROP TRIGGER IF EXISTS work_evidence_metadata_update;`,
		`DROP TRIGGER IF EXISTS work_evidence_metadata_delete;`,
		`DROP VIEW IF EXISTS work_evidence_keys;`,
		`DROP VIEW IF EXISTS work_evidence_entries;`,
		`DROP TABLE IF EXISTS work_evidence_index;`,
		`DROP TABLE IF EXISTS work_evidence_records;`,
		`CREATE TABLE work_evidence_records(id INTEGER PRIMARY KEY,card_id TEXT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,slot TEXT NOT NULL,evidence_json TEXT NOT NULL,UNIQUE(card_id,slot));`,
		`CREATE TABLE work_evidence_index(id INTEGER PRIMARY KEY,card_id TEXT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,lookup_key TEXT NOT NULL,evidence_id INTEGER NOT NULL REFERENCES work_evidence_records(id) ON DELETE CASCADE,UNIQUE(evidence_id,lookup_key));`,
		`CREATE INDEX idx_work_evidence_lookup ON work_evidence_index(lookup_key,id);`,
		`CREATE INDEX idx_work_evidence_card ON work_evidence_index(card_id);`,
		`CREATE VIEW work_evidence_entries AS
 SELECT m.card_id,'refs:'||j.key AS slot,j.value AS evidence_json FROM work_metadata m,json_each(m.metadata_json,'$.source_refs') j WHERE j.type='object' AND CAST(j.key AS INTEGER)<2000
 UNION ALL SELECT m.card_id,'obs:'||j.key,json_patch(j.value,json_object('observed_at',COALESCE(NULLIF(json_extract(j.value,'$.observed_at'),''),json_extract(o.body_json,'$.observed_at'),''))) FROM work_metadata m JOIN work_observations o ON o.id=m.latest_observation_id,json_each(o.body_json,'$.evidence') j WHERE j.type='object' AND CAST(j.key AS INTEGER)<2000
 UNION ALL SELECT m.card_id,'source',json_patch(COALESCE(json_extract(m.metadata_json,'$.source'),'{}'),json_object(
 'authority',m.authority,'connection_id',COALESCE(m.connection_id,''),'native_id',COALESCE(m.native_id,''),
 'title',COALESCE(json_extract(o.body_json,'$.facts.title'),json_extract(m.metadata_json,'$.title'),json_extract(m.metadata_json,'$.source.title'),''),
 'status',COALESCE(NULLIF(json_extract(o.body_json,'$.facts.native_status'),''),json_extract(o.body_json,'$.facts.phase'),''),
 'phase',COALESCE(json_extract(o.body_json,'$.facts.phase'),''),
 'identifier',COALESCE(json_extract(o.body_json,'$.facts.identifier'),json_extract(m.metadata_json,'$.source.identifier'),''),
 'identifier_aliases',json(CASE WHEN json_type(o.body_json,'$.facts.identifier_aliases')='array' THEN json_extract(o.body_json,'$.facts.identifier_aliases') WHEN json_type(m.metadata_json,'$.source.identifier_aliases')='array' THEN json_extract(m.metadata_json,'$.source.identifier_aliases') ELSE '[]' END),
 'aliases',json(CASE WHEN json_type(o.body_json,'$.facts.aliases')='array' THEN json_extract(o.body_json,'$.facts.aliases') WHEN json_type(m.metadata_json,'$.source.aliases')='array' THEN json_extract(m.metadata_json,'$.source.aliases') ELSE '[]' END),
 'observed_at',COALESCE(json_extract(o.body_json,'$.observed_at'),''),
 'source_activity_at',COALESCE(CASE WHEN julianday(json_extract(o.body_json,'$.source_activity_at'))>julianday(json_extract(o.body_json,'$.meaningful_progress_at')) THEN json_extract(o.body_json,'$.source_activity_at') END,json_extract(o.body_json,'$.meaningful_progress_at'),json_extract(o.body_json,'$.source_activity_at'),'')))
 FROM work_metadata m LEFT JOIN work_observations o ON o.id=m.latest_observation_id WHERE m.authority<>'nexus';`,
		`CREATE VIEW work_evidence_keys AS
 SELECT DISTINCT e.card_id,e.id AS evidence_id,k.value AS lookup_key FROM work_evidence_records e,json_each(json_array(
 json_extract(e.evidence_json,'$.native_id'),json_extract(e.evidence_json,'$.authority')||':'||json_extract(e.evidence_json,'$.native_id'),json_extract(e.evidence_json,'$.url'),json_extract(e.evidence_json,'$.identifier'))) k WHERE k.type='text' AND length(trim(k.value))>0 AND length(CAST(k.value AS BLOB))<=2048
 UNION SELECT e.card_id,e.id,k.value FROM work_evidence_records e,json_each(e.evidence_json,'$.identifier_aliases') k WHERE json_type(e.evidence_json,'$.identifier_aliases')='array' AND CAST(k.key AS INTEGER)<50 AND k.type='text' AND length(trim(k.value))>0 AND length(CAST(k.value AS BLOB))<=2048
 UNION SELECT e.card_id,e.id,k.value FROM work_evidence_records e,json_each(e.evidence_json,'$.aliases') k WHERE json_type(e.evidence_json,'$.aliases')='array' AND CAST(k.key AS INTEGER)<50 AND k.type='text' AND length(trim(k.value))>0 AND length(CAST(k.value AS BLOB))<=2048;`,
	}
	for _, q := range statements {
		if _, err = tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("evidence index: %w", err)
		}
	}
	// Backfill bounded card batches; no alias row duplicates the evidence JSON.
	cursor := ""
	for {
		rows, err := tx.QueryContext(ctx, `SELECT card_id FROM work_metadata WHERE card_id>? ORDER BY card_id LIMIT 32`, cursor)
		if err != nil {
			return err
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			break
		}
		encoded, _ := json.Marshal(ids)
		for _, q := range []string{
			`INSERT INTO work_evidence_records(card_id,slot,evidence_json) SELECT card_id,slot,evidence_json FROM work_evidence_entries WHERE card_id IN (SELECT value FROM json_each(?))`,
			`INSERT INTO work_evidence_index(card_id,lookup_key,evidence_id) SELECT card_id,lookup_key,evidence_id FROM work_evidence_keys WHERE card_id IN (SELECT value FROM json_each(?))`,
		} {
			if _, err = tx.ExecContext(ctx, q, string(encoded)); err != nil {
				return fmt.Errorf("evidence backfill: %w", err)
			}
		}
		cursor = ids[len(ids)-1]
	}
	for _, event := range []string{"INSERT", "UPDATE OF metadata_json,latest_observation_id,authority,connection_id,native_id,updated_at"} {
		name := "insert"
		if event != "INSERT" {
			name = "update"
		}
		q := `CREATE TRIGGER work_evidence_metadata_` + name + ` AFTER ` + event + ` ON work_metadata BEGIN
 DELETE FROM work_evidence_index WHERE card_id=NEW.card_id;
 DELETE FROM work_evidence_records WHERE card_id=NEW.card_id;
 INSERT INTO work_evidence_records(card_id,slot,evidence_json) SELECT card_id,slot,evidence_json FROM work_evidence_entries WHERE card_id=NEW.card_id;
 INSERT INTO work_evidence_index(card_id,lookup_key,evidence_id) SELECT card_id,lookup_key,evidence_id FROM work_evidence_keys WHERE card_id=NEW.card_id; END;`
		if _, err = tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `CREATE TRIGGER work_evidence_metadata_delete AFTER DELETE ON work_metadata BEGIN DELETE FROM work_evidence_index WHERE card_id=OLD.card_id; DELETE FROM work_evidence_records WHERE card_id=OLD.card_id; END;`)
	if err != nil {
		return err
	}
	// These projections inherit canonical card ownership and every reference in
	// their payload/key. Install atomic edges after the bounded backfill too.
	sources := []resourceaccess.OwnershipSource{}
	for _, source := range resourceaccess.OwnershipSources {
		if source.Kind == "board" || source.Kind == "work_metadata" || source.Kind == "work_observation" || source.Kind == "work_evidence_record" || source.Kind == "work_evidence_alias" {
			sources = append(sources, source)
		}
	}
	if err = installResourceAccessSourceEdgesBatched(ctx, tx, sources, 32); err != nil {
		return err
	}
	if err = installExternalKeyReferenceEdges(ctx, tx); err != nil {
		return err
	}
	// Main's existing edge/mention triggers maintain the new rows atomically.
	// Register only new epoch sources; preserve all existing identities/indexes.
	// Numeric evidence IDs are internal and need no identity backfill.
	if err = installResourceAccessEpochTriggers(ctx, tx, []string{"work_evidence_records", "work_evidence_index", "resource_access_external_edges"}); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_access_identity_key ON resource_access_identities(kind,anx_resource_atom_key(CAST(ref AS BLOB)),resource_id)`)
	return err
}

// External keys distinguish publication fields from references using the same
// canonical field inventory. Keep this projection indexed and transactional;
// scoped reads never decode a large publisher for each of its aliases.
func installExternalKeyReferenceEdges(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`DROP TABLE IF EXISTS resource_access_external_edges;`,
		`CREATE TABLE IF NOT EXISTS resource_access_external_edges(source_kind TEXT NOT NULL,source_id TEXT NOT NULL,target_key TEXT NOT NULL CHECK(length(target_key)=64),PRIMARY KEY(source_kind,source_id,target_key));`,
		`CREATE INDEX IF NOT EXISTS idx_resource_access_external_target ON resource_access_external_edges(target_key,source_kind,source_id);`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	for _, source := range resourceaccess.OwnershipSources {
		if _, publishes := resourceaccess.ExternalKeyPublications[source.Kind]; !publishes {
			continue
		}
		exists, err := sqliteTableExists(ctx, tx, source.Table)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		columns := []string{}
		for _, col := range source.Columns {
			var n int
			if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info(?) WHERE name=?`, source.Table, col).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				columns = append(columns, col)
			}
		}
		if len(columns) == 0 {
			continue
		}
		insert := func(prefix, from, where string) string {
			return `INSERT INTO resource_access_external_edges(source_kind,source_id,target_key) SELECT '` + source.Kind + `',` + prefix + source.ID + `,anx_resource_atom_key(CAST(j.value AS BLOB)) FROM ` + from + `json_each(` + resourceaccess.ExternalKeyReferenceExpression(source, columns, prefix) + `) j WHERE j.value<>''` + where + ` ON CONFLICT(source_kind,source_id,target_key) DO NOTHING;`
		}
		clear := `DELETE FROM resource_access_external_edges WHERE source_kind='` + source.Kind + `' AND source_id=OLD.` + source.ID + `;`
		for _, q := range []string{
			`DROP TRIGGER IF EXISTS access_external_` + source.Table + `_insert`,
			`DROP TRIGGER IF EXISTS access_external_` + source.Table + `_update`,
			`DROP TRIGGER IF EXISTS access_external_` + source.Table + `_delete`,
			`CREATE TRIGGER access_external_` + source.Table + `_insert AFTER INSERT ON ` + source.Table + ` BEGIN ` + insert("NEW.", "", "") + ` END`,
			`CREATE TRIGGER access_external_` + source.Table + `_update AFTER UPDATE OF ` + strings.Join(append([]string{source.ID}, columns...), ",") + ` ON ` + source.Table + ` BEGIN ` + clear + insert("NEW.", "", "") + ` END`,
			`CREATE TRIGGER access_external_` + source.Table + `_delete AFTER DELETE ON ` + source.Table + ` BEGIN ` + clear + ` END`,
		} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("external ownership %s: %w", source.Table, err)
			}
		}
		var cursor any = ""
		if source.Kind == "work_evidence_record" {
			cursor = int64(0)
		}
		for {
			rows, err := tx.QueryContext(ctx, `SELECT `+source.ID+` FROM `+source.Table+` WHERE `+source.ID+`>? ORDER BY `+source.ID+` LIMIT 32`, cursor)
			if err != nil {
				return err
			}
			ids := []any{}
			for rows.Next() {
				var id any
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				break
			}
			encoded, _ := json.Marshal(ids)
			if _, err = tx.ExecContext(ctx, insert("r.", source.Table+" r, ", " AND r."+source.ID+" IN (SELECT value FROM json_each(?))"), string(encoded)); err != nil {
				return err
			}
			cursor = ids[len(ids)-1]
		}
	}
	return nil
}

// Install only trigger definitions. Existing evidence rows already have their
// aliases. Subsequent key maintenance follows individual changed evidence IDs.
func installEvidenceKeyDeltas(ctx context.Context, tx *sql.Tx) error {
	const records = `DELETE FROM work_evidence_records WHERE card_id=NEW.card_id AND slot NOT IN (SELECT slot FROM work_evidence_entries WHERE card_id=NEW.card_id);
 INSERT INTO work_evidence_records(card_id,slot,evidence_json) SELECT card_id,slot,evidence_json FROM work_evidence_entries WHERE card_id=NEW.card_id
 ON CONFLICT(card_id,slot) DO UPDATE SET evidence_json=excluded.evidence_json WHERE work_evidence_records.evidence_json IS NOT excluded.evidence_json;`
	const addKeys = `INSERT INTO work_evidence_index(card_id,lookup_key,evidence_id)
 SELECT card_id,lookup_key,evidence_id FROM work_evidence_keys WHERE evidence_id=NEW.id
 ON CONFLICT(evidence_id,lookup_key) DO NOTHING;`
	for _, statement := range []string{
		`DROP TRIGGER IF EXISTS work_evidence_metadata_insert`, `DROP TRIGGER IF EXISTS work_evidence_metadata_update`,
		`CREATE TRIGGER work_evidence_metadata_insert AFTER INSERT ON work_metadata BEGIN ` + records + ` END`,
		`CREATE TRIGGER work_evidence_metadata_update AFTER UPDATE OF card_id,metadata_json,latest_observation_id,authority,connection_id,native_id,updated_at ON work_metadata BEGIN
 DELETE FROM work_evidence_records WHERE card_id=OLD.card_id AND OLD.card_id IS NOT NEW.card_id; ` + records + ` END`,
		// Some supported connections run with foreign_keys disabled.
		`CREATE TRIGGER IF NOT EXISTS work_evidence_record_keys_delete AFTER DELETE ON work_evidence_records BEGIN
 DELETE FROM work_evidence_index WHERE evidence_id=OLD.id; END`,
		`CREATE TRIGGER IF NOT EXISTS work_evidence_record_keys_insert AFTER INSERT ON work_evidence_records WHEN json_valid(NEW.evidence_json) BEGIN ` + addKeys + ` END`,
		`CREATE TRIGGER IF NOT EXISTS work_evidence_record_keys_update AFTER UPDATE OF evidence_json ON work_evidence_records WHEN OLD.evidence_json IS NOT NEW.evidence_json AND json_valid(NEW.evidence_json) BEGIN
 DELETE FROM work_evidence_index WHERE evidence_id=NEW.id AND lookup_key NOT IN (SELECT lookup_key FROM work_evidence_keys WHERE evidence_id=NEW.id); ` + addKeys + ` END`,
		// Imported or repaired evidence may be malformed. Do not parse it or
		// retain lookup keys that belonged to its previous valid value.
		`CREATE TRIGGER IF NOT EXISTS work_evidence_record_keys_invalid AFTER UPDATE OF evidence_json ON work_evidence_records WHEN OLD.evidence_json IS NOT NEW.evidence_json AND NOT json_valid(NEW.evidence_json) BEGIN
 DELETE FROM work_evidence_index WHERE evidence_id=NEW.id; END`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("install evidence key deltas: %w", err)
		}
	}
	return nil
}
