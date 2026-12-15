package server

import (
	"bufio"
	"context"
	"net/http"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

// A wake's thread_id is its anchor thread; the bridge reads the inbox thread
// through inbox_thread_id, resolved from the trigger event at render time.
func TestAgentNotificationsCarryInboxThreadID(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "inboxwake", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	ctx := context.Background()
	f.fileAsk("Seed?", nil)
	var agentActor string
	if err := f.env.workspace.DB().QueryRowContext(ctx, `SELECT requester FROM brief_asks LIMIT 1`).Scan(&agentActor); err != nil {
		t.Fatal(err)
	}
	status, p := hostHTTP(t, "PUT", base+"/inbox/settings", human, map[string]any{"default_recipient_actor_id": agentActor})
	hostStatus(t, status, 200, p)
	status, detail := hostHTTP(t, "POST", base+"/inbox/threads", human, map[string]any{"subject": "Where is the release?", "body": "Status please", "request_key": "inbox-wake-1"})
	hostStatus(t, status, 201, detail)
	inboxThread := anyString(inboxDetailThread(t, detail)["thread_id"])

	// A wake whose trigger event sits in no inbox thread omits the field.
	if _, err := f.env.primitiveStore.UpsertAgentWakeup(ctx, primitives.AgentWakeup{
		WakeupID: "wake-no-inbox-thread", Status: primitives.AgentWakeupStatusRequested,
		TargetHandle: "inboxwake.requester", TargetActorID: agentActor, WorkspaceID: "ws_main",
		ThreadID: "thread-anchor-only", TriggerEventID: "event-outside-inbox", TriggerText: "ping",
	}); err != nil {
		t.Fatal(err)
	}

	status, list := hostHTTP(t, "GET", base+"/agent-notifications", f.requester, nil)
	hostStatus(t, status, 200, list)
	items, _ := list["items"].([]any)
	var withThread, without int
	for _, raw := range items {
		item := raw.(map[string]any)
		if anyString(item["wakeup_id"]) == "wake-no-inbox-thread" {
			if _, present := item["inbox_thread_id"]; present {
				t.Fatalf("unindexed trigger must omit inbox_thread_id: %#v", item)
			}
			without++
			continue
		}
		if anyString(item["inbox_thread_id"]) == inboxThread {
			withThread++
		}
	}
	if withThread != 1 || without != 1 {
		t.Fatalf("want one composed wake with inbox_thread_id=%s and one without: %#v", inboxThread, items)
	}

	// The bridge's wake stream carries the same field.
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/stream/agent-wakeups", nil)
	req.Header.Set("Authorization", "Bearer "+f.requester)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	seen := map[string]string{}
	for len(seen) < 2 {
		record := readNotificationReceiptSSE(t, reader)
		seen[anyString(record.Receipt["wakeup_id"])] = anyString(record.Receipt["inbox_thread_id"])
	}
	if seen["wake-no-inbox-thread"] != "" {
		t.Fatalf("stream: unindexed wake carried inbox_thread_id: %#v", seen)
	}
	found := false
	for id, thread := range seen {
		found = found || (id != "wake-no-inbox-thread" && thread == inboxThread)
	}
	if !found {
		t.Fatalf("stream: composed wake missing inbox_thread_id %s: %#v", inboxThread, seen)
	}

	store := f.env.primitiveStore.(*primitives.Store)
	resolved, err := store.InboxThreadIDsByEvent(ctx, agentActor, []string{"event-outside-inbox", ""})
	if err != nil || len(resolved) != 0 {
		t.Fatalf("resolver: %#v %v", resolved, err)
	}
}

// F1 & F4: An agent whose recipient-addressed ask is answered by that human
// receives inbox_thread_id on the answer wake and can read/reply to the inbox
// thread, while other humans, unrelated agents, and PM-private threads stay
// isolated.
func TestAnswerWakeRecipientPrivateAskReadableByRequesterOnly(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "inboxans", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	ctx := context.Background()

	// File an ask explicitly addressed to f.human with batch answer wake delivery.
	askID := f.fileAsk("Approve private cutover?", map[string]any{
		"recipient_actor_id": f.human.ActorID,
		"delivery":           "batch",
		"response_proposals": []any{"Approve", "Hold"},
	})
	status, dec := hostHTTP(t, "POST", base+"/inbox/threads/"+askID+"/decide", human, map[string]any{
		"proposal_index": 0,
		"request_key":    "decide-private-ans-1",
	})
	hostStatus(t, status, 200, dec)
	inboxThread := anyString(inboxDetailThread(t, dec)["thread_id"])
	if inboxThread == "" {
		t.Fatalf("missing inbox thread id in decide response: %#v", dec)
	}
	maintainer := NewAnswerWakeMaintainer(AnswerWakeMaintainerConfig{
		PrimitiveStore:      f.env.primitiveStore.(*primitives.Store),
		WorkspaceID:         "ws_main",
		QuietWindow:         time.Second,
		FlushWhenNoOpenAsks: true,
		RecipientIsActive:   func(context.Context, string) (bool, error) { return true, nil },
	})
	if err := maintainer.Step(ctx, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("flush answer wake: %v", err)
	}

	// The requester agent sees inbox_thread_id on its answer notification and
	// can fetch the thread detail and post a reply.
	status, list := hostHTTP(t, "GET", base+"/agent-notifications", f.requester, nil)
	hostStatus(t, status, 200, list)
	items, _ := list["items"].([]any)
	foundAnswer := false
	for _, raw := range items {
		item := raw.(map[string]any)
		if anyString(item["inbox_thread_id"]) == inboxThread {
			foundAnswer = true
			break
		}
	}
	if !foundAnswer {
		t.Fatalf("requester answer notification missing inbox_thread_id=%s: %#v", inboxThread, items)
	}
	status, detail := hostHTTP(t, "GET", base+"/inbox/threads/"+inboxThread, f.requester, nil)
	hostStatus(t, status, 200, detail)
	status, rep := hostHTTP(t, "POST", base+"/inbox/threads/"+inboxThread+"/reply", f.requester, map[string]any{
		"body":        "Acknowledged, proceeding.",
		"disposition": "update", "request_key": "reply-private-ans-1",
	})
	hostStatus(t, status, 200, rep)

	// Another human and an unrelated agent still cannot see or read the thread.
	otherHuman := seedHumanPrincipalForLockoutTest(t, ctx, f.env.workspace.DB(), "ans-other-human", "ans-other-human-actor", "ans-other-human", "ans-other-human-token")
	status, p := hostHTTP(t, "GET", base+"/inbox/threads/"+inboxThread, otherHuman.AccessToken, nil)
	hostStatus(t, status, 404, p)
	if inboxContains(inboxThreadIDs(inboxThreadList(t, f, otherHuman.AccessToken, "waiting")), inboxThread) {
		t.Fatalf("recipient-private thread leaked into other human's list")
	}
	bystander := seedNotificationTestAgent(t, f.env, "inboxans.bystander")
	status, p = hostHTTP(t, "GET", base+"/inbox/threads/"+inboxThread, bystander.AccessToken, nil)
	hostStatus(t, status, 404, p)

	// F4: Once the anchor thread is marked PM-private to f.human, the requester
	// can neither read the thread nor receive inbox_thread_id on notifications.
	var anchorThreadID string
	if err := f.env.workspace.DB().QueryRowContext(ctx, `SELECT anchor_thread_id FROM inbox_thread_state WHERE thread_id=?`, inboxThread).Scan(&anchorThreadID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.env.workspace.DB().ExecContext(ctx, `UPDATE threads SET body_json=json_set(body_json,'$.pm_actor_id',?) WHERE id=?`, f.human.ActorID, anchorThreadID); err != nil {
		t.Fatal(err)
	}
	status, p = hostHTTP(t, "GET", base+"/inbox/threads/"+inboxThread, f.requester, nil)
	hostStatus(t, status, 404, p)
	status, list = hostHTTP(t, "GET", base+"/agent-notifications", f.requester, nil)
	hostStatus(t, status, 200, list)
	for _, raw := range list["items"].([]any) {
		item := raw.(map[string]any)
		if anyString(item["inbox_thread_id"]) == inboxThread {
			t.Fatalf("PM-private inbox_thread_id leaked in /agent-notifications: %#v", item)
		}
	}
}
