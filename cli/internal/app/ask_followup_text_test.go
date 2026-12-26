package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInboxListOpenShowsHumanFollowup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/agents/agent-1":
			fmt.Fprint(w, `{"agent":{"id":"agent-1","actor_id":"actor-1","handle":"worker.host"}}`)
		case "/agent-inbox/asks":
			fmt.Fprint(w, `{"items":[{"ask_id":"event:ask-2","status":"open","title":"Pick a region?","answer":null,"answer_unread":false,
				"inbox_thread_ref":"thread:ask-2",
				"human_replies":[{"event_id":"m1","actor_id":"h","actor_display":"Dana","text":"First","at":"2026-12-09T09:00:00Z"},{"event_id":"m2","actor_id":"h","actor_display":"Dana","text":"Use eu-west.","at":"2026-12-09T10:00:00Z"}],
				"latest_human_reply":{"event_id":"m2","actor_id":"h","actor_display":"Dana","text":"Use eu-west.","at":"2026-12-09T10:00:00Z"}},
				{"ask_id":"event:ask-3","status":"open","title":"Quiet ask","answer":null,"answer_unread":false}],"page_info":{"has_more":false}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	a, out := dailyTestApp(t, server.URL)
	if exit := a.Run([]string{"--text", "--as", "worker", "inbox", "list", "--status", "open"}); exit != 0 {
		t.Fatalf("exit=%d %s", exit, out.String())
	}
	text := out.String()
	for _, want := range []string{
		`warning code=ask_followup`,
		`event:ask-2 followup from=\"Dana\" at=2026-12-09T10:00:00Z replies=2 text=\"Use eu-west.\"; answer with anx reply thread:ask-2 \"<message>\"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Count(text, "code=ask_followup") != 1 {
		t.Fatalf("follow-up shown for an ask without replies:\n%s", text)
	}
}

func TestOrientShowsFollowupAndSuggestsReply(t *testing.T) {
	brief := map[string]any{
		"principal": map[string]any{"id": "actor-1", "display": "worker", "kind": "agent"},
		"your_asks": []any{map[string]any{
			"event_ref": "event:ask-2", "inbox_item_id": "inbox:ask:x:ask-2:ask-2", "title": "Pick a region?",
			"human_replies_count": 1, "inbox_thread_ref": "thread:ask-2",
			"latest_human_reply": map[string]any{"event_id": "m2", "actor_id": "h", "actor_display": "Dana", "text": "Use eu-west.", "at": "2026-12-09T10:00:00Z"},
		}},
	}
	text := renderOrientText(brief, "me")
	for _, want := range []string{
		`  followup from="Dana" at=2026-12-09T10:00:00Z text="Use eu-west."`,
		`  reply: anx reply thread:ask-2 "<message>"`,
		`next: anx reply thread:ask-2 "<message>"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	quiet := renderOrientText(map[string]any{"principal": brief["principal"], "your_asks": []any{map[string]any{"event_ref": "event:ask-3", "title": "Quiet"}}}, "me")
	if strings.Contains(quiet, "followup") || strings.Contains(quiet, "anx reply") {
		t.Fatalf("quiet ask rendered a follow-up:\n%s", quiet)
	}
}
