package perfguard

import (
	"context"
	"database/sql"

	"agent-nexus-core/internal/contentusage"
	"agent-nexus-core/internal/resourceaccess"
)

// InstallLegacyPM reconstructs the retained schema of an upgraded workspace.
func InstallLegacyPM(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS pm_records (
 kind TEXT NOT NULL, id TEXT NOT NULL, workspace_id TEXT NOT NULL, actor_id TEXT NOT NULL,
 parent_id TEXT NOT NULL DEFAULT '', revision INTEGER NOT NULL, body BLOB NOT NULL,
 PRIMARY KEY(kind,id));
 CREATE VIEW IF NOT EXISTS pm_card_decision_positions AS SELECT kind,workspace_id,id,json_extract(body,'$.work_ref') AS card_ref,json_extract(body,'$.status') AS status FROM pm_records;
 CREATE VIEW IF NOT EXISTS pm_reader_decision_positions AS SELECT kind,workspace_id,actor_id,id,json_extract(body,'$.status') AS status FROM pm_records;
 CREATE INDEX IF NOT EXISTS pm_records_reader_awaiting ON pm_records(kind,workspace_id,actor_id,json_extract(body,'$.status'),id);
 CREATE INDEX IF NOT EXISTS pm_records_card_awaiting ON pm_records(kind,workspace_id,json_extract(body,'$.work_ref'),json_extract(body,'$.status'),id);
 CREATE INDEX IF NOT EXISTS pm_records_proposal_awaiting ON pm_records(workspace_id,actor_id,json_extract(body,'$.work_ref'),json_extract(body,'$.scope')) WHERE kind='decision' AND json_extract(body,'$.status')='awaiting_answer';
 CREATE INDEX IF NOT EXISTS pm_records_proposal_human ON pm_records(workspace_id,actor_id,json_extract(body,'$.work_ref'),json_extract(body,'$.scope')) WHERE kind='decision' AND json_extract(body,'$.status')='awaiting_answer' AND json_extract(body,'$.origin_kind')='human';
 CREATE INDEX IF NOT EXISTS pm_records_scope ON pm_records(kind,workspace_id,actor_id,parent_id);
 CREATE INDEX IF NOT EXISTS pm_records_page ON pm_records(kind,workspace_id,rtrim(COALESCE(json_extract(body,'$.created_at'),''),'Z'));
 CREATE INDEX IF NOT EXISTS pm_records_owner_page ON pm_records(kind,workspace_id,actor_id,rtrim(COALESCE(json_extract(body,'$.created_at'),''),'Z'));
 CREATE INDEX IF NOT EXISTS pm_records_status ON pm_records(kind,workspace_id,json_extract(body,'$.status'));
 CREATE INDEX IF NOT EXISTS pm_records_legacy_actions ON pm_records(kind,workspace_id,parent_id) WHERE kind='action' AND json_extract(body,'$.created_at') IS NULL;
 CREATE INDEX IF NOT EXISTS pm_records_changes ON pm_records(kind,workspace_id,julianday(json_extract(body,'$.created_at')));
 CREATE INDEX IF NOT EXISTS pm_records_overview_owner ON pm_records(kind,workspace_id,actor_id,json_extract(body,'$.status'));
 CREATE INDEX IF NOT EXISTS pm_records_parent_status ON pm_records(kind,workspace_id,parent_id,json_extract(body,'$.status'));`); err != nil {
		return err
	}
	if err = contentusage.InstallTable(ctx, tx, "pm_records"); err != nil {
		return err
	}
	if err = resourceaccess.InstallPMAccess(ctx, tx, false); err != nil {
		return err
	}
	return tx.Commit()
}
