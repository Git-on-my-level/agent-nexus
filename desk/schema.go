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
`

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
