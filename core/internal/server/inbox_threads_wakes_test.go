package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

// The waiting thread's delivery follows its owner's latest wake: requested,
// claimed (running, then stalled past stale_at), completed without a reply
// (idle), failed, and a same-owner reroute retries with a fresh wake.
func TestInboxThreadDeliveryFollowsOwnerWake(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "wakes", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	ctx := context.Background()
	store := f.env.primitiveStore.(*primitives.Store)
	db := f.env.workspace.DB()
	agent := seedNotificationTestAgent(t, f.env, "wakes.owner")

	status, settings := hostHTTP(t, "PUT", base+"/inbox/settings", human, map[string]any{"default_recipient_actor_id": agent.ActorID})
	hostStatus(t, status, 200, settings)
	status, detail := hostHTTP(t, "POST", base+"/inbox/threads", human, map[string]any{"subject": "Wake status?", "body": "Please look.", "request_key": "wake-compose-1"})
	hostStatus(t, status, 201, detail)
	threadID := anyString(inboxDetailThread(t, detail)["thread_id"])

	delivery := func() map[string]any {
		t.Helper()
		status, p := hostHTTP(t, "GET", base+"/inbox/threads/"+threadID, human, nil)
		hostStatus(t, status, 200, p)
		d, _ := inboxDetailThread(t, p)["delivery"].(map[string]any)
		if d == nil {
			t.Fatalf("waiting thread has no delivery: %#v", p)
		}
		return d
	}
	d := delivery()
	wake := anyString(d["wakeup_id"])
	if wake == "" || d["wake_status"] != "requested" {
		t.Fatalf("compose must expose the requested wake: %#v", d)
	}
	if wakes, err := store.InboxThreadWakes(ctx, []string{threadID, "missing"}); err != nil || len(wakes) != 1 || wakes[threadID].WakeupID != wake {
		t.Fatalf("batched wakes = %#v, %v", wakes, err)
	}

	if _, err := store.ClaimAgentWakeup(ctx, wake, agent.ActorID, "bridge-1"); err != nil {
		t.Fatal(err)
	}
	d = delivery()
	if d["state"] != "running" || d["wake_status"] != "claimed" || anyString(d["stale_at"]) == "" || anyString(d["started_at"]) == "" {
		t.Fatalf("claimed wake must read running with stale_at: %#v", d)
	}
	old := time.Now().Add(-50 * time.Minute).UTC().Format(time.RFC3339Nano)
	if _, err := db.ExecContext(ctx, `UPDATE agent_wakeups SET claimed_at=? WHERE wakeup_id=?`, old, wake); err != nil {
		t.Fatal(err)
	}
	if d = delivery(); d["state"] != "stalled" || d["retryable"] != true || d["reason"] != "No result reported by the bridge" {
		t.Fatalf("stale claim must read stalled: %#v", d)
	}
	if _, err := store.CompleteAgentWakeup(ctx, wake, agent.ActorID, "bridge-1"); err != nil {
		t.Fatal(err)
	}
	if d = delivery(); d["state"] != "idle" || d["retryable"] != true || anyString(d["finished_at"]) == "" {
		t.Fatalf("completed wake without a reply must read idle: %#v", d)
	}

	// Retry: reroute to the same owner records a retry and queues a fresh wake.
	status, rerouted := hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/reroute", human, map[string]any{"to_actor_id": agent.ActorID, "request_key": "wake-retry-1"})
	hostStatus(t, status, 200, rerouted)
	raw, _ := json.Marshal(rerouted)
	if !strings.Contains(string(raw), "retried delivery to") {
		t.Fatalf("same-owner reroute must read as a retry: %s", raw)
	}
	d = delivery()
	retry := anyString(d["wakeup_id"])
	if retry == "" || retry == wake || d["wake_status"] != "requested" {
		t.Fatalf("retry must expose a fresh requested wake: %#v (old %s)", d, wake)
	}
	if _, err := store.ClaimAgentWakeup(ctx, retry, agent.ActorID, "bridge-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FailAgentWakeup(ctx, retry, agent.ActorID, "bridge-1", "runtime_unavailable"); err != nil {
		t.Fatal(err)
	}
	if d = delivery(); d["state"] != "failed" || d["failure_reason"] != "runtime_unavailable" || d["retryable"] != true || anyString(d["finished_at"]) == "" {
		t.Fatalf("failed wake must read failed: %#v", d)
	}
}
