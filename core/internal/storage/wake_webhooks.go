package storage

import (
	"agent-nexus-core/internal/resourceaccess"
	"context"
	"database/sql"
)

// Version 171: a durable ledger for standing wake webhooks. Each non-ask
// wakeup fans out one row per enabled standing webhook subscription of its
// target; ask answers keep their own ask_deliveries ledger.
// Take the next free number when rebasing; keep it in this one place.
var wakeWebhookDeliveriesMigration = migration{Version: 171, AfterApply: installWakeWebhookDeliveries}

func installWakeWebhookDeliveries(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS agent_wakeup_webhook_deliveries(
			id TEXT PRIMARY KEY,
			wakeup_id TEXT NOT NULL,
			subscription_id TEXT NOT NULL,
			target_actor_id TEXT NOT NULL,
			state TEXT NOT NULL DEFAULT 'pending',
			attempts INTEGER NOT NULL DEFAULT 0,
			next_at TEXT NOT NULL,
			last_at TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			status_code INTEGER NOT NULL DEFAULT 0,
			latency_ms INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			UNIQUE(wakeup_id, subscription_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_agent_wakeup_webhook_deliveries_due ON agent_wakeup_webhook_deliveries(state, next_at, id)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	// The bounded failure reason is scoped like an ask delivery reason
	// (resourceaccess.FilterSources); other columns follow the wakeup.
	return installResourceAccessSourceEdges(ctx, tx, []resourceaccess.OwnershipSource{{Table: "agent_wakeup_webhook_deliveries", Kind: "filter/agent_wakeup_webhook_deliveries", ID: "id", Columns: []string{"reason"}}})
}
