package server

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestRequesterWithdrawsOpenDecideAskWithReplay(t *testing.T) {
	c := newContextBatchEnv(t, "withdraw-own")
	stranger := seedNotificationTestAgent(t, c.env, "withdraw.other")
	base := c.env.server.URL
	status, filed := hostHTTP(t, http.MethodPost, base+"/events", c.agent.AccessToken, map[string]any{
		"event": c.question(1, map[string]any{"delivery": "none"}),
	})
	hostStatus(t, status, http.StatusCreated, filed)
	ask := filed["event"].(map[string]any)
	id := anyString(ask["id"])
	askRef := "event:" + id
	checkDecide := func(want bool) {
		t.Helper()
		status, brief := hostHTTP(t, http.MethodGet, base+"/brief", c.human.AccessToken, nil)
		hostStatus(t, status, http.StatusOK, brief)
		found := false
		if items, ok := brief["decisions"].([]any); ok {
			for _, item := range items {
				found = found || anyString(item.(map[string]any)["event_ref"]) == askRef
			}
		}
		if found != want {
			t.Fatalf("ask in Decide = %t, want %t", found, want)
		}
	}
	checkDecide(true)
	reason := "Settled in the project thread"
	payload := map[string]any{
		"request_event_id": id, "request_event_ref": askRef,
		"withdrawn_by_actor_id": stranger.ActorID, "reason": reason,
	}
	body := map[string]any{
		"request_key": "ask-withdraw:" + id,
		"event": map[string]any{
			"type": humanAttentionWithdrawnEventType, "summary": "Ask withdrawn by requester",
			"refs": []string{askRef}, "payload": payload,
			"provenance": map[string]any{"sources": []string{"event:cli.ask.withdraw"}},
		},
	}
	status, denied := hostHTTP(t, http.MethodPost, base+"/events", stranger.AccessToken, body)
	hostStatus(t, status, http.StatusForbidden, denied)
	status, denied = hostHTTP(t, http.MethodPost, base+"/events", c.human.AccessToken, body)
	hostStatus(t, status, http.StatusForbidden, denied)
	checkDecide(true)

	status, withdrawn := hostHTTP(t, http.MethodPost, base+"/events", c.agent.AccessToken, body)
	hostStatus(t, status, http.StatusCreated, withdrawn)
	audit := withdrawn["event"].(map[string]any)
	fields := audit["payload"].(map[string]any)
	if audit["type"] != humanAttentionWithdrawnEventType || audit["actor_id"] != c.agent.ActorID ||
		fields["withdrawn_by_actor_id"] != c.agent.ActorID || fields["reason"] != reason {
		t.Fatalf("unexpected withdrawal audit: %#v", audit)
	}
	checkDecide(false)
	status, replay := hostHTTP(t, http.MethodPost, base+"/events", c.agent.AccessToken, body)
	hostStatus(t, status, http.StatusCreated, replay)
	if !reflect.DeepEqual(withdrawn, replay) {
		t.Fatalf("withdrawal replay changed: %#v != %#v", withdrawn, replay)
	}
	payload["reason"] = "Changed reason"
	status, conflict := hostHTTP(t, http.MethodPost, base+"/events", c.agent.AccessToken, body)
	hostStatus(t, status, http.StatusConflict, conflict)

	item, _ := deriveHumanAttentionInboxItem(ask)
	status, denied = hostHTTP(t, http.MethodPost, base+"/inbox/"+url.PathEscape(item.ID)+"/respond", c.human.AccessToken, map[string]any{
		"response_text": "Yes", "outcome": "answered", "notify_mode": "none",
	})
	hostStatus(t, status, http.StatusConflict, denied)
}
