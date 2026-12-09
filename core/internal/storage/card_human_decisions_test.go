package storage

import (
	"context"
	"testing"
)

// The trigger and the one-time backfill key every decision by the canonical
// card id, whichever spelling (id, handle, retired alias, or the note's
// thread) the writer used. Notes without decided_by are not indexed.
func TestCardHumanDecisionsTriggerAndBackfill(t *testing.T) {
	ctx := context.Background()
	w, err := InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	db := w.DB()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO cards(id,handle,thread_id,title,column_key,created_at,created_by,updated_at,updated_by) VALUES('c-uuid','budget-plan','t-card','Budget','ready','now','owner','now','owner')`)
	exec(`INSERT INTO resource_handle_aliases(resource_type,alias_handle,resource_id,canonical_handle,created_at) VALUES('card','old-budget','c-uuid','budget-plan','now')`)
	notes := map[string]string{
		"by-id":     `INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('by-id','message_posted','2026-12-09T10:00:00Z','owner','["card:c-uuid"]','{"payload":{"decided_by":"ada","text":"Yes"}}')`,
		"by-handle": `INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('by-handle','message_posted','2026-12-09T10:01:00Z','owner','["card:Budget Plan"]','{"payload":{"decided_by":"ada","text":"Yes"}}')`,
		"by-alias":  `INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('by-alias','message_posted','2026-12-09T10:02:00Z','owner','[]','{"payload":{"decided_by":"ada","subject_ref":"card:old-budget","text":"Yes"}}')`,
		"by-thread": `INSERT INTO events(id,type,ts,actor_id,thread_id,refs_json,payload_json) VALUES('by-thread','message_posted','2026-12-09T10:03:00Z','owner','t-card','[]','{"payload":{"decided_by":" ada ","text":"Yes"}}')`,
	}
	for _, q := range notes {
		exec(q)
	}
	exec(`INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('plain','message_posted','2026-12-09T10:04:00Z','owner','["card:c-uuid"]','{"payload":{"text":"progress"}}')`)
	exec(`INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('unknown','message_posted','2026-12-09T10:05:00Z','owner','["card:missing"]','{"payload":{"decided_by":"ada"}}')`)
	check := func(stage string) {
		t.Helper()
		rows, err := db.QueryContext(ctx, `SELECT card_id,event_id,decided_by FROM card_human_decisions ORDER BY event_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got := map[string]bool{}
		for rows.Next() {
			var card, event, by string
			if err := rows.Scan(&card, &event, &by); err != nil {
				t.Fatal(err)
			}
			if card != "c-uuid" || by != "ada" {
				t.Fatalf("%s: row %s keyed %q by %q", stage, event, card, by)
			}
			got[event] = true
		}
		if len(got) != len(notes) {
			t.Fatalf("%s: indexed %v, want %d decision notes", stage, got, len(notes))
		}
		for id := range notes {
			if !got[id] {
				t.Fatalf("%s: %s missing from %v", stage, id, got)
			}
		}
	}
	check("trigger")
	exec(`DELETE FROM card_human_decisions`)
	stmts := cardHumanDecisionsMigration.Statements
	exec(stmts[len(stmts)-1])
	check("backfill")
}
