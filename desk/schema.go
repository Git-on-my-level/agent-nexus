package desk

import "database/sql"

const schema = `
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS desk_migrations(name TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS desk_agents(workspace_id TEXT,agent_id TEXT,token_hash BLOB NOT NULL UNIQUE,PRIMARY KEY(workspace_id,agent_id));
CREATE TABLE IF NOT EXISTS desk_threads(workspace_id TEXT,thread_id TEXT,agent_id TEXT,version INTEGER,turn TEXT,closed_at INTEGER,snoozed_until INTEGER,last_activity_at INTEGER,last BLOB,PRIMARY KEY(workspace_id,thread_id));
CREATE INDEX IF NOT EXISTS mailbox ON desk_threads(workspace_id,closed_at,snoozed_until,last_activity_at DESC,thread_id);
CREATE INDEX IF NOT EXISTS counts ON desk_threads(workspace_id,closed_at,turn,coalesce(snoozed_until,0));
CREATE INDEX IF NOT EXISTS activity ON desk_threads(workspace_id,last_activity_at DESC,thread_id,turn,closed_at,snoozed_until);
CREATE INDEX IF NOT EXISTS by_agent ON desk_threads(workspace_id,agent_id,closed_at,turn);
CREATE TABLE IF NOT EXISTS desk_asks(workspace_id TEXT,thread_id TEXT,agent_id TEXT,key TEXT,hash BLOB,ask BLOB,tell INTEGER,PRIMARY KEY(workspace_id,thread_id),UNIQUE(workspace_id,agent_id,key));
CREATE TABLE IF NOT EXISTS desk_human_requests(workspace_id TEXT,thread_id TEXT,actor_id TEXT,request_key TEXT,hash BLOB NOT NULL,PRIMARY KEY(workspace_id,thread_id,actor_id,request_key));
CREATE TABLE IF NOT EXISTS desk_entries(workspace_id TEXT,thread_id TEXT,seq INTEGER,data BLOB,PRIMARY KEY(workspace_id,thread_id,seq));
CREATE TABLE IF NOT EXISTS desk_answers(workspace_id TEXT,thread_id TEXT,seq INTEGER,data BLOB,PRIMARY KEY(workspace_id,thread_id,seq));
CREATE TABLE IF NOT EXISTS desk_outbox(workspace_id TEXT,id TEXT,thread_id TEXT,data BLOB,PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS desk_deliveries(workspace_id TEXT,id TEXT,agent_id TEXT,status TEXT,next_attempt_at INTEGER,attempts INTEGER,lease_until INTEGER,acknowledged_at INTEGER,PRIMARY KEY(workspace_id,id));
CREATE INDEX IF NOT EXISTS due ON desk_deliveries(status,next_attempt_at);
CREATE INDEX IF NOT EXISTS claim ON desk_deliveries(workspace_id,agent_id,status,next_attempt_at);
CREATE TABLE IF NOT EXISTS desk_dashboards(workspace_id TEXT,slug TEXT,generation INTEGER,valid_until TEXT,observed_at TEXT,report BLOB,PRIMARY KEY(workspace_id,slug));
CREATE TABLE IF NOT EXISTS dashboard_history(workspace TEXT,slug TEXT,generation INTEGER,observed_at TEXT,valid_until TEXT,report BLOB,PRIMARY KEY(workspace,slug,generation));
`

// Keep the original table keys and outbox triggers intact. Old outbox
// rows have one event for each version, in insertion order.
func migrateInbox(tx *sql.Tx) error {
	r, err := tx.Exec("INSERT OR IGNORE INTO desk_migrations VALUES ('two-way-v2.1')")
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = tx.Exec(`
 ALTER TABLE desk_agents ADD COLUMN lenient_intake INTEGER NOT NULL DEFAULT 0;
 ALTER TABLE desk_agents ADD COLUMN last_used_at INTEGER;
 ALTER TABLE desk_agents ADD COLUMN webhook_url TEXT NOT NULL DEFAULT '';
 ALTER TABLE desk_agents ADD COLUMN webhook_failures INTEGER NOT NULL DEFAULT 0;
 ALTER TABLE desk_agents ADD COLUMN webhook_disabled_at INTEGER;
 ALTER TABLE desk_agents ADD COLUMN webhook_last_error TEXT NOT NULL DEFAULT '';
 ALTER TABLE desk_threads ADD COLUMN proposal_revision INTEGER NOT NULL DEFAULT 1;
 ALTER TABLE desk_threads ADD COLUMN follow_up_pickup_due_at INTEGER;
 ALTER TABLE desk_threads ADD COLUMN follow_up_due_at INTEGER;
 ALTER TABLE desk_threads ADD COLUMN follow_up_picked_up_at INTEGER;
 ALTER TABLE desk_threads ADD COLUMN follow_up_version INTEGER NOT NULL DEFAULT 0;
 ALTER TABLE desk_threads ADD COLUMN answer_floor INTEGER NOT NULL DEFAULT 0;
 ALTER TABLE desk_threads ADD COLUMN close_reason TEXT NOT NULL DEFAULT '';
 UPDATE desk_threads AS t SET closed_at=last_activity_at, close_reason='answered',snoozed_until=NULL,turn='needs_agent'
 WHERE closed_at IS NULL AND EXISTS (SELECT 1 FROM desk_answers a WHERE a.workspace_id=t.workspace_id AND a.thread_id=t.thread_id AND json_extract(CAST(a.data AS TEXT),'$.assurance')=3);
 CREATE INDEX pending_followups ON desk_threads(workspace_id,follow_up_due_at,follow_up_pickup_due_at,follow_up_picked_up_at,snoozed_until)
 WHERE closed_at IS NULL AND turn='needs_agent' AND follow_up_due_at IS NOT NULL;
 CREATE TABLE desk_agent_requests(workspace_id TEXT,thread_id TEXT,actor_id TEXT,request_key TEXT,hash BLOB NOT NULL,PRIMARY KEY(workspace_id,thread_id,actor_id,request_key));
 CREATE TABLE desk_lint_bounces(workspace_id TEXT,agent_id TEXT,subject_ref TEXT,created_at INTEGER);
 CREATE INDEX bounce_window ON desk_lint_bounces(workspace_id,agent_id,subject_ref,created_at);
 CREATE INDEX bounce_expiry ON desk_lint_bounces(created_at);
 ALTER TABLE desk_outbox ADD COLUMN seq INTEGER;
 ALTER TABLE desk_outbox ADD COLUMN actor_kind TEXT;
 ALTER TABLE desk_outbox ADD COLUMN agent_id TEXT;
 ALTER TABLE desk_outbox ADD COLUMN kind TEXT;
 ALTER TABLE desk_outbox ADD COLUMN created_at TEXT;
 WITH versions AS MATERIALIZED (SELECT rowid rid,row_number() OVER(PARTITION BY workspace_id,thread_id ORDER BY rowid) v FROM desk_outbox)
 UPDATE desk_outbox AS o SET seq=o.rowid,actor_kind=json_extract(CAST(o.data AS TEXT),'$.entry.actor.kind'),
 agent_id=t.agent_id,kind=json_extract(CAST(o.data AS TEXT),'$.kind'),created_at=json_extract(CAST(o.data AS TEXT),'$.entry.created_at'),
 data=CAST(json_set(CAST(o.data AS TEXT),'$.seq',o.rowid,'$.version',v,'$.proposal_revision',1,'$.created_at',json_extract(CAST(o.data AS TEXT),'$.entry.created_at')) AS BLOB)
 FROM versions,desk_threads t WHERE versions.rid=o.rowid AND t.workspace_id=o.workspace_id AND t.thread_id=o.thread_id;
 CREATE UNIQUE INDEX outbox_seq ON desk_outbox(seq);
 CREATE INDEX agent_cursor ON desk_outbox(workspace_id,agent_id,actor_kind,seq);
 CREATE TABLE desk_sequence(seq INTEGER NOT NULL);
 INSERT INTO desk_sequence SELECT coalesce(max(seq),0) FROM desk_outbox;
 `)
	return err
}

// Rebuild the indexed mailbox projection once for asks that were moved to
// Waiting by an earlier relay, witness or message. Keep the original history.
func migrateTurns(tx *sql.Tx) error {
	r, err := tx.Exec("INSERT OR IGNORE INTO desk_migrations VALUES ('direct-answer-turn')")
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = tx.Exec(`UPDATE desk_threads AS t SET turn='needs_human'
		WHERE turn='needs_agent'
		AND EXISTS (SELECT 1 FROM desk_asks q WHERE q.workspace_id=t.workspace_id
			AND q.thread_id=t.thread_id AND q.tell=0)
		AND NOT EXISTS (SELECT 1 FROM desk_answers a WHERE a.workspace_id=t.workspace_id
			AND a.thread_id=t.thread_id AND json_extract(CAST(a.data AS TEXT),'$.assurance')=?)`, Direct)
	return err
}
