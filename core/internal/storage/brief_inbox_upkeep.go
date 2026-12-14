package storage

import (
	"context"
	"database/sql"
)

var briefInboxUpkeepMigration = migration{Version: 179, AfterApply: installBriefInboxUpkeep}

// Index the current inbox proposal in ask order. Either projection may insert
// first when an event is filed, so both insert triggers establish membership.
// Thread updates also cover snooze, unsnooze, resolution and reopening.
func installBriefInboxUpkeep(ctx context.Context, tx *sql.Tx) error {
	const currentProposals = `SELECT s.open_proposal_event_id FROM inbox_thread_state s
		CROSS JOIN inbox_thread_entries en ON en.event_id=s.open_proposal_event_id AND en.thread_id=s.thread_id
		WHERE s.mailbox='inbox' AND s.open_proposal_event_id<>''`
	hasColumn, err := sqliteTableHasColumn(ctx, tx, "brief_asks", "inbox_open")
	if err != nil {
		return err
	}
	if !hasColumn {
		_, err = tx.ExecContext(ctx, `ALTER TABLE brief_asks ADD COLUMN inbox_open INTEGER NOT NULL DEFAULT 0 CHECK (inbox_open IN (0,1))`)
	} else {
		// An upgrade replay can retain the column while rebuilding older projections.
		_, err = tx.ExecContext(ctx, `UPDATE brief_asks SET inbox_open=0 WHERE inbox_open=1 AND ask_id NOT IN (`+currentProposals+`)`)
	}
	if err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE brief_asks SET inbox_open=1 WHERE ask_id IN (` + currentProposals + `) AND inbox_open=0`,
		`CREATE INDEX IF NOT EXISTS idx_brief_asks_inbox_upkeep ON brief_asks(inbox_open,decide_by,created_at,ask_id)
			WHERE inbox_open=1 AND state='open' AND kind IN ('ask','review')`,
		`CREATE TRIGGER IF NOT EXISTS brief_inbox_upkeep_ask_insert AFTER INSERT ON brief_asks WHEN EXISTS (
			SELECT 1 FROM inbox_thread_entries en CROSS JOIN inbox_thread_state s ON s.thread_id=en.thread_id
			WHERE en.event_id=NEW.ask_id AND s.mailbox='inbox' AND s.open_proposal_event_id=NEW.ask_id
		) BEGIN
			UPDATE brief_asks SET inbox_open=1 WHERE ask_id=NEW.ask_id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS brief_inbox_upkeep_thread_insert AFTER INSERT ON inbox_thread_state
			WHEN NEW.mailbox='inbox' AND NEW.open_proposal_event_id<>'' BEGIN
			UPDATE brief_asks SET inbox_open=1 WHERE ask_id=NEW.open_proposal_event_id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS brief_inbox_upkeep_thread_update AFTER UPDATE OF mailbox,open_proposal_event_id ON inbox_thread_state
			WHEN OLD.mailbox<>NEW.mailbox OR OLD.open_proposal_event_id<>NEW.open_proposal_event_id BEGIN
			UPDATE brief_asks SET inbox_open=0 WHERE OLD.mailbox='inbox' AND ask_id=OLD.open_proposal_event_id;
			UPDATE brief_asks SET inbox_open=1 WHERE NEW.mailbox='inbox' AND ask_id=NEW.open_proposal_event_id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS brief_inbox_upkeep_thread_delete AFTER DELETE ON inbox_thread_state
			WHEN OLD.mailbox='inbox' AND OLD.open_proposal_event_id<>'' BEGIN
			UPDATE brief_asks SET inbox_open=0 WHERE ask_id=OLD.open_proposal_event_id;
		END`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
