package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func inboxThreadMailbox(t *testing.T, f respondManyFixture, threadID string) string {
	t.Helper()
	status, detail := hostHTTP(t, "GET", f.env.server.URL+"/inbox/threads/thread:"+threadID, f.human.AccessToken, nil)
	hostStatus(t, status, 200, detail)
	return anyString(inboxDetailThread(t, detail)["mailbox"])
}

// An answer that nothing will wake or pick up finishes its thread; an await
// answer waits for pickup and the requester's delivery receipt closes it.
func TestInboxDeliveryAwareWaitingHTTP(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "waiting", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken

	batch := inboxAskEventID(t, f, f.fileAsk("Batch question?", nil))
	status, detail := hostHTTP(t, "POST", base+"/inbox/threads/"+batch+"/decide", human, map[string]any{"proposal_index": 0, "request_key": "decide-batch"})
	hostStatus(t, status, 200, detail)
	if thread := inboxDetailThread(t, detail); thread["mailbox"] != "done" || thread["turn"] != "none" {
		t.Fatalf("batch answer to an offline requester must be done: %#v", thread)
	}

	await := inboxAskEventID(t, f, f.fileAsk("Await question?", map[string]any{"delivery": "await"}))
	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+await+"/decide", human, map[string]any{"proposal_index": 0, "request_key": "decide-await"})
	hostStatus(t, status, 200, detail)
	if thread := inboxDetailThread(t, detail); thread["mailbox"] != "waiting" || thread["turn"] != "waiting_on_agent" {
		t.Fatalf("await answer must wait for pickup: %#v", thread)
	}
	status, sub := hostHTTP(t, "POST", base+"/asks/"+await+"/subscriptions", f.requester, map[string]any{"kind": "await", "label": "live await"})
	hostStatus(t, status, 201, sub)
	status, receipt := hostHTTP(t, "POST", base+"/asks/"+await+"/delivery", f.requester, map[string]any{"subscription_id": sub["id"], "state": "delivered", "attempts": 1})
	if status != 200 && status != 204 {
		t.Fatalf("delivery receipt status %d: %#v", status, receipt)
	}
	if mailbox := inboxThreadMailbox(t, f, await); mailbox != "done" {
		t.Fatalf("delivered await thread is %s, want done", mailbox)
	}
}

// A human reply on a still-open ask reaches the requester: in GET /asks,
// /agent-inbox/asks and as an SSE followup event, without ending the stream.
func TestOpenAskFollowupReachesRequesterHTTP(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "followup", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	ask := inboxAskEventID(t, f, f.fileAsk("Pick a region?", map[string]any{"delivery": "await"}))

	req, err := http.NewRequest(http.MethodGet, base+"/stream/asks/"+url.PathEscape(ask), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+f.requester)
	req.Header.Set("Accept", "text/event-stream")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	next := func() (string, map[string]any) {
		t.Helper()
		var kind, data string
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("stream ended: %v", err)
			}
			line = strings.TrimRight(line, "\n")
			switch {
			case strings.HasPrefix(line, "event: "):
				kind = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				data = strings.TrimPrefix(line, "data: ")
			case line == "" && kind != "":
				var out map[string]any
				if err := json.Unmarshal([]byte(data), &out); err != nil {
					t.Fatal(err)
				}
				return kind, out
			}
		}
	}
	if kind, out := next(); kind != "outcome" || out["status"] != "open" || out["human_replies"] != nil {
		t.Fatalf("first event %s %#v", kind, out)
	}
	status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+ask+"/reply", human, map[string]any{"body": "Use eu-west, not us-east.", "request_key": "followup-1"})
	hostStatus(t, status, 200, p)
	var followup map[string]any
	for followup == nil {
		kind, out := next()
		if kind == "followup" {
			followup = out
		} else if kind != "outcome" || out["status"] != "open" {
			t.Fatalf("unexpected %s %#v", kind, out)
		}
	}
	if followup["text"] != "Use eu-west, not us-east." || followup["ask_id"] != "event:"+ask || followup["inbox_thread_ref"] != "thread:"+ask || anyString(followup["event_id"]) == "" {
		t.Fatalf("followup %#v", followup)
	}

	status, outcome := hostHTTP(t, "GET", base+"/asks/"+ask, f.requester, nil)
	hostStatus(t, status, 200, outcome)
	if latest, _ := outcome["latest_human_reply"].(map[string]any); latest["text"] != "Use eu-west, not us-east." {
		t.Fatalf("outcome %#v", outcome)
	}
	status, page := hostHTTP(t, "GET", base+"/agent-inbox/asks", f.requester, nil)
	hostStatus(t, status, 200, page)
	found := false
	for _, raw := range page["items"].([]any) {
		item := raw.(map[string]any)
		if item["ask_id"] == "event:"+ask {
			replies, _ := item["human_replies"].([]any)
			found = len(replies) == 1
		}
	}
	if !found {
		t.Fatalf("agent inbox page missing follow-up: %#v", page)
	}

	// Answering still ends the stream with the terminal outcome.
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+ask+"/decide", human, map[string]any{"proposal_index": 0, "request_key": "decide-followup"})
	hostStatus(t, status, 200, p)
	for {
		kind, out := next()
		if kind == "outcome" && out["status"] != "open" {
			if out["status"] != "answered" {
				t.Fatalf("terminal %#v", out)
			}
			break
		}
	}
}

func TestAskFollowupTrackerDoesNotReplayScrolledOrRemovedReplies(t *testing.T) {
	t.Parallel()
	r1 := map[string]any{"event_id": "e1", "at": "2026-12-09T01:00:01Z", "text": "one"}
	r2 := map[string]any{"event_id": "e2", "at": "2026-12-09T01:00:02Z", "text": "two"}
	r3 := map[string]any{"event_id": "e3", "at": "2026-12-09T01:00:03Z", "text": "three"}
	tracker := newAskFollowupTracker(map[string]any{"ask_id": "event:a1", "inbox_thread_ref": "thread:a1", "human_replies": []map[string]any{r1, r2}})
	// If r2 disappears (trashed/scope change), r1 must not be replayed.
	if got := tracker.collect(map[string]any{"ask_id": "event:a1", "inbox_thread_ref": "thread:a1", "human_replies": []map[string]any{r1}}); len(got) != 0 {
		t.Fatalf("replayed older reply after newest disappeared: %#v", got)
	}
	// A genuinely newer reply is emitted exactly once.
	got := tracker.collect(map[string]any{"ask_id": "event:a1", "inbox_thread_ref": "thread:a1", "human_replies": []map[string]any{r1, r3}})
	if len(got) != 1 || got[0]["event_id"] != "e3" {
		t.Fatalf("expected only e3, got %#v", got)
	}
	if again := tracker.collect(map[string]any{"ask_id": "event:a1", "inbox_thread_ref": "thread:a1", "human_replies": []map[string]any{r1, r3}}); len(again) != 0 {
		t.Fatalf("replayed e3: %#v", again)
	}
}

func TestAskStreamEmitsUnseenFollowupBeforeTerminalOutcome(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "race", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	ask := inboxAskEventID(t, f, f.fileAsk("Pick region?", map[string]any{"delivery": "await"}))

	req, err := http.NewRequest(http.MethodGet, base+"/stream/asks/"+url.PathEscape(ask), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+f.requester)
	req.Header.Set("Accept", "text/event-stream")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	next := func() (string, map[string]any) {
		t.Helper()
		var kind, data string
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("stream ended: %v", err)
			}
			line = strings.TrimRight(line, "\r\n")
			switch {
			case strings.HasPrefix(line, "event: "):
				kind = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				data = strings.TrimPrefix(line, "data: ")
			case line == "" && kind != "":
				var out map[string]any
				if err := json.Unmarshal([]byte(data), &out); err != nil {
					t.Fatal(err)
				}
				return kind, out
			}
		}
	}
	if kind, out := next(); kind != "outcome" || out["status"] != "open" {
		t.Fatalf("first event %s %#v", kind, out)
	}
	// Post a follow-up and immediately answer in back-to-back requests so the
	// stream hits the terminal state before observing the reply while open.
	status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+ask+"/reply", human, map[string]any{"body": "Check eu-west first.", "request_key": "race-reply"})
	hostStatus(t, status, 200, p)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+ask+"/decide", human, map[string]any{"proposal_index": 0, "request_key": "race-decide"})
	hostStatus(t, status, 200, p)
	sawFollowup := false
	for {
		kind, out := next()
		if kind == "followup" && out["text"] == "Check eu-west first." {
			sawFollowup = true
		}
		if kind == "outcome" && out["status"] != "open" {
			if !sawFollowup {
				t.Fatalf("terminal outcome arrived without emitting unseen followup: %#v", out)
			}
			break
		}
	}
}
