package storage

import (
	"context"
	"database/sql"
	"fmt"
)

// Version 168: drop what the retired built-in PM product left behind after
// migration 138 archived and removed its product rows. Nothing reads these
// objects any more. Private-owner denial (threads.pm_actor_id and
// idx_access_private_threads) is canonical thread state and stays.
var pmLeftoversMigration = migration{Version: 168, AfterApply: dropPMLeftovers}

var pmLeftoverViews = []string{
	"pm_workspace_card_positions",
	"pm_workspace_ask_positions",
	"pm_workspace_event_positions",
	"pm_card_event_positions",
	"pm_card_ask_positions",
	"pm_card_alias_positions",
	// Optional PM store views over pm_records, created outside the ledger.
	"pm_card_decision_positions",
	"pm_reader_decision_positions",
}

func dropPMLeftovers(ctx context.Context, tx *sql.Tx) error {
	for _, view := range pmLeftoverViews {
		if _, err := tx.ExecContext(ctx, `DROP VIEW IF EXISTS `+view); err != nil {
			return fmt.Errorf("drop PM view %s: %w", view, err)
		}
	}
	// Remaining Decide rows in pm_records contributed 'pm' source edges to the
	// authorization ledger. Delete those edges through the ledger's own
	// triggers so compact and admission state follow, then drop the tables;
	// dropping a table also drops its triggers and indexes.
	edges, err := sqliteTableExists(ctx, tx, "resource_access_edges")
	if err != nil {
		return err
	}
	if edges {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_access_edges WHERE source_kind='pm'`); err != nil {
			return fmt.Errorf("delete PM access edges: %w", err)
		}
	}
	// Only the retired PM overview read this partial index.
	if _, err := tx.ExecContext(ctx, `DROP INDEX IF EXISTS idx_cards_pm_attention`); err != nil {
		return fmt.Errorf("drop PM attention index: %w", err)
	}
	for _, table := range []string{"resource_access_pm_refs", "pm_records", pmArchiveReceiptsTable} {
		if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS `+table); err != nil {
			return fmt.Errorf("drop PM table %s: %w", table, err)
		}
	}
	// Epoch and content-usage triggers named after pm_records went with the
	// table; drop any copy left by a partial legacy install.
	for _, trigger := range []string{
		"access_pm_records_insert", "access_pm_records_update", "access_pm_records_delete",
		"access_epoch_pm_records_insert", "access_epoch_pm_records_update", "access_epoch_pm_records_delete",
		"access_pm_ref_insert", "access_pm_ref_delete", "access_pm_ref_update",
	} {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS `+trigger); err != nil {
			return fmt.Errorf("drop PM trigger %s: %w", trigger, err)
		}
	}
	return nil
}

// installRetiredPMRoutingIndexes is migration 80 without its views and its
// PM-only card attention index (migration 168 drops those from upgraded
// workspaces). The inbox and event indexes stay so existing query plans do not
// change. Legacy fixtures may lack a table: index only those that exist.
func installRetiredPMRoutingIndexes(ctx context.Context, tx *sql.Tx) error {
	for _, family := range []struct{ table, statement string }{
		{"derived_inbox_items", `CREATE INDEX IF NOT EXISTS idx_inbox_pm_recipient ON derived_inbox_items(category,COALESCE(json_extract(data_json,'$.recipient_actor_id'),''),trigger_at,id)`},
		{"events", `CREATE INDEX IF NOT EXISTS idx_events_pm_recent ON events(ts DESC,id DESC)`},
	} {
		exists, err := sqliteTableExists(ctx, tx, family.table)
		if err != nil {
			return err
		}
		if exists {
			if _, err = tx.ExecContext(ctx, family.statement); err != nil {
				return err
			}
		}
	}
	return nil
}
