package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"

	"agent-nexus-core/internal/handles"
	"modernc.org/sqlite"
)

// 168 belongs to Release B (#600). Do not recycle either version.
const inboxHandleVersion = 171

var inboxHandleMigration = migration{Version: inboxHandleVersion, ApplyChunk: backfillInboxHandles}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("anx_inbox_handle", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		id, _ := args[0].(string)
		attempt, _ := args[1].(int64)
		return handles.InboxCandidate(id, byte(attempt)), nil
	})
}

// A legacy identity is immutable once published. Keep this routing reservation
// even after a projection rebuild, response, or purge. It grants no access.
const createInboxHandles = `CREATE TABLE IF NOT EXISTS inbox_handles (
	inbox_id TEXT PRIMARY KEY,
	handle TEXT NOT NULL COLLATE NOCASE UNIQUE
) WITHOUT ROWID`

const insertInboxHandle = `INSERT INTO inbox_handles(inbox_id,handle)
	SELECT target.id, (
		WITH RECURSIVE attempts(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM attempts WHERE n<15)
		SELECT anx_inbox_handle(target.id,n) FROM attempts
		WHERE NOT EXISTS (SELECT 1 FROM inbox_handles WHERE handle=anx_inbox_handle(target.id,n))
		LIMIT 1
	)
	FROM (SELECT %s AS id) target
	WHERE target.id<>'' AND NOT EXISTS (SELECT 1 FROM inbox_handles WHERE inbox_id=target.id)`

type inboxHandleSource struct {
	table, key, identity, triggerIdentity, triggerWhen string
}

var inboxHandleSources = []inboxHandleSource{
	{"derived_inbox_items", "id", "id", "NEW.id", ""},
	{"brief_asks", "ask_id", "inbox_item_id", "NEW.inbox_item_id", ""},
	{"access_requests", "id", "inbox_item_id", "NEW.inbox_item_id", ""},
	{"human_attention_response_claims", "request_event_id", "inbox_item_id", "NEW.inbox_item_id", ""},
	{"human_attention_batch_response_claims", "batch_id", "inbox_item_id", "NEW.inbox_item_id", ""},
	{"events", "id", "CASE WHEN type='human_attention_responded' THEN 'completed:'||id ELSE '' END", "'completed:'||NEW.id", " WHEN NEW.type='human_attention_responded'"},
}

const createInboxHandleProgress = `CREATE TABLE IF NOT EXISTS inbox_handle_backfill (
	singleton INTEGER PRIMARY KEY CHECK(singleton=1), source INTEGER NOT NULL, cursor TEXT NOT NULL
)`

func backfillInboxHandles(ctx context.Context, tx *sql.Tx) (bool, error) {
	for _, statement := range []string{
		createInboxHandles, createInboxHandleProgress,
		`INSERT INTO inbox_handle_backfill VALUES(1,0,'') ON CONFLICT DO NOTHING`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return false, err
		}
	}
	var phase int
	var cursor string
	if err := tx.QueryRowContext(ctx, `SELECT source,cursor FROM inbox_handle_backfill WHERE singleton=1`).Scan(&phase, &cursor); err != nil {
		return false, err
	}
	if phase == len(inboxHandleSources) {
		for _, source := range inboxHandleSources {
			trigger := "CREATE TRIGGER IF NOT EXISTS inbox_handle_" + source.table +
				" AFTER INSERT ON " + source.table + source.triggerWhen + " BEGIN " +
				fmt.Sprintf(insertInboxHandle, source.triggerIdentity) + "; END"
			if _, err := tx.ExecContext(ctx, trigger); err != nil {
				return false, err
			}
		}
		_, err := tx.ExecContext(ctx, `DROP TABLE inbox_handle_backfill`)
		return true, err
	}
	source := inboxHandleSources[phase]
	// The batch claims key is unique, as are each of the other source keys.
	query := fmt.Sprintf("SELECT %s,COALESCE(%s,'') FROM %s WHERE %s>? ORDER BY %s LIMIT 256",
		source.key, source.identity, source.table, source.key, source.key)
	rows, err := tx.QueryContext(ctx, query, cursor)
	if err != nil {
		return false, err
	}
	ids := make([]string, 0, 256)
	for rows.Next() {
		var id string
		if err := rows.Scan(&cursor, &id); err != nil {
			rows.Close()
			return false, err
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	statement := fmt.Sprintf(insertInboxHandle, "?")
	// Use the same parameter for the target on all backfill and runtime paths.
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, statement, id); err != nil {
			return false, err
		}
	}
	if cursor == "" {
		return false, updateInboxHandleProgress(ctx, tx, phase+1, "")
	}
	var more bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+source.table+" WHERE "+source.key+">?)", cursor).Scan(&more); err != nil {
		return false, err
	}
	if !more {
		phase++
		cursor = ""
	}
	return false, updateInboxHandleProgress(ctx, tx, phase, cursor)
}

func updateInboxHandleProgress(ctx context.Context, tx *sql.Tx, source int, cursor string) error {
	_, err := tx.ExecContext(ctx, `UPDATE inbox_handle_backfill SET source=?,cursor=? WHERE singleton=1`, source, cursor)
	return err
}
