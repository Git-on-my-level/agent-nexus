package storage

import (
	"context"
	"database/sql"
)

// Version 172: delivery-aware Waiting. An answer records how it reaches its
// requester so the inbox thread can close itself when nobody will pick it up:
//
//	''               legacy or direct SQL writer; the resolution trigger keeps
//	                 the thread waiting on the agent
//	'waiting'        the requester is wake-online and replies on the thread
//	'waiting_pickup' a delivery subscriber (await, bridge, webhook or an
//	                 await/resume ask) still has to pick the answer up
//	'done'           no live wake target and no pickup: the thread is done
//
// Take the next free number when rebasing; keep it in this one place.
var inboxWaitingDispositionMigration = migration{Version: 172, AfterApply: installInboxWaitingDisposition}

func installInboxWaitingDisposition(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "human_attention_request_resolutions")
	if err != nil || !exists {
		return err
	}
	has, err := sqliteTableHasColumn(ctx, tx, "human_attention_request_resolutions", "answer_disposition")
	if err != nil || has {
		return err
	}
	_, err = tx.ExecContext(ctx, `ALTER TABLE human_attention_request_resolutions ADD COLUMN answer_disposition TEXT NOT NULL DEFAULT ''`)
	return err
}
