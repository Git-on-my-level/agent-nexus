package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func TestInboxHandlesReadAndReplay(t *testing.T) {
	h := newPrimitivesTestServerWithHumanPrincipal(t)
	ctx := context.Background()
	store := h.primitiveStore.(*primitives.Store)
	board, err := store.CreateBoard(ctx, "actor-1", map[string]any{"title": "Portfolio", "role": "initiatives"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := store.CreateWork(ctx, "actor-1", anyString(board["id"]), map[string]any{"title": "Test inbox routing"})
	if err != nil {
		t.Fatal(err)
	}
	threadID := anyString(card["thread_id"])
	event, err := store.AppendEvent(ctx, "agent-1", map[string]any{
		"type": "human_attention_requested", "thread_id": threadID, "summary": "Approve?",
		"refs": []string{"thread:" + threadID},
		"payload": map[string]any{
			"kind": "ask", "title": "Approve?", "requester_actor_id": "agent-1",
			"subject_ref": card["ref"], "response_proposals": []any{"Proceed", "Wait"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.maintainer.Step(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	id := anyString(event["id"])
	legacy := primitives.HumanAttentionInboxItemID("ask", threadID, id, id)
	endpoint := h.baseURL + "/inbox/"
	open := readAuthed(t, endpoint+url.PathEscape(legacy), h.humanAccessToken, http.StatusOK)
	item, _ := open["item"].(map[string]any)
	ref := anyString(item["ref"])
	handle := anyString(item["handle"])
	if ref != "inbox:"+handle || len(handle) != 16 || item["id"] != legacy {
		t.Fatalf("legacy read returned invalid identity: id=%q ref=%q handle=%q", item["id"], ref, handle)
	}
	for _, input := range []string{ref, strings.ToUpper(handle), strings.ToUpper(ref), legacy} {
		read := readAuthed(t, endpoint+url.PathEscape(input), h.humanAccessToken, http.StatusOK)
		got, _ := read["item"].(map[string]any)
		if got["id"] != legacy || got["ref"] != ref {
			t.Fatalf("read using %q returned %q, %q", input, got["id"], got["ref"])
		}
	}
	brief := readAuthed(t, h.baseURL+"/brief/decisions/"+url.PathEscape(ref), h.humanAccessToken, http.StatusOK)
	decision, _ := brief["decision"].(map[string]any)
	if decision["inbox_ref"] != ref || decision["inbox_item_id"] != legacy {
		t.Fatalf("decision identity: %#v", decision)
	}

	headers := map[string]string{"Authorization": "Bearer " + h.humanAccessToken}
	answer := map[string]any{"response_text": "Proceed", "outcome": "answered", "notify_mode": "none", "idempotency_key": "alias-retry"}
	for _, input := range []string{ref, legacy} {
		postJSONExpectStatusWithHeaders(t, endpoint+url.PathEscape(input)+"/respond", answer, headers, http.StatusCreated).Body.Close()
	}
	readAuthed(t, h.baseURL+"/brief/decisions/"+url.PathEscape(ref), h.humanAccessToken, http.StatusConflict)
	history := readAuthed(t, h.baseURL+"/inbox?status=completed", h.humanAccessToken, http.StatusOK)
	items := history["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one completion after replay, got %d", len(items))
	}
	complete := items[0].(map[string]any)
	if ref := anyString(complete["ref"]); !strings.HasPrefix(ref, "inbox:ix-") {
		t.Fatalf("completed inbox ref = %q", ref)
	} else {
		readAuthed(t, endpoint+url.PathEscape(ref), h.humanAccessToken, http.StatusOK)
	}
}
