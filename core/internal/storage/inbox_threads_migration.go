package storage

import (
	"context"
	"database/sql"
	"strings"

	contractenums "agent-nexus-contracts-go-client/enums"
)

// Version 169: threaded inbox. inbox_thread_state is a derived, rebuildable
// projection: one row per human/agent conversation. An ask opens a thread
// keyed by its own event id unless it names an existing thread in
// payload.inbox_thread_id; composed threads are keyed by their backing thread.
// inbox_thread_entries is the bounded timeline index (event id -> thread).
// Triggers keep both atomic with ask filing and every resolution writer
// (respond, batch, default-at-deadline, withdrawal, retirement and its undo),
// so no request path can leave the projection behind its canonical events.
// Take the next free number when rebasing; keep it in this one place.
var inboxThreadsMigration = migration{Version: 169, AfterApply: installInboxThreads}

// Version 174: the unprioritized inbox segment orders by the same
// rtrim(last_activity_at,'Z') key as proposed rulings. The expression index
// keeps that page a bounded seek. Take the next free number when rebasing;
// keep it in this one place.
var inboxThreadChronoMigration = migration{Version: 174, Statements: []string{
	`CREATE INDEX IF NOT EXISTS idx_inbox_thread_state_mailbox_chrono ON inbox_thread_state(mailbox, decide_by, priority, rtrim(last_activity_at,'Z') DESC, thread_id ASC)`,
}}

// inboxAskThreadSQL continues a thread only when it already exists, so a
// forged payload field can never create or adopt an arbitrary thread id.
const inboxAskThreadSQL = `COALESCE((SELECT s.thread_id FROM inbox_thread_state s WHERE s.thread_id=NULLIF(trim(COALESCE(json_extract(NEW.payload_json,'$.payload.inbox_thread_id'),'')),'')),NEW.id)`

// inboxPrioritySQL keeps priority to p0..p3 or empty so every undated inbox
// page segment is one equality range on idx_inbox_thread_state_mailbox.
func inboxPrioritySQL(expr string) string {
	return `CASE WHEN lower(trim(COALESCE(` + expr + `,''))) IN ('` + strings.Join(contractenums.PriorityValues, "','") + `') THEN lower(trim(` + expr + `)) ELSE '' END`
}

const inboxAskKindSQL = `COALESCE(NULLIF(trim(json_extract(NEW.payload_json,'$.payload.kind')),''),'ask')`

const inboxAskItemSQL = `'inbox:'||` + inboxAskKindSQL + `||':'||COALESCE(NEW.thread_id,'')||':'||COALESCE(NULLIF(trim(json_extract(NEW.payload_json,'$.payload.request_id')),''),NEW.id)||':'||NEW.id`

const inboxAskRequesterSQL = `COALESCE(NULLIF(trim(json_extract(NEW.payload_json,'$.payload.requester_actor_id')),''),NEW.actor_id,'')`

func installInboxThreads(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"events", "human_attention_request_resolutions"} {
		exists, err := sqliteTableExists(ctx, tx, table)
		if err != nil || !exists {
			return err
		}
	}
	title := `substr(COALESCE(json_extract(NEW.payload_json,'$.payload.title'),''),1,200)`
	statements := []string{
		`CREATE TABLE IF NOT EXISTS workspace_inbox_settings(
			singleton_id INTEGER PRIMARY KEY CHECK (singleton_id = 1),
			default_recipient_actor_id TEXT NOT NULL DEFAULT '',
			updated_by TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS inbox_thread_state(
			thread_id TEXT PRIMARY KEY,
			mailbox TEXT NOT NULL CHECK (mailbox IN ('inbox','waiting','snoozed','done')),
			turn TEXT NOT NULL CHECK (turn IN ('needs_human','waiting_on_agent','none')),
			subject TEXT NOT NULL,
			subject_ref TEXT NOT NULL DEFAULT '',
			spawned_from_thread_id TEXT NOT NULL DEFAULT '',
			owner_agent_actor_id TEXT NOT NULL DEFAULT '',
			participants_json TEXT NOT NULL DEFAULT '[]',
			priority TEXT NOT NULL DEFAULT '',
			decide_by TEXT NOT NULL DEFAULT '',
			snoozed_until TEXT NOT NULL DEFAULT '',
			resolved_at TEXT NOT NULL DEFAULT '',
			resolved_by TEXT NOT NULL DEFAULT '',
			unread_for_human INTEGER NOT NULL DEFAULT 1,
			turn_count INTEGER NOT NULL DEFAULT 1,
			open_proposal_event_id TEXT NOT NULL DEFAULT '',
			open_inbox_item_id TEXT NOT NULL DEFAULT '',
			last_activity_at TEXT NOT NULL,
			last_actor_id TEXT NOT NULL,
			last_preview TEXT NOT NULL DEFAULT '',
			summary_text TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			anchor_event_id TEXT NOT NULL DEFAULT '',
			anchor_thread_id TEXT NOT NULL DEFAULT '',
			recipient_actor_id TEXT NOT NULL DEFAULT '',
			latest_proposal_event_id TEXT NOT NULL DEFAULT '')`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_thread_state_mailbox ON inbox_thread_state(mailbox, decide_by, priority, last_activity_at DESC, thread_id ASC)`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_thread_state_subject ON inbox_thread_state(subject_ref, last_activity_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_thread_state_snooze ON inbox_thread_state(mailbox, snoozed_until)`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_thread_state_parent ON inbox_thread_state(spawned_from_thread_id)`,
		// Recency pages for waiting, snoozed and done, and capped counts.
		`CREATE INDEX IF NOT EXISTS idx_inbox_thread_state_recent ON inbox_thread_state(mailbox, last_activity_at DESC, thread_id ASC)`,
		`CREATE TABLE IF NOT EXISTS inbox_thread_entries(
			event_id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			ts TEXT NOT NULL,
			kind TEXT NOT NULL CHECK (kind IN ('message','proposal','decision','system')),
			inbox_item_id TEXT NOT NULL DEFAULT '')`,
		`CREATE INDEX IF NOT EXISTS idx_inbox_thread_entries_thread ON inbox_thread_entries(thread_id, ts DESC, event_id DESC)`,
		`DROP TRIGGER IF EXISTS inbox_thread_ask_insert`,
		`CREATE TRIGGER inbox_thread_ask_insert AFTER INSERT ON events WHEN NEW.type='human_attention_requested' BEGIN
 INSERT INTO inbox_thread_entries(event_id,thread_id,ts,kind,inbox_item_id)
 VALUES(NEW.id,` + inboxAskThreadSQL + `,NEW.ts,'proposal',` + inboxAskItemSQL + `) ON CONFLICT DO NOTHING;
 INSERT INTO inbox_thread_state(thread_id,mailbox,turn,subject,subject_ref,owner_agent_actor_id,participants_json,priority,decide_by,
  unread_for_human,turn_count,open_proposal_event_id,open_inbox_item_id,latest_proposal_event_id,last_activity_at,last_actor_id,last_preview,
  created_at,anchor_event_id,anchor_thread_id,recipient_actor_id)
 SELECT en.thread_id,'inbox','needs_human',` + title + `,
  COALESCE(trim(json_extract(NEW.payload_json,'$.payload.subject_ref')),''),` + inboxAskRequesterSQL + `,json_array(` + inboxAskRequesterSQL + `),
  ` + inboxPrioritySQL(`json_extract(NEW.payload_json,'$.payload.priority')`) + `,
  COALESCE(anx_resolve_when(json_extract(NEW.payload_json,'$.payload.by'),NEW.ts),''),
  1,1,NEW.id,en.inbox_item_id,NEW.id,NEW.ts,COALESCE(NEW.actor_id,''),substr(` + title + `,1,280),
  NEW.ts,NEW.id,COALESCE(NEW.thread_id,''),COALESCE(trim(json_extract(NEW.payload_json,'$.payload.recipient_actor_id')),'')
 FROM inbox_thread_entries en WHERE en.event_id=NEW.id
 ON CONFLICT(thread_id) DO UPDATE SET mailbox='inbox',turn='needs_human',unread_for_human=1,turn_count=turn_count+1,
  open_proposal_event_id=excluded.open_proposal_event_id,open_inbox_item_id=excluded.open_inbox_item_id,
  latest_proposal_event_id=excluded.latest_proposal_event_id,priority=excluded.priority,decide_by=excluded.decide_by,
  snoozed_until='',resolved_at='',resolved_by='',last_activity_at=excluded.last_activity_at,last_actor_id=excluded.last_actor_id,
  last_preview=excluded.last_preview,
  owner_agent_actor_id=CASE WHEN inbox_thread_state.owner_agent_actor_id='' THEN excluded.owner_agent_actor_id ELSE inbox_thread_state.owner_agent_actor_id END,
  participants_json=CASE WHEN excluded.owner_agent_actor_id='' OR EXISTS(SELECT 1 FROM json_each(inbox_thread_state.participants_json) p WHERE p.value=excluded.owner_agent_actor_id)
   THEN inbox_thread_state.participants_json ELSE json_insert(inbox_thread_state.participants_json,'$[#]',excluded.owner_agent_actor_id) END;
 END`,
		`DROP TRIGGER IF EXISTS inbox_thread_resolution_insert`,
		`CREATE TRIGGER inbox_thread_resolution_insert AFTER INSERT ON human_attention_request_resolutions BEGIN
 INSERT INTO inbox_thread_entries(event_id,thread_id,ts,kind)
 SELECT NEW.resolution_event_id,en.thread_id,NEW.created_at,CASE NEW.resolution_type WHEN 'answered' THEN 'decision' ELSE 'system' END
 FROM inbox_thread_entries en WHERE en.event_id=NEW.request_event_id ON CONFLICT DO NOTHING;
 UPDATE inbox_thread_state SET
  mailbox=CASE NEW.resolution_type WHEN 'answered' THEN 'waiting' ELSE 'done' END,
  turn=CASE NEW.resolution_type WHEN 'answered' THEN 'waiting_on_agent' ELSE 'none' END,
  open_proposal_event_id='',open_inbox_item_id='',unread_for_human=0,snoozed_until='',turn_count=turn_count+1,
  resolved_at=CASE NEW.resolution_type WHEN 'answered' THEN resolved_at ELSE NEW.created_at END,
  resolved_by=CASE NEW.resolution_type WHEN 'answered' THEN resolved_by ELSE NEW.actor_id END,
  last_activity_at=NEW.created_at,last_actor_id=NEW.actor_id,
  last_preview=CASE NEW.resolution_type WHEN 'answered' THEN COALESCE((SELECT substr(json_extract(r.payload_json,'$.payload.response_text'),1,280) FROM events r WHERE r.id=NEW.resolution_event_id),'Answered') ELSE 'Withdrawn' END
 WHERE thread_id=(SELECT en.thread_id FROM inbox_thread_entries en WHERE en.event_id=NEW.request_event_id) AND open_proposal_event_id=NEW.request_event_id;
 END`,
		// Undoing a retirement deletes its resolution; the thread's latest
		// proposal is open again and the human owns the turn.
		`DROP TRIGGER IF EXISTS inbox_thread_resolution_delete`,
		`CREATE TRIGGER inbox_thread_resolution_delete AFTER DELETE ON human_attention_request_resolutions BEGIN
 UPDATE inbox_thread_state SET mailbox='inbox',turn='needs_human',unread_for_human=1,resolved_at='',resolved_by='',
  open_proposal_event_id=OLD.request_event_id,
  open_inbox_item_id=COALESCE((SELECT en.inbox_item_id FROM inbox_thread_entries en WHERE en.event_id=OLD.request_event_id),'')
 WHERE thread_id=(SELECT en.thread_id FROM inbox_thread_entries en WHERE en.event_id=OLD.request_event_id) AND latest_proposal_event_id=OLD.request_event_id;
 END`,
	}
	for _, q := range statements {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return backfillInboxThreads(ctx, tx)
}

// backfillInboxThreads gives every existing ask its own thread once, from the
// brief_asks projection (one row per ask) and its resolution. Open asks need
// the human; answers from the last three days wait on the agent unless their
// recorded answer_disposition (migration 172) is done; older answers and
// withdrawals are done. One statement per table, so a rebuild is deterministic.
func backfillInboxThreads(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "brief_asks")
	if err != nil || !exists {
		return err
	}
	// Before migration 172 every answer has the legacy empty disposition.
	disposition := `''`
	if has, err := sqliteTableHasColumn(ctx, tx, "human_attention_request_resolutions", "answer_disposition"); err != nil {
		return err
	} else if has {
		disposition = `r.answer_disposition`
	}
	waiting := `(r.resolution_type='answered' AND ` + disposition + `<>'done' AND r.created_at>=strftime('%Y-%m-%dT%H:%M:%fZ','now','-3 days'))`
	for _, q := range []string{
		`INSERT OR IGNORE INTO inbox_thread_entries(event_id,thread_id,ts,kind,inbox_item_id)
		 SELECT a.ask_id,a.ask_id,a.created_at,'proposal',a.inbox_item_id FROM brief_asks a`,
		`INSERT OR IGNORE INTO inbox_thread_entries(event_id,thread_id,ts,kind)
		 SELECT r.resolution_event_id,r.request_event_id,r.created_at,CASE r.resolution_type WHEN 'answered' THEN 'decision' ELSE 'system' END
		 FROM human_attention_request_resolutions r JOIN brief_asks a ON a.ask_id=r.request_event_id`,
		`INSERT OR IGNORE INTO inbox_thread_state(thread_id,mailbox,turn,subject,subject_ref,owner_agent_actor_id,participants_json,priority,decide_by,
		  resolved_at,resolved_by,unread_for_human,turn_count,open_proposal_event_id,open_inbox_item_id,latest_proposal_event_id,
		  last_activity_at,last_actor_id,last_preview,created_at,anchor_event_id,anchor_thread_id,recipient_actor_id)
		 SELECT a.ask_id,
		  CASE WHEN r.request_event_id IS NULL THEN 'inbox' WHEN ` + waiting + ` THEN 'waiting' ELSE 'done' END,
		  CASE WHEN r.request_event_id IS NULL THEN 'needs_human' WHEN ` + waiting + ` THEN 'waiting_on_agent' ELSE 'none' END,
		  substr(a.title,1,200),a.subject_ref,a.requester,json_array(a.requester),` + inboxPrioritySQL("a.priority") + `,COALESCE(a.decide_by,''),
		  CASE WHEN r.request_event_id IS NULL OR ` + waiting + ` THEN '' ELSE r.created_at END,
		  CASE WHEN r.request_event_id IS NULL OR ` + waiting + ` THEN '' ELSE r.actor_id END,
		  CASE WHEN r.request_event_id IS NULL THEN 1 ELSE 0 END,
		  CASE WHEN r.request_event_id IS NULL THEN 1 ELSE 2 END,
		  CASE WHEN r.request_event_id IS NULL THEN a.ask_id ELSE '' END,
		  CASE WHEN r.request_event_id IS NULL THEN a.inbox_item_id ELSE '' END,
		  a.ask_id,COALESCE(r.created_at,a.created_at),COALESCE(r.actor_id,e.actor_id,a.requester),substr(a.title,1,280),
		  a.created_at,a.ask_id,COALESCE(e.thread_id,''),a.recipient
		 FROM brief_asks a JOIN events e ON e.id=a.ask_id
		 LEFT JOIN human_attention_request_resolutions r ON r.request_event_id=a.ask_id`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
