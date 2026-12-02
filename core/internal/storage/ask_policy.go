package storage

import (
	"context"
	"database/sql"

	"agent-nexus-core/internal/contentusage"
)

func installAskPolicy(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS ask_policy(
 version INTEGER PRIMARY KEY,
 status TEXT NOT NULL CHECK(status IN ('active','proposed','superseded','rejected','withdrawn')),
 rules_json TEXT NOT NULL,
 notes_md TEXT NOT NULL DEFAULT '',
 digest TEXT NOT NULL,
 base_version INTEGER NOT NULL DEFAULT 0,
 change_note TEXT NOT NULL DEFAULT '',
 source_quote TEXT NOT NULL DEFAULT '',
 evidence_json TEXT NOT NULL DEFAULT '[]',
 relaxes INTEGER NOT NULL DEFAULT 0,
 created_by TEXT NOT NULL,
 created_at TEXT NOT NULL,
 decided_by TEXT NOT NULL DEFAULT '',
 decided_at TEXT NOT NULL DEFAULT '',
 decision_ref TEXT NOT NULL DEFAULT '',
 decided_for TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ask_policy_active ON ask_policy(status) WHERE status='active';
CREATE INDEX IF NOT EXISTS idx_ask_policy_details ON ask_policy(version DESC) WHERE rules_json<>'';
CREATE INDEX IF NOT EXISTS idx_ask_policy_proposed ON ask_policy(version DESC) WHERE status='proposed';
CREATE INDEX IF NOT EXISTS idx_ask_policy_proposer ON ask_policy(created_by,version DESC) WHERE status='proposed';
CREATE TABLE IF NOT EXISTS ask_policy_revision(singleton INTEGER PRIMARY KEY CHECK(singleton=1), version INTEGER NOT NULL);
INSERT OR IGNORE INTO ask_policy_revision VALUES(1,0);
CREATE TRIGGER IF NOT EXISTS ask_policy_revision_insert AFTER INSERT ON ask_policy
 BEGIN UPDATE ask_policy_revision SET version=version+1 WHERE singleton=1; END;
CREATE TRIGGER IF NOT EXISTS ask_policy_revision_update AFTER UPDATE ON ask_policy
 BEGIN UPDATE ask_policy_revision SET version=version+1 WHERE singleton=1; END;
CREATE TRIGGER IF NOT EXISTS ask_policy_revision_delete AFTER DELETE ON ask_policy
 BEGIN UPDATE ask_policy_revision SET version=version+1 WHERE singleton=1; END;
CREATE TABLE IF NOT EXISTS ask_lint_findings(
 ask_id TEXT PRIMARY KEY,
 policy_version INTEGER NOT NULL,
 mode TEXT NOT NULL,
 codes TEXT NOT NULL,
 findings_json TEXT NOT NULL,
 created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ask_lint_created ON ask_lint_findings(created_at);
CREATE TABLE IF NOT EXISTS ask_skip_signals(
 ask_id TEXT PRIMARY KEY,
 requester TEXT NOT NULL,
 title_key TEXT NOT NULL,
 topic TEXT NOT NULL,
 subject_ref TEXT NOT NULL,
 reason TEXT NOT NULL,
 skipped_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ask_skip_requester ON ask_skip_signals(requester,skipped_at DESC,ask_id);
CREATE INDEX IF NOT EXISTS idx_ask_skip_title ON ask_skip_signals(requester,title_key,skipped_at DESC);
CREATE INDEX IF NOT EXISTS idx_ask_skip_topic_subject ON ask_skip_signals(topic,subject_ref,skipped_at DESC);
CREATE INDEX IF NOT EXISTS idx_ask_skip_time ON ask_skip_signals(skipped_at);
CREATE TABLE IF NOT EXISTS ruling_matchers(
 ruling_id TEXT PRIMARY KEY,
 predicates_json TEXT NOT NULL,
 regex TEXT NOT NULL DEFAULT '',
 regex_field TEXT NOT NULL DEFAULT 'title',
 effect TEXT NOT NULL DEFAULT 'surface' CHECK(effect IN ('surface','tell','answer')),
 answer TEXT NOT NULL DEFAULT '',
 mode TEXT NOT NULL DEFAULT 'shadow' CHECK(mode IN ('shadow','live')),
 expires_at TEXT NOT NULL,
 preview_json TEXT NOT NULL DEFAULT '{}',
 proposed_by TEXT NOT NULL,
 confirmed_by TEXT NOT NULL DEFAULT '',
 confirmed_at TEXT NOT NULL DEFAULT '',
 active INTEGER NOT NULL DEFAULT 0,
 last_matched_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_ruling_matchers_active ON ruling_matchers(ruling_id) WHERE active=1;
CREATE INDEX IF NOT EXISTS idx_ruling_matchers_expires ON ruling_matchers(expires_at) WHERE active=1 AND expires_at<>'';
CREATE VIEW IF NOT EXISTS ruling_matcher_positions AS SELECT ruling_id FROM ruling_matchers;
CREATE VIEW IF NOT EXISTS ruling_matcher_capacity AS SELECT count(*) AS used FROM ruling_matchers WHERE active=1;
CREATE TRIGGER IF NOT EXISTS ruling_matchers_active_status AFTER UPDATE OF status ON standing_rulings
 WHEN NEW.status<>OLD.status BEGIN
 UPDATE ruling_matchers SET active=(NEW.status='active') WHERE ruling_id=NEW.ruling_id;
 END;
CREATE TABLE IF NOT EXISTS ruling_match_log(
 ask_id TEXT NOT NULL,
 ruling_id TEXT NOT NULL,
 effect_applied TEXT NOT NULL,
 at TEXT NOT NULL,
 PRIMARY KEY(ask_id,ruling_id)
) WITHOUT ROWID;
CREATE TRIGGER IF NOT EXISTS ruling_match_log_last_match AFTER INSERT ON ruling_match_log
 BEGIN UPDATE ruling_matchers SET last_matched_at=NEW.at WHERE ruling_id=NEW.ruling_id AND last_matched_at<NEW.at; END;
CREATE INDEX IF NOT EXISTS idx_ruling_match_time ON ruling_match_log(at);
CREATE INDEX IF NOT EXISTS idx_ruling_match_automatic ON ruling_match_log(at DESC,ask_id) WHERE effect_applied='answer';
CREATE INDEX IF NOT EXISTS idx_ruling_match_recent ON ruling_match_log(ruling_id,at DESC);
CREATE TRIGGER IF NOT EXISTS ruling_matchers_revision_insert AFTER INSERT ON ruling_matchers
 BEGIN UPDATE standing_ruling_revision SET version=version+1 WHERE singleton=1; END;
CREATE TRIGGER IF NOT EXISTS ruling_matchers_revision_update AFTER UPDATE OF predicates_json,regex,regex_field,effect,answer,mode,expires_at,active ON ruling_matchers
 BEGIN UPDATE standing_ruling_revision SET version=version+1 WHERE singleton=1; END;
CREATE TRIGGER IF NOT EXISTS ruling_matchers_revision_delete AFTER DELETE ON ruling_matchers
 BEGIN UPDATE standing_ruling_revision SET version=version+1 WHERE singleton=1; END;
CREATE INDEX IF NOT EXISTS idx_brief_asks_exact_repeat ON brief_asks(requester,recipient,subject_ref,
 (CASE state WHEN 'open' THEN 0 ELSE 1 END),created_at DESC)
 WHERE state IN ('open','answered','rejected') AND kind='ask' AND batch_id='';
CREATE INDEX IF NOT EXISTS idx_brief_asks_requester_recent ON brief_asks(requester,created_at DESC,ask_id);
CREATE INDEX IF NOT EXISTS idx_brief_asks_upkeep_order ON brief_asks(state,decide_by,created_at,ask_id)
 WHERE state='open' AND kind IN ('ask','review');
CREATE INDEX IF NOT EXISTS idx_brief_asks_subject_recent ON brief_asks(subject_ref,created_at DESC,ask_id) WHERE state='open';
`); err != nil {
		return err
	}
	// Approval events are ordinary asks in both the brief and inbox projections.
	if _, err := tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS brief_asks_insert`); err != nil {
		return err
	}
	kind := `COALESCE(NULLIF(trim(json_extract(NEW.payload_json,'$.payload.kind')),''),'ask')`
	if _, err := tx.ExecContext(ctx, briefAsksInsertTrigger(`(CASE WHEN `+kind+`='approval' THEN 'ask' ELSE `+kind+` END)`)); err != nil {
		return err
	}
	for _, table := range []string{"ask_policy", "ask_policy_revision", "ask_lint_findings", "ask_skip_signals", "ruling_matchers", "ruling_match_log"} {
		if err := contentusage.InstallTable(ctx, tx, table); err != nil {
			return err
		}
	}
	return nil
}
