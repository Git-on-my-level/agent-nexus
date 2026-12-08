package storage

import (
	"context"
	"database/sql"
	"fmt"

	"agent-nexus-core/internal/storagecodec"
)

// recentMigrations continue the migrations list; migrations.go is at its size
// cap, so new versions are appended here in order.
var recentMigrations = append([]migration{
	// Indexed derived positions keep background polls independent of history.
	{Version: 120, AfterApply: installIdleMaintenancePositions},
	{Version: 121, AfterApply: installWorkTracking},
	{Version: 122, Statements: []string{
		`CREATE INDEX IF NOT EXISTS idx_events_card_done ON events(json_extract(payload_json,'$.payload.card_id'),anx_timestamp_key(ts) DESC,id DESC) WHERE type='card_moved' AND json_extract(payload_json,'$.payload.column_key')='done' AND COALESCE(json_extract(payload_json,'$.payload.from_column_key'),'')<>'done' AND COALESCE(trashed_at,'')=''`,
		`CREATE VIEW IF NOT EXISTS work_done_event_positions AS SELECT id,ts,json_extract(payload_json,'$.payload.card_id') AS card_id FROM events INDEXED BY idx_events_card_done WHERE type='card_moved' AND json_extract(payload_json,'$.payload.column_key')='done' AND COALESCE(json_extract(payload_json,'$.payload.from_column_key'),'')<>'done' AND COALESCE(trashed_at,'')=''`,
	}},
	{Version: 123, AfterApply: installAskPresentationHeads},
	{Version: 124, AfterApply: installAskRetirementDeliveryPolicy},
	// Watch trends bound each record family's read through identity/time
	// positions; canonical hydrated rows keep their own authorization.
	{Version: 125, AfterApply: installWatchTrendPositions},
	{Version: 126, AfterApply: installInitiativeBoardAuthority},
	// The work tree stores parentage and the Unsorted tray (see work_tree.go).
	{Version: 127, AfterApply: installWorkTree},
	// Watch's latest-note excerpt read a field notes never set.
	{Version: 128, AfterApply: repairBriefNoteExcerpts},
	// Core's own reminders have only a summary, and showed as blank notes.
	{Version: 129, AfterApply: repairBriefNoteExcerpts},
	{Version: 130, ApplyChunk: cardRevisionContentMigrationChunk, Verify: verifyCardRevisionContentMigration},
	// The document list counts each page document's comments and reads its
	// latest one by the trimmed thread key. Index that exact expression so the
	// aggregate seeks the page's threads instead of scanning every message.
	// Index only: stored thread_id values (NULL, padded) are left as written.
	{Version: 131, Statements: []string{
		`CREATE INDEX IF NOT EXISTS idx_events_message_thread_key ON events(trim(COALESCE(thread_id,'')),ts DESC,id DESC) WHERE type='message_posted';`,
	}},
	// Host sponsorship: the human who approved or issued a host's enrollment.
	// Trends admission treats that host's agents as acting for the sponsor.
	{Version: 132, AfterApply: installHostSponsors},
	{Version: 133, AfterApply: installHostPersonaArchive}, // host_personas.go
	// Legacy passkey holders predate the explicit principal kind and were
	// humans only through resourceaccess.HumanPrincipalSQL's passkey fallback.
	// Record the kind they already had, so active humans are exactly the rows
	// of idx_agents_active_humans and counting them never walks agents or
	// credentials. Every current writer sets the kind explicitly.
	{Version: 134, Statements: []string{
		`UPDATE agents SET metadata_json=json_set(COALESCE(NULLIF(metadata_json,''),'{}'),'$.principal_kind','human') WHERE NULLIF(json_extract(metadata_json,'$.principal_kind'),'') IS NULL AND EXISTS(SELECT 1 FROM passkey_credentials pc WHERE pc.agent_id=agents.id)`,
		`CREATE INDEX IF NOT EXISTS idx_agents_active_humans ON agents(actor_id) WHERE revoked_at IS NULL AND json_extract(metadata_json,'$.principal_kind')='human'`,
	}},
	// Watch trends count series read per-day totals (watch_trend_days.go)
	// instead of going unknown once a family's capped page fills. Rebuilding
	// positions adds run_failed and installs the day counts.
	{Version: 135, AfterApply: installWatchTrendPositions},
	{Version: 136, AfterApply: installWatcherHealth},
	// The brief admits open initiatives from open top-level cards, so busy
	// children can no longer crowd them out of Watch (brief_admission.go).
	// Index only: no stored row changes.
	{Version: 137, Statements: []string{
		`CREATE INDEX IF NOT EXISTS idx_cards_open_roots ON cards(id) WHERE parent_card_id IS NULL AND needs_home=0 AND trashed_at IS NULL AND archived_at IS NULL AND column_key NOT IN ('done','cancelled')`,
		// A not-started card with active children reads as in progress
		// (workEffectivePhaseSQL); this index answers "any active child" in one seek.
		`CREATE INDEX IF NOT EXISTS idx_cards_active_children ON cards(parent_card_id) WHERE parent_card_id IS NOT NULL AND trashed_at IS NULL AND archived_at IS NULL AND column_key IN ('in_progress','review','blocked')`,
	}},
	// The built-in PM product is retired. Archive its durable rows first, then
	// remove product kinds and tables. Decide decisions/actions stay in
	// pm_records. Archive configuration is required whenever product data
	// exists; the migration fails closed rather than dropping without a copy.
	{Version: 138, AfterApply: migrateRemoveBuiltinPM},
	// Auth audit rows are auth-admin-only at the repository read. Their metadata
	// no longer contributes filter-source access edges; drop the old triggers
	// and let a bounded maintenance job remove existing edges.
	{Version: 139, AfterApply: installAuthAuditAccessCleanup},
	// Card revision artifacts keep every raw reference edge at write time but
	// store only reference atoms afterwards; prose bodies no longer inflate
	// content_refs_json. Installs triggers and a bounded backfill cursor.
	{Version: 142, AfterApply: installCardManifestPruning},
	// Drop indexes whose leading columns and ordering are already served by a
	// wider index, or that no query reads. Fresh databases no longer create
	// them; this removes them from upgraded workspaces.
	//   idx_events_thread_ts          -> idx_events_thread_ts_id (thread_id, ts DESC, id DESC)
	//   idx_events_overview_answers   -> idx_events_type_ts_id (type, ts DESC, id DESC)
	//   idx_auth_audit_events_occurred_at -> idx_auth_audit_events_event_type
	//     (event_type, occurred_at DESC, id DESC) for the only occurred_at
	//     ordering query (migration 132's sponsor backfill); runtime audit
	//     listing orders by occurred_at_sort_key.
	//   idx_auth_audit_events_invite_id -> no query filters by invite_id.
	{Version: 147, Statements: []string{
		`DROP INDEX IF EXISTS idx_events_thread_ts;`,
		`DROP INDEX IF EXISTS idx_events_overview_answers;`,
		`DROP INDEX IF EXISTS idx_auth_audit_events_occurred_at;`,
		`DROP INDEX IF EXISTS idx_auth_audit_events_invite_id;`,
	}},
	// Outcome facts for Watch and Decide: authored versus automatic notes,
	// fyi notes and standing rulings. One backfill statement over brief_notes.
	{Version: 148, AfterApply: installOutcomeFacts},
	{Version: 149, AfterApply: installAgentHandoffColumns},
	// Complete the compact-access contraction (SCA-774). The legacy exact-edge
	// ledger and the admission compact-atom mirror are verified equivalent to
	// the compact ledger in both directions, then dropped. A mismatch aborts the
	// upgrade instead of repairing or guessing.
	{Version: 150, ApplyChunk: retireLegacyAccessLedgerChunk, BetweenChunks: checkpointMigrationWAL, Verify: verifyRetiredAccessLedger},
	{Version: 151, AfterApply: installOperatingRulings},
	{Version: 152, Statements: []string{
		`CREATE INDEX IF NOT EXISTS idx_standing_rulings_proposed_utc ON standing_rulings(rtrim(created_at,'Z') DESC,ruling_id) WHERE status='proposed' AND ruling_id IS NOT NULL`,
		`DROP INDEX IF EXISTS idx_standing_rulings_proposed`,
	}},
	{Version: 153, AfterApply: installOperatingRulingUsageTracking, Statements: []string{
		`INSERT OR IGNORE INTO standing_ruling_names(name,ruling_id) SELECT id,id FROM standing_rulings WHERE ruling_id IS NULL`,
		`CREATE TRIGGER IF NOT EXISTS standing_ruling_reserve_legacy_name AFTER INSERT ON standing_rulings WHEN NEW.ruling_id IS NULL
		 BEGIN INSERT INTO standing_ruling_names(name,ruling_id) VALUES(NEW.id,NEW.id); END`,
	}},
	// Agent-recorded confirmations and proposal withdrawal: the decision an
	// agent cites, an archive of every withdrawn proposal, a guard that sees
	// rows hidden from the caller, and a projection revision bump on delete.
	{Version: 154, AfterApply: installOperatingRulingDecisionRefs, Statements: []string{
		`CREATE TABLE IF NOT EXISTS standing_ruling_withdrawals(ruling_id TEXT NOT NULL, withdrawn_by TEXT NOT NULL, withdrawn_at TEXT NOT NULL, record_json TEXT NOT NULL, PRIMARY KEY(ruling_id, withdrawn_at))`,
		`CREATE TRIGGER IF NOT EXISTS standing_ruling_delete_revision AFTER DELETE ON standing_rulings WHEN OLD.ruling_id IS NOT NULL
		 BEGIN UPDATE standing_ruling_revision SET version=version+1 WHERE singleton=1; END`,
		// Only a proposal marked for withdrawal is deleted, and only when no
		// other row, visible to the caller or not, still refers to it.
		`CREATE TRIGGER IF NOT EXISTS standing_ruling_delete_guard BEFORE DELETE ON standing_rulings WHEN OLD.ruling_id IS NOT NULL AND (OLD.status<>'withdrawing' OR EXISTS (
		  SELECT 1 FROM standing_rulings s WHERE s.ruling_id IS NOT NULL AND s.status<>'withdrawing'
		  AND (s.superseded_by=OLD.ruling_id OR s.superseded_by_hint=OLD.ruling_id
		   OR EXISTS (SELECT 1 FROM json_each(s.relations_json) rel WHERE json_extract(rel.value,'$.ruling_id')=OLD.ruling_id))))
		 BEGIN SELECT RAISE(ABORT, 'standing ruling still referenced'); END`,
	}},
	// Decide permalinks look an ask up by its inbox id. That column is not the
	// primary key, so the lookup needs its own index. Open-ask pages seek the
	// existing recipient+state index and sort that reader's rows.
	{Version: 155, Statements: []string{
		`CREATE INDEX IF NOT EXISTS idx_brief_asks_inbox_item ON brief_asks(inbox_item_id)`,
	}},
	// Long authorization atoms are stored once and referenced by a fixed-size
	// sentinel. Existing long edges are rewritten in bounded batches.
	{Version: 156, ApplyChunk: externalizeLongAccessAtomsChunk, Verify: verifyExternalizedAccessAtoms},
	// Board list column counts are maintained on card writes. Due dates, done
	// resolutions, and parent threads are read only from the rows that have them.
	{Version: 157, Statements: []string{
		`CREATE INDEX IF NOT EXISTS idx_cards_board_done ON cards(board_id, resolution) WHERE archived_at IS NULL AND trashed_at IS NULL AND column_key = 'done'`,
		`CREATE INDEX IF NOT EXISTS idx_cards_board_due ON cards(board_id, column_key, due_at, resolution) WHERE archived_at IS NULL AND trashed_at IS NULL AND due_at IS NOT NULL AND due_at <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_cards_board_parent ON cards(board_id, parent_thread_id) WHERE archived_at IS NULL AND trashed_at IS NULL AND parent_thread_id IS NOT NULL AND parent_thread_id <> ''`,
		// Views keep the read SQL off the cards identifier so a list does not
		// materialize the cards shadow. Replay drops them so a definition change
		// replaces the previous view instead of keeping CREATE IF NOT EXISTS.
		`DROP VIEW IF EXISTS board_rollup_done`,
		`DROP VIEW IF EXISTS board_rollup_dues`,
		`DROP VIEW IF EXISTS board_rollup_parents`,
		`DROP VIEW IF EXISTS board_rollup_placed`,
		`CREATE VIEW board_rollup_done AS SELECT id, board_id, resolution FROM cards WHERE archived_at IS NULL AND trashed_at IS NULL AND column_key = 'done'`,
		`CREATE VIEW board_rollup_dues AS SELECT id, board_id, column_key, due_at, resolution FROM cards WHERE archived_at IS NULL AND trashed_at IS NULL AND due_at IS NOT NULL AND due_at <> ''`,
		`CREATE VIEW board_rollup_parents AS SELECT id, board_id, parent_thread_id FROM cards WHERE archived_at IS NULL AND trashed_at IS NULL AND parent_thread_id IS NOT NULL AND parent_thread_id <> ''`,
		`CREATE VIEW board_rollup_placed AS SELECT id, board_id, COALESCE(NULLIF(TRIM(column_key), ''), 'backlog') AS column_key FROM cards WHERE board_id IS NOT NULL AND board_id <> '' AND archived_at IS NULL AND trashed_at IS NULL`,
		`CREATE TABLE IF NOT EXISTS board_column_counts(board_id TEXT NOT NULL, column_key TEXT NOT NULL, n INTEGER NOT NULL, PRIMARY KEY(board_id, column_key))`,
		`INSERT OR IGNORE INTO board_column_counts(board_id, column_key, n)
		 SELECT board_id, COALESCE(NULLIF(TRIM(column_key), ''), 'backlog'), COUNT(*)
		 FROM cards WHERE board_id IS NOT NULL AND board_id <> '' AND archived_at IS NULL AND trashed_at IS NULL GROUP BY 1, 2`,
		`CREATE TRIGGER IF NOT EXISTS board_column_counts_insert AFTER INSERT ON cards
		 WHEN NEW.board_id IS NOT NULL AND NEW.board_id <> '' AND NEW.archived_at IS NULL AND NEW.trashed_at IS NULL
		 BEGIN
		   INSERT INTO board_column_counts(board_id, column_key, n)
		   VALUES(NEW.board_id, COALESCE(NULLIF(TRIM(NEW.column_key), ''), 'backlog'), 1)
		   ON CONFLICT(board_id, column_key) DO UPDATE SET n = n + 1;
		 END`,
		`CREATE TRIGGER IF NOT EXISTS board_column_counts_delete AFTER DELETE ON cards
		 WHEN OLD.board_id IS NOT NULL AND OLD.board_id <> '' AND OLD.archived_at IS NULL AND OLD.trashed_at IS NULL
		 BEGIN
		   UPDATE board_column_counts SET n = n - 1
		    WHERE board_id = OLD.board_id AND column_key = COALESCE(NULLIF(TRIM(OLD.column_key), ''), 'backlog');
		   DELETE FROM board_column_counts WHERE n <= 0;
		 END`,
		`CREATE TRIGGER IF NOT EXISTS board_column_counts_update AFTER UPDATE OF board_id, column_key, archived_at, trashed_at ON cards
		 BEGIN
		   UPDATE board_column_counts SET n = n - 1
		    WHERE OLD.board_id IS NOT NULL AND OLD.board_id <> '' AND OLD.archived_at IS NULL AND OLD.trashed_at IS NULL
		      AND board_id = OLD.board_id AND column_key = COALESCE(NULLIF(TRIM(OLD.column_key), ''), 'backlog');
		   DELETE FROM board_column_counts WHERE n <= 0;
		   INSERT INTO board_column_counts(board_id, column_key, n)
		   SELECT NEW.board_id, COALESCE(NULLIF(TRIM(NEW.column_key), ''), 'backlog'), 1
		    WHERE NEW.board_id IS NOT NULL AND NEW.board_id <> '' AND NEW.archived_at IS NULL AND NEW.trashed_at IS NULL
		   ON CONFLICT(board_id, column_key) DO UPDATE SET n = n + 1;
		 END`,
	}},
	{Version: 158, Statements: []string{`DROP TABLE IF EXISTS curation_proposals`}},
	{Version: 159, Statements: []string{`CREATE TABLE IF NOT EXISTS ask_subject_cards(actor_id TEXT PRIMARY KEY, card_id TEXT NOT NULL)`}},
	{Version: 160, AfterApply: installAskClock},
	{Version: 161, AfterApply: installDecideAskColumnsAndRulingIDs},
	{Version: 162, Statements: []string{
		`CREATE INDEX IF NOT EXISTS idx_agents_live_grants ON agents(id) WHERE revoked_at IS NULL AND
			(COALESCE(json_extract(metadata_json,'$.auth_admin'),0)=1 OR COALESCE(json_array_length(metadata_json,'$.grants'),0)>0)`,
	}},
	{Version: admissionLedger1Version, AfterApply: prepareAdmissionLedger1Retirement, Verify: verifyAdmissionLedger1Retired},
}, append(compressionMigrations(), accessRequestsMigration, askPolicyMigration, cardDecisionMigration, inboxHandleMigration)...)

func compressionMigrations() []migration {
	if storagecodec.StorageCompressionPhase2 {
		return []migration{storageCompressionMigration}
	}
	return nil
}

// Access requests name several grants, expire, carry a denial reason and
// can be asked again after a decision. Rebuilding drops UNIQUE(principal,
// grant), which made a denied request permanent. auth-admin rows become
// access.admin; legacy pending rows expire 14 days after they were made.
// Version 165: 164 is storage compression on main (#595).
var accessRequestsMigration = migration{Version: 165, AfterApply: upgradeAccessRequests}

// Version 167: ask policy, lint findings, ruling matchers and skip signals.
// Take the next free number when rebasing; keep it in this one place.
var askPolicyMigration = migration{Version: 167, AfterApply: installAskPolicy}

// cardDecisionVersion is the only place this ledger number is chosen.
// Release B (#600) owns 168 for phase-2 compression and refuses that version
// without a verified pre-168 pin. The runner applies each unrecorded version
// in list order and already allows gaps, so 169 is the next free number.
const cardDecisionVersion = 169

// Indexed human decisions on a card, so Decide can flag an ask as possibly
// moot without scanning event payloads.
var cardDecisionMigration = migration{Version: cardDecisionVersion, Statements: []string{
	`CREATE TABLE IF NOT EXISTS card_human_decisions(
		subject_ref TEXT NOT NULL,
		event_id TEXT NOT NULL,
		decided_by TEXT NOT NULL,
		decided_at TEXT NOT NULL,
		PRIMARY KEY(subject_ref, event_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_card_human_decisions_subject ON card_human_decisions(subject_ref, decided_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_standing_rulings_source ON standing_rulings(source, decided_at) WHERE status='active' AND source<>''`,
	`CREATE TRIGGER IF NOT EXISTS card_human_decision_insert AFTER INSERT ON events
	 WHEN NEW.type='message_posted' AND COALESCE(json_extract(NEW.payload_json,'$.payload.decided_by'),'')<>''
	 BEGIN
	   INSERT OR IGNORE INTO card_human_decisions(subject_ref, event_id, decided_by, decided_at)
	   SELECT value, NEW.id, json_extract(NEW.payload_json,'$.payload.decided_by'), NEW.ts
	   FROM json_each(NEW.refs_json) WHERE value LIKE 'card:%';
	   INSERT OR IGNORE INTO card_human_decisions(subject_ref, event_id, decided_by, decided_at)
	   SELECT json_extract(NEW.payload_json,'$.payload.subject_ref'), NEW.id,
	     json_extract(NEW.payload_json,'$.payload.decided_by'), NEW.ts
	   WHERE json_extract(NEW.payload_json,'$.payload.subject_ref') LIKE 'card:%';
	 END`,
	// One-time read of existing notes. Later notes are maintained by the trigger.
	`INSERT OR IGNORE INTO card_human_decisions(subject_ref, event_id, decided_by, decided_at)
	 SELECT value, e.id, json_extract(e.payload_json,'$.payload.decided_by'), e.ts
	 FROM events e, json_each(e.refs_json)
	 WHERE e.type='message_posted' AND COALESCE(json_extract(e.payload_json,'$.payload.decided_by'),'')<>'' AND value LIKE 'card:%'`,
}}

func upgradeAccessRequests(ctx context.Context, tx *sql.Tx) error {
	for _, name := range []string{"access_requests_v164", "access_requests_v165"} {
		if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS `+name); err != nil {
			return err
		}
	}
	legacy, err := sqliteTableHasColumn(ctx, tx, "access_requests", "grant_name")
	if err != nil || !legacy {
		return err
	}
	for _, statement := range []string{
		`CREATE TABLE access_requests_v165 (
            id TEXT PRIMARY KEY, principal_id TEXT NOT NULL REFERENCES agents(id),
            actor_id TEXT NOT NULL, username TEXT NOT NULL, grants_json TEXT NOT NULL,
            reason TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending',
            created_at TEXT NOT NULL, expires_at TEXT NOT NULL,
            decided_at TEXT NOT NULL DEFAULT '', decided_by TEXT NOT NULL DEFAULT '', decision_reason TEXT NOT NULL DEFAULT '',
            request_event_id TEXT NOT NULL UNIQUE REFERENCES events(id), inbox_item_id TEXT NOT NULL UNIQUE,
            CHECK(status IN ('pending','approved','denied','expired'))
        )`,
		`INSERT INTO access_requests_v165(id,principal_id,actor_id,username,grants_json,reason,status,created_at,expires_at,decided_at,decided_by,request_event_id,inbox_item_id)
		 SELECT id,principal_id,actor_id,username,
		  CASE grant_name WHEN 'auth-admin' THEN '["access.admin"]' ELSE json_array(grant_name) END,
		  reason,status,created_at,
		  COALESCE(strftime('%Y-%m-%dT%H:%M:%SZ',created_at,'+14 days'),strftime('%Y-%m-%dT%H:%M:%SZ','now','+14 days')),
		  decided_at,decided_by,request_event_id,inbox_item_id
		 FROM access_requests`,
		`DROP TABLE access_requests`,
		`ALTER TABLE access_requests_v165 RENAME TO access_requests`,
		`CREATE INDEX access_requests_pending ON access_requests(status,expires_at)`,
		`CREATE INDEX access_requests_principal ON access_requests(principal_id,status)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func installAgentHandoffColumns(ctx context.Context, tx *sql.Tx) error {
	for _, column := range []struct {
		name, definition string
	}{
		{"handoff_sender_actor_id", "TEXT NOT NULL DEFAULT ''"},
		{"handoff_expires_at", "TEXT NOT NULL DEFAULT ''"},
		{"handoff_acknowledged_at", "TEXT NOT NULL DEFAULT ''"},
		{"handoff_blocked_ref_index", "INTEGER NOT NULL DEFAULT 0"},
	} {
		exists, err := sqliteTableHasColumn(ctx, tx, "agent_wakeups", column.name)
		if err != nil {
			return fmt.Errorf("inspect wakeup column %s: %w", column.name, err)
		}
		if !exists {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE agent_wakeups ADD COLUMN `+column.name+" "+column.definition); err != nil {
				return fmt.Errorf("add wakeup column %s: %w", column.name, err)
			}
		}
	}
	return nil
}
