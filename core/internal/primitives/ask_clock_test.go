package primitives

import (
	"context"
	"testing"
	"time"
)

func TestAskClockDefaultsAndLapses(t *testing.T) {
	store, ws, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		title, choice, state string
		irreversible         bool
	}{
		{"Default", "Yes", "answered", false},
		{"Lapse", "", "expired", false},
		{"Irreversible", "Yes", "expired", true},
	} {
		payload := map[string]any{"kind": "ask", "title": tc.title, "subject_ref": card["ref"],
			"requester_actor_id": "requester", "response_proposals": []string{"Yes", "No"},
			"stakes": map[string]any{"irreversible": tc.irreversible}}
		if tc.choice != "" {
			payload["default"] = tc.choice
		}
		ask, err := store.AppendTaskAttentionEvent(ctx, "requester", map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])}, "payload": payload})
		if err != nil {
			t.Fatal(err)
		}
		id := anyStringValue(ask["id"])
		if _, err = ws.DB().Exec(`UPDATE ask_deadlines SET decide_by='2000-01-01T00:00:00.000000000Z',normalized=1 WHERE request_event_id=?`, id); err != nil {
			t.Fatal(err)
		}
		if _, err = ws.DB().Exec(`UPDATE brief_asks SET decide_by='2000-01-01T00:00:00Z' WHERE ask_id=?`, id); err != nil {
			t.Fatal(err)
		}
		if err = store.ExpireDueAsks(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
		out, err := store.AskOutcome(ctx, "event:"+id)
		if err != nil || out["status"] != tc.state {
			t.Fatalf("%s: %v (%v)", tc.title, out, err)
		}
		if tc.state == "answered" && asMapValue(out["response"])["basis"] != "default" {
			t.Fatalf("missing default basis: %v", out)
		}
	}
}

func TestAskWithOneDistinctChoiceFilesATell(t *testing.T) {
	store, ws, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	event, err := store.AppendTaskAttentionEvent(ctx, "requester", map[string]any{
		"type": "human_attention_requested", "thread_id": card["thread_id"],
		"refs": []string{anyStringValue(card["ref"])},
		"payload": map[string]any{"kind": "ask", "title": "Shipping now", "subject_ref": card["ref"],
			"response_proposals": []string{"Ship", "Ship "}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if event["type"] != "message_posted" || asMapValue(event["payload"])["kind"] != "fyi" {
		t.Fatalf("expected a tell, got %v", event)
	}
	var opens int
	if err = ws.DB().QueryRow("SELECT count(*) FROM brief_asks WHERE ask_id=?", event["id"]).Scan(&opens); err != nil || opens != 0 {
		t.Fatalf("tell created an ask: %d (%v)", opens, err)
	}
}
