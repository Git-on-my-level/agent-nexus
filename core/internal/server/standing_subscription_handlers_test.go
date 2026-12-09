package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/commandcenter"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/secrets"
)

func standingSubscriptionRequest(t *testing.T, method, url, token string) (int, http.Header, map[string]any, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, resp.Header, out, string(raw)
}

func TestStandingSubscriptionCRUDIsActorScopedAndSecretFree(t *testing.T) {
	enc, err := secrets.NewEncryptor(strings.Repeat("ef", 32), "v1")
	if err != nil {
		t.Fatal(err)
	}
	env := newAuthIntegrationEnv(t, authIntegrationOptions{primitiveOptions: []primitives.Option{primitives.WithAskWebhookEncryption(enc)}})
	ctx := context.Background()
	db := env.workspace.DB()
	owner := seedMachinePrincipalForLockoutTest(t, ctx, db, "wake-owner", "wake-owner-actor", "wake.owner", "wake-owner-token")
	other := seedMachinePrincipalForLockoutTest(t, ctx, db, "wake-other", "wake-other-actor", "wake.other", "wake-other-token")
	human := seedHumanPrincipalForLockoutTest(t, ctx, db, "wake-human", "wake-human-actor", "wake-human", "wake-human-token")
	base := env.server.URL + "/agent-inbox/subscriptions"

	resp := postJSONExpectStatusWithAuth(t, base, map[string]any{"kind": "webhook", "label": "laptop", "url": "https://hooks.example.com/anx/PATHTOKEN?k=QUERYTOKEN"}, owner.AccessToken, http.StatusCreated)
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	id, secret := anyString(created["id"]), anyString(created["secret"])
	if id == "" || len(secret) != 64 || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("create %#v %v", created, resp.Header)
	}

	status, header, list, raw := standingSubscriptionRequest(t, http.MethodGet, base, owner.AccessToken)
	items, _ := list["subscriptions"].([]any)
	if status != 200 || header.Get("Cache-Control") != "no-store" || len(items) != 1 {
		t.Fatalf("list %d %s", status, raw)
	}
	item := items[0].(map[string]any)
	if item["id"] != id || item["endpoint_host"] != "hooks.example.com" || item["enabled"] != true || item["kind"] != "webhook" || item["label"] != "laptop" || anyString(item["created_at"]) == "" {
		t.Fatalf("item %s", raw)
	}
	for _, leaked := range []string{secret, "PATHTOKEN", "QUERYTOKEN", "\"secret\"", "\"endpoint\""} {
		if strings.Contains(raw, leaked) {
			t.Fatalf("list leaks %q: %s", leaked, raw)
		}
	}
	if status, _, list, raw = standingSubscriptionRequest(t, http.MethodGet, base, other.AccessToken); status != 200 || len(list["subscriptions"].([]any)) != 0 {
		t.Fatalf("other actor list %d %s", status, raw)
	}
	if status, _, _, raw = standingSubscriptionRequest(t, http.MethodGet, base, human.AccessToken); status != http.StatusForbidden {
		t.Fatalf("human list %d %s", status, raw)
	}
	if status, _, _, raw = standingSubscriptionRequest(t, http.MethodDelete, base+"/"+id, other.AccessToken); status != http.StatusNotFound {
		t.Fatalf("foreign delete %d %s", status, raw)
	}
	if status, _, _, raw = standingSubscriptionRequest(t, http.MethodDelete, base+"/"+id, human.AccessToken); status != http.StatusForbidden {
		t.Fatalf("human delete %d %s", status, raw)
	}
	status, header, out, raw := standingSubscriptionRequest(t, http.MethodDelete, base+"/"+id, owner.AccessToken)
	if status != 200 || out["id"] != id || out["enabled"] != false || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("delete %d %s", status, raw)
	}
	if status, _, _, raw = standingSubscriptionRequest(t, http.MethodDelete, base+"/"+id, owner.AccessToken); status != http.StatusNotFound {
		t.Fatalf("second delete %d %s", status, raw)
	}
	if status, _, list, raw = standingSubscriptionRequest(t, http.MethodGet, base, owner.AccessToken); status != 200 || len(list["subscriptions"].([]any)) != 0 {
		t.Fatalf("list after delete %d %s", status, raw)
	}
	var enabled int
	if err := db.QueryRowContext(ctx, `SELECT enabled FROM ask_subscriptions WHERE id=?`, id).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("soft disable: enabled=%d %v", enabled, err)
	}
	if status, _, _, raw = standingSubscriptionRequest(t, http.MethodDelete, base+"/missing/extra", owner.AccessToken); status != http.StatusNotFound {
		t.Fatalf("nested path %d %s", status, raw)
	}
}

func TestInboxRecipientReportsWakeTransport(t *testing.T) {
	t.Parallel()
	now := time.Now()
	for name, tc := range map[string]struct {
		summary   commandcenter.Summary
		state     string
		transport any
	}{
		"webhook": {commandcenter.Summary{WebhookOnline: true}, "online", "webhook"},
		"bridge":  {commandcenter.Summary{BridgeOnline: true, WebhookOnline: true}, "online", "bridge"},
		"offline": {commandcenter.Summary{}, "offline", nil},
	} {
		state := inboxWakeState(tc.summary, now)
		agent := inboxAgent{ActorID: "a", WakeState: state}
		if state == "online" {
			agent.WakeTransport = commandcenter.WakeTransport(tc.summary.BridgeOnline, tc.summary.WebhookOnline)
		}
		if got := agent.recipient(); state != tc.state || got["wake_transport"] != tc.transport {
			t.Errorf("%s: state=%s recipient=%#v", name, state, got)
		}
	}
}

// A human compose to an agent with a standing webhook enqueues a wake
// delivery in the request's scoped write transaction, and the picker reports
// the agent online via webhook while bridge_online stays false.
func TestInboxComposeEnqueuesStandingWakeWebhook(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "wakehook", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	ctx := context.Background()
	db := f.env.workspace.DB()
	target := seedNotificationTestAgent(t, f.env, "hook.agent")
	if _, err := db.ExecContext(ctx, `INSERT INTO ask_subscriptions(id,actor_id,ask_id,kind,label,endpoint,created_at) VALUES('sub-wake-hook',?,'','webhook','wake webhook','https://hooks.example.com/wake','2026-01-01T00:00:00Z')`, target.ActorID); err != nil {
		t.Fatal(err)
	}
	status, detail := hostHTTP(t, "POST", base+"/inbox/threads", human, map[string]any{"subject": "Wake via webhook", "body": "Please look", "to_actor_id": target.ActorID, "request_key": "wake-hook-1"})
	hostStatus(t, status, 201, detail)
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_wakeup_webhook_deliveries d JOIN agent_wakeups w ON w.wakeup_id=d.wakeup_id WHERE d.subscription_id='sub-wake-hook' AND d.target_actor_id=? AND d.state='pending' AND w.target_actor_id=?`, target.ActorID, target.ActorID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("wake delivery rows=%d %v", n, err)
	}
	status, list := hostHTTP(t, "GET", base+"/inbox/threads?agents=all", human, nil)
	hostStatus(t, status, 200, list)
	found := false
	for _, raw := range list["agents"].([]any) {
		a := raw.(map[string]any)
		if a["id"] == target.ActorID {
			found = true
			if a["wake_state"] != "online" || a["wake_transport"] != "webhook" {
				t.Fatalf("recipient %#v", a)
			}
		}
	}
	if !found {
		t.Fatalf("target missing from picker: %#v", list["agents"])
	}
}
