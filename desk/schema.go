package desk

const schema = `
PRAGMA journal_mode=WAL;
PRAGMA busy_timeout=5000;
CREATE TABLE IF NOT EXISTS desk_agents(workspace_id TEXT,agent_id TEXT,token_hash BLOB NOT NULL UNIQUE,PRIMARY KEY(workspace_id,agent_id));
CREATE TABLE IF NOT EXISTS desk_threads(workspace_id TEXT,thread_id TEXT,agent_id TEXT,version INTEGER,turn TEXT,closed_at INTEGER,snoozed_until INTEGER,last_activity_at INTEGER,last BLOB,PRIMARY KEY(workspace_id,thread_id));
CREATE INDEX IF NOT EXISTS mailbox ON desk_threads(workspace_id,closed_at,snoozed_until,last_activity_at DESC,thread_id);
CREATE INDEX IF NOT EXISTS counts ON desk_threads(workspace_id,closed_at,turn,coalesce(snoozed_until,0));
CREATE INDEX IF NOT EXISTS activity ON desk_threads(workspace_id,last_activity_at DESC,thread_id,turn,closed_at,snoozed_until);
CREATE INDEX IF NOT EXISTS by_agent ON desk_threads(workspace_id,agent_id,closed_at,turn);
CREATE TABLE IF NOT EXISTS desk_asks(workspace_id TEXT,thread_id TEXT,agent_id TEXT,key TEXT,hash BLOB,ask BLOB,tell INTEGER,PRIMARY KEY(workspace_id,thread_id),UNIQUE(workspace_id,agent_id,key));
CREATE TABLE IF NOT EXISTS desk_entries(workspace_id TEXT,thread_id TEXT,seq INTEGER,data BLOB,PRIMARY KEY(workspace_id,thread_id,seq));
CREATE TABLE IF NOT EXISTS desk_answers(workspace_id TEXT,thread_id TEXT,seq INTEGER,data BLOB,PRIMARY KEY(workspace_id,thread_id,seq));
CREATE TABLE IF NOT EXISTS desk_outbox(workspace_id TEXT,id TEXT,thread_id TEXT,data BLOB,PRIMARY KEY(workspace_id,id));
CREATE TABLE IF NOT EXISTS desk_deliveries(workspace_id TEXT,id TEXT,agent_id TEXT,status TEXT,next_attempt_at INTEGER,attempts INTEGER,lease_until INTEGER,acknowledged_at INTEGER,PRIMARY KEY(workspace_id,id));
CREATE INDEX IF NOT EXISTS due ON desk_deliveries(status,next_attempt_at);
CREATE INDEX IF NOT EXISTS claim ON desk_deliveries(workspace_id,agent_id,status,next_attempt_at);
CREATE TABLE IF NOT EXISTS desk_dashboards(workspace_id TEXT,slug TEXT,generation INTEGER,valid_until TEXT,observed_at TEXT,report BLOB,PRIMARY KEY(workspace_id,slug));
`
