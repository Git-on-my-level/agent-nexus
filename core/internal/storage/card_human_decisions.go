package storage

import "agent-nexus-core/internal/cardref"

// Version 173: an index of human decisions recorded on cards, so an open ask
// whose card has a newer decision can carry possibly_moot (code
// subject_decided) without scanning event payloads.
//
// A decision is a message_posted event whose payload carries decided_by (anx
// note --decided-by). Every row is keyed by the canonical card id (cards.id),
// never by the ref spelling a writer used: the CLI writes card:<id>, asks
// usually name card:<handle>, and a renamed card keeps an alias. The trigger
// and the one-time backfill resolve each spelling the same way ask_subjects
// does, and the read side resolves the ask's subject_ref with the same rule.
//
// Rolling upgrades: the trigger uses only built-in JSON functions and
// anx_normalize_handle, which every binary since the ask_subjects migration
// registers, so an older binary writing events against this schema keeps
// working. The table is a projection: dropping it loses no source data.
//
// Take the next free number when rebasing; keep it in this one place.
var cardHumanDecisionsMigration = migration{Version: 173, Statements: []string{
	`CREATE TABLE IF NOT EXISTS card_human_decisions(
		card_id TEXT NOT NULL,
		event_id TEXT NOT NULL,
		decided_by TEXT NOT NULL,
		decided_at TEXT NOT NULL,
		PRIMARY KEY(card_id, event_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_card_human_decisions_latest ON card_human_decisions(card_id, decided_at DESC, event_id DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_standing_rulings_source ON standing_rulings(source, decided_at) WHERE status='active' AND source<>''`,
	`CREATE TRIGGER IF NOT EXISTS card_human_decision_insert AFTER INSERT ON events
	 WHEN NEW.type='message_posted' AND trim(COALESCE(json_extract(NEW.payload_json,'$.payload.decided_by'),''))<>''
	 BEGIN ` + cardDecisionInsert(`(SELECT NEW.id AS id, NEW.type AS type, NEW.ts AS ts, NEW.thread_id AS thread_id, NEW.refs_json AS refs_json, NEW.payload_json AS payload_json)`) + `; END`,
	// One-time read of existing notes through idx_events_type_ts_id. Later
	// notes are maintained by the trigger above.
	cardDecisionInsert(`events`),
}}

// cardDecisionInsert indexes every card one decision note names: the card
// whose thread the note was posted on, each card: ref, and
// payload.subject_ref. Unresolvable spellings are dropped rather than stored
// under a raw string. source is the events table or the trigger's NEW row.
func cardDecisionInsert(source string) string {
	cond := `e.type='message_posted' AND trim(COALESCE(json_extract(e.payload_json,'$.payload.decided_by'),''))<>''`
	cols := `e.id AS event_id, trim(json_extract(e.payload_json,'$.payload.decided_by')) AS decided_by, e.ts AS decided_at`
	return `INSERT OR IGNORE INTO card_human_decisions(card_id, event_id, decided_by, decided_at)
	 SELECT card_id, event_id, decided_by, decided_at FROM (
	   SELECT c.id AS card_id, ` + cols + ` FROM ` + source + ` e JOIN cards c ON c.thread_id=e.thread_id
	    WHERE ` + cond + ` AND COALESCE(e.thread_id,'')<>''
	   UNION SELECT ` + cardref.IDSQL("r.value") + `, ` + cols + ` FROM ` + source + ` e, json_each(COALESCE(e.refs_json,'[]')) r
	    WHERE ` + cond + ` AND r.value LIKE 'card:%'
	   UNION SELECT ` + cardref.IDSQL("json_extract(e.payload_json,'$.payload.subject_ref')") + `, ` + cols + ` FROM ` + source + ` e
	    WHERE ` + cond + `
	 ) WHERE card_id IS NOT NULL`
}
