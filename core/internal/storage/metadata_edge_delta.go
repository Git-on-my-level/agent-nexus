package storage

import (
	"agent-nexus-core/internal/resourceaccess"
	"context"
	"database/sql"
)

// Reconcile the union of both JSON columns. Existing atoms never enter the
// cascading BEFORE INSERT program. For deletions compare stored spellings,
// including long atoms externalized by the insert trigger.
func installMetadataEdgeDelta(ctx context.Context, tx *sql.Tx) error {
	const source = "source_kind='work_metadata'"
	proposed := "SELECT value AS atom FROM json_each(" + resourceaccess.ReferenceSQLAtoms("NEW.metadata_json", true) + ") WHERE value<>'' UNION SELECT value FROM json_each(" + resourceaccess.ReferenceSQLAtoms("NEW.refresh_json", true) + ") WHERE value<>''"
	stored := "CASE WHEN " + resourceaccess.LongInlineAtomSQL("atom", "0") + " THEN " + resourceaccess.LongAtomSentinelSQL("atom") + " ELSE atom END"
	if _, err := tx.ExecContext(ctx, "DROP TRIGGER IF EXISTS access_work_metadata_update"); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `CREATE TRIGGER access_work_metadata_update AFTER UPDATE OF card_id,metadata_json,refresh_json ON work_metadata
 WHEN OLD.card_id IS NOT NEW.card_id OR OLD.metadata_json IS NOT NEW.metadata_json OR OLD.refresh_json IS NOT NEW.refresh_json BEGIN
 DELETE FROM resource_access_edges WHERE `+source+` AND source_id=OLD.card_id AND OLD.card_id IS NOT NEW.card_id;
 INSERT INTO resource_access_edges(source_kind,source_id,target_ref)
 SELECT 'work_metadata',NEW.card_id,atom FROM (`+proposed+`) p
 WHERE NOT EXISTS(SELECT 1 FROM resource_access_edges e WHERE `+source+` AND e.source_id=NEW.card_id
 AND e.target_ref=(`+stored+`) AND (e.ref_external=1 OR e.target_ref=p.atom))
 ON CONFLICT(source_kind,source_id,target_ref) DO NOTHING;
 DELETE FROM resource_access_edges WHERE `+source+` AND source_id=NEW.card_id AND target_ref NOT IN
 (SELECT `+stored+` FROM (`+proposed+`)); END`)
	return err
}
