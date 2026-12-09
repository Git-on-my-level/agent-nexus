package storage_test

import (
	"context"
	"testing"

	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/storage"
)

// Rebuilding the threaded inbox (re-running migration 169's backfill) keeps
// a done answer done and a pickup answer waiting, so a rebuild reproduces
// the delivery-aware lifecycle instead of reopening finished threads.
func TestInboxRebuildHonorsAnswerDisposition(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	s := primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	work, err := s.CreateWork(ctx, "requester", "", map[string]any{"title": "Rebuild task", "phase": "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.GetBoardCard(ctx, "", work["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	file := func(title, delivery string) string {
		ask, err := s.AppendEvent(ctx, "requester", map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{card["ref"].(string)}, "payload": map[string]any{"subject_ref": card["ref"], "requester_actor_id": "requester", "kind": "ask", "title": title, "delivery": delivery, "response_proposals": []string{"Yes"}}})
		if err != nil {
			t.Fatal(err)
		}
		id := ask["id"].(string)
		if _, _, err := s.AppendHumanAttentionResponse(ctx, "human", id, "event:"+id, "", "", map[string]any{"type": "human_attention_responded", "thread_id": ask["thread_id"], "refs": []string{"event:" + id}, "payload": map[string]any{"outcome": "answered", "response_text": "Yes", "request_event_ref": "event:" + id}}, map[string]any{"requested": false}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	done, pickup := file("Batch ask", "batch"), file("Await ask", "await")
	mailboxes := func() map[string]string {
		out := map[string]string{}
		rows, err := ws.DB().Query(`SELECT thread_id,mailbox FROM inbox_thread_state WHERE thread_id IN (?,?)`, done, pickup)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id, mailbox string
			if err := rows.Scan(&id, &mailbox); err != nil {
				t.Fatal(err)
			}
			out[id] = mailbox
		}
		return out
	}
	if got := mailboxes(); got[done] != "done" || got[pickup] != "waiting" {
		t.Fatalf("live mailboxes %#v", got)
	}
	for _, q := range []string{`DELETE FROM inbox_thread_state`, `DELETE FROM inbox_thread_entries`, `DELETE FROM schema_migrations WHERE version=169`} {
		if _, err := ws.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	if ws, err = storage.InitializeWorkspace(ctx, root); err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if got := mailboxes(); got[done] != "done" || got[pickup] != "waiting" {
		t.Fatalf("rebuilt mailboxes %#v", got)
	}
}
