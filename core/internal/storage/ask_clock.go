package storage

import (
	"context"
	"database/sql"
	"time"

	"agent-nexus-core/internal/plans"
)

func installAskClock(ctx context.Context, tx *sql.Tx) error {
	// The upgrade grants each unclocked open ask a fresh horizon. Start with
	// the position index; the deadline ledger gets one primary-key seek per ask.
	deadline := time.Now().UTC().Add(plans.NoPromiseFallback)
	plain := deadline.Format(time.RFC3339Nano)
	fixed := deadline.Format("2006-01-02T15:04:05.000000000Z")
	if _, err := tx.ExecContext(ctx, `UPDATE ask_deadlines SET decide_by=?, normalized=1
		WHERE request_event_id IN (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_open_decide_by
			WHERE state='open' AND decide_by IS NULL AND kind='ask')`, fixed); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE brief_asks SET decide_by=? WHERE state='open' AND decide_by IS NULL AND kind='ask'`, plain); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_brief_asks_lapse ON brief_asks(recipient,answered_at DESC,ask_id)
		WHERE state='withdrawn' AND responder='system'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_brief_asks_expiry ON brief_asks(decide_by,ask_id) WHERE kind='ask' AND state='open' AND decide_by IS NOT NULL`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS brief_asks_insert`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, briefAsksInsertTrigger(`COALESCE(NULLIF(trim(json_extract(NEW.payload_json,'$.payload.kind')),''),'ask')`))
	return err
}
