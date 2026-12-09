package server

import (
	"bufio"
	"context"
	"net/http"
	"testing"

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
	resolved, err := store.InboxThreadIDsByEvent(ctx, []string{"event-outside-inbox", ""})
	if err != nil || len(resolved) != 0 {
		t.Fatalf("resolver: %#v %v", resolved, err)
	}
}
