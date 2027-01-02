package desk

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func parseJSON[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func contains(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(body, part) {
			t.Fatalf("missing %q in %.1200s", part, body)
		}
	}
}

func TestTwoWayHTTP(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	ctx := context.Background()
	r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"q","title":"Deploy?","supports_replies":true,"options":[{"label":"Now","value":"now","consequence":"fast","reversibility":"reversible"},{"label":"Later"}],"recommendation":"now","request_state":{"queue":42},"if_no_answer":"hold","evidence":[{"label":"build","value":"123"}]}`, 200))
	agent := "/v2/w/asks/" + string(r.ID)
	human := "/v2/w/inbox/threads/" + string(r.ID)
	events := "/v2/w/events"
	call("b", "GET", agent, "", 403)
	call("b", "POST", agent+"/reply", `{"body":"other","version":55}`, 403)
	call("h", "GET", events, "", 403)
	contains(t, call("a", "GET", agent, "", 200), `"id":"now"`, `"id":"opt_2"`, `"recommended":true`, `"wake_state":"offline"`, `"if_no_answer":"hold"`, `"label":"build"`)
	for _, v := range []string{"after=-1", "limit=101", "limit=0", "wait=31s"} {
		call("a", "GET", events+"?"+v, "", 400)
	}
	for range 2 {
		contains(t, call("h", "POST", human+"/reply", `{"body":"Which build?","return_after_seconds":2,"request_key":"question"}`, 200), `"mailbox":"waiting"`, `"version":2`)
	}
	contains(t, call("a", "GET", "/v2/w/asks?ids="+string(r.ID)+"&wait=5s", "", 200), `"pending_follow_up":{"body":"Which build?"`, `"proposal_revision":1`)
	head := parseJSON[EventPage](t, call("a", "GET", events, "", 200))
	if len(head.Events) != 0 || head.NextCursor == 0 || head.HasMore {
		t.Fatal(head)
	}
	get := func() Thread {
		th, err := s.In("w").Get(ctx, "w", r.ID)
		if err != nil {
			t.Fatal(err)
		}
		return th
	}
	first := get()
	if first.FollowUpPickedUpAt != nil || first.FollowUpDueAt.Sub(first.Last.At) != time.Minute || first.FollowUpPickupDueAt.Sub(first.Last.At) != 15*time.Minute {
		t.Fatal(first)
	}
	call("h", "POST", human+"/reply", `{"body":"Which region?"}`, 200)
	contains(t, call("b", "GET", events+"?after=0", "", 200), `"events":[]`)
	page := parseJSON[EventPage](t, call("a", "GET", events+"?after=0&limit=1", "", 200))
	if !page.HasMore || len(page.Events) != 1 || page.NextCursor != head.NextCursor || page.Events[0].Version != 2 || string(page.Events[0].RequestState) != `{"queue":42}` || get().FollowUpPickedUpAt != nil {
		t.Fatal(page)
	}
	page = parseJSON[EventPage](t, call("a", "GET", fmt.Sprintf("%s?after=%d", events, page.NextCursor), "", 200))
	if page.HasMore || len(page.Events) != 1 || page.Events[0].Version != 3 || get().FollowUpPickedUpAt == nil {
		t.Fatal(page)
	}
	contains(t, call("h", "GET", human, "", 200), `"wake_state":"online"`)
	contains(t, call("a", "POST", agent+"/reply", `{"body":"west","version":2}`, 409), `"current_version":3`, `"entries_since":[`, `"body":"Which region?"`, `"error":"conflict"`)
	for range 2 {
		contains(t, call("a", "POST", agent+"/reply", `{"body":"west","version":3,"request_key":"r","supports_replies":false}`, 200), `"version":4`, `"turn":"needs_human"`, `"follow_up_due_at":null`, `"supports_replies":false`)
	}
	call("a", "POST", agent+"/reply", `{"body":"east","request_key":"r"}`, 409)
	call("a", "POST", agent+"/revise", `{"title":"ASK Chris — deploy","request_key":"edit"}`, 422)
	for range 2 {
		contains(t, call("a", "POST", agent+"/revise", `{"title":"Launch?","details":"New build","body":"Revised","request_key":"edit","version":4,"options":[{"id":"opt_b","value":"b","label":"Option B"}],"recommendation":"Option B","supports_replies":true}`, 200), `"version":5`, `"proposal_revision":2`, `"recommended":true`)
	}
	call("h", "POST", human+"/decide", `{"proposal_revision":1,"option_id":"opt_b","version":5}`, 409)
	call("h", "POST", human+"/note", `{"body":"private note"}`, 200)
	contains(t, call("h", "POST", human+"/decide", `{"option_id":"opt_b","response_text":"b","comment":"after 5pm","proposal_revision":2,"version":5}`, 200), `"mailbox":"done"`, `"close_reason":"answered"`, `"chosen_text":"b"`, `"comment":"after 5pm"`)
	page = parseJSON[EventPage](t, call("a", "GET", events+"?after=0&kinds=decide,note,revise", "", 200))
	if len(page.Events) != 1 || page.Events[0].Answer == nil || page.Events[0].Answer.Text != "b" || page.Events[0].Answer.OptionID != "opt_b" || page.Events[0].Answer.ProposalRevision != 2 || page.Events[0].Answer.Comment != "after 5pm" {
		t.Fatal(page)
	}
	if err := s.ReopenDeliveryFailed(ctx, Agent{"a", "w"}, r.ID, 7); err != nil {
		t.Fatal(err)
	}
	th := get()
	if th.Mailbox(time.Now()) != "inbox" || len(th.Answers) != 0 || th.Last.Actor.Kind != "system" {
		t.Fatal(th)
	}
	call("h", "POST", human+"/decide", `{"option_id":"opt_b"}`, 200)
	if err := s.ReopenDeliveryFailed(ctx, Agent{"a", "w"}, r.ID, 7); err != Conflict {
		t.Fatal(err)
	}
}

func TestWaitingProjection(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	h := s.ForHuman("h", []WorkspaceID{"w"})
	a := s.In("w")
	r, err := a.Create(ctx, "a", Ask{Title: "Pick", Key: "q", SupportsReplies: true, Recommendation: "Ship"}, false)
	if err != nil {
		t.Fatal(err)
	}
	th, err := h.Apply(ctx, r.ID, Event{Kind: "reply", Body: "Which build?"})
	if err != nil || th.Mailbox(*th.FollowUpPickupDueAt) != "inbox" || th.FollowUpDueAt.Sub(th.Last.At) != 4*time.Hour {
		t.Fatal(th, err)
	}
	check := func(box Mailbox, reason string) {
		t.Helper()
		page, err := h.List(ctx, box, "")
		if err != nil || len(page.Threads) != 1 || page.Counts[box] != 1 || page.Threads[0].Mailbox(time.Now()) != box || page.Threads[0].OverdueReason != reason {
			t.Fatal(page, err)
		}
	}
	check("waiting", "")
	if _, err = s.db.Exec("UPDATE desk_threads SET follow_up_pickup_due_at=1"); err != nil {
		t.Fatal(err)
	}
	check("inbox", "not_picked_up")
	zero := int64(0)
	if _, err = a.Events(ctx, "a", &zero, 0, 1, nil); err != nil {
		t.Fatal(err)
	}
	check("waiting", "")
	if _, err = s.db.Exec("UPDATE desk_threads SET follow_up_due_at=1"); err != nil {
		t.Fatal(err)
	}
	check("inbox", "no_answer")
	for _, e := range []Event{{Kind: "snooze", Until: time.Now().Add(time.Hour)}, {Kind: "note", Body: "journal"}, {Kind: "relay", Actor: Agent{"a", "w"}, Body: "yes", Evidence: "chat"}, {Kind: "witness", Actor: Agent{"b", "w"}}} {
		scope := h
		if e.Actor != nil {
			scope = a
		}
		if _, err = scope.Apply(ctx, r.ID, e); err != nil {
			t.Fatal(err)
		}
		check("snoozed", "no_answer")
	}
	if _, err = a.Apply(ctx, r.ID, Event{Kind: "reply", Actor: Agent{"a", "w"}, Body: "Build 2"}); err != nil {
		t.Fatal(err)
	}
	check("inbox", "")
}

func TestIntakeIsolationAndExpiry(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	call := httpClient(t, s)
	const asks = "/v2/w/asks"
	const bad = `{"title":"ASK Devin (urgent)","subject_ref":"release","idempotency_key":"k"}`
	for range 2 {
		contains(t, call("a", "POST", asks, bad, 422), `"error":"ask_validation_failed"`, `"code":"raw_directive_prefix"`, `"fix":"`)
	}
	call("b", "POST", asks, bad, 422)
	r := parseJSON[Receipt](t, call("a", "POST", asks, bad, 200))
	contains(t, call("a", "GET", asks+"/"+string(r.ID), "", 200), `"lint_warnings":[`)
	if _, err := s.db.Exec("UPDATE desk_lint_bounces SET created_at=1"); err != nil {
		t.Fatal(err)
	}
	call("a", "POST", asks, strings.Replace(bad, `"k"`, `"again"`, 1), 422)
	for range 3 {
		call("a", "POST", asks, `{"title":"","idempotency_key":"blank"}`, 422)
	}
	call("a", "POST", asks, `{"title":"","idempotency_key":"blank","lenient_intake":true}`, 400)
	if err := s.SetAgentLenient(ctx, Agent{"b", "w"}, true); err != nil {
		t.Fatal(err)
	}
	call("b", "POST", asks, bad, 200)
	for _, v := range []Ask{{Key: "big", Title: "Ask", RequestState: json.RawMessage(`"` + strings.Repeat("x", 4095) + `"`)}, {Key: "big", Title: "Ask", Evidence: make([]EvidenceItem, 13)}} {
		call("b", "POST", asks, string(pack(v)), 400)
	}
	q := Ask{Title: "Replacement", Key: "new", Supersedes: r.ID}
	call("b", "POST", asks, string(pack(q)), 200)
	contains(t, call("a", "GET", asks+"/"+string(r.ID), "", 200), `"mailbox":"inbox"`)
	past := time.Now().Add(-time.Hour)
	q.ExpiresAt = &past
	next := parseJSON[Receipt](t, call("a", "POST", asks, string(pack(q)), 200))
	contains(t, call("a", "GET", asks+"/"+string(r.ID), "", 200), `"close_reason":"superseded"`)
	poll := call("a", "GET", asks+"?ids="+string(next.ID), "", 200)
	contains(t, poll, `"expired":true`)
	if strings.Contains(poll, `"answer":`) {
		t.Fatal(poll)
	}
}

func TestReviseRecommendationOnly(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"q","title":"Choose","recommendation":"red","options":[{"value":"red"},{"value":"blue"},{"value":"green","recommended":true}]}`, 200))
	path := "/v2/w/asks/" + string(r.ID)
	call("a", "POST", path+"/reply", `{"body":"More context","supports_replies":true}`, 200)
	call("a", "POST", path+"/revise", `{"recommendation":"blue"}`, 200)
	th, err := s.In("w").Get(context.Background(), "w", r.ID)
	if err != nil || len(th.Ask.Options) != 3 || th.Ask.Options[0].Recommended || !th.Ask.Options[1].Recommended || !th.Ask.Options[2].Recommended {
		t.Fatal(th, err)
	}
}

func TestVersionConflictCapsEntriesSince(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	ctx := context.Background()
	r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"vc","title":"Conflict cap?","supports_replies":true}`, 200))
	humanScope := s.ForHuman("h", []WorkspaceID{"w"})
	for i := 1; i <= 60; i++ {
		if _, err := humanScope.Apply(ctx, r.ID, Event{Kind: "note", Body: fmt.Sprintf("n-%02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	raw := call("a", "POST", "/v2/w/asks/"+string(r.ID)+"/reply", `{"body":"late","version":1}`, 409)
	var resp struct {
		Error                 string  `json:"error"`
		CurrentVersion        int64   `json:"current_version"`
		EntriesSince          []Entry `json:"entries_since"`
		EntriesSinceTruncated bool    `json:"entries_since_truncated"`
	}
	resp = parseJSON[struct {
		Error                 string  `json:"error"`
		CurrentVersion        int64   `json:"current_version"`
		EntriesSince          []Entry `json:"entries_since"`
		EntriesSinceTruncated bool    `json:"entries_since_truncated"`
	}](t, raw)
	if resp.Error != "conflict" || resp.CurrentVersion != 61 || len(resp.EntriesSince) != 50 || !resp.EntriesSinceTruncated {
		t.Fatalf("unexpected 409 payload: %+v", resp)
	}
}

func TestPollReadsOneFollowUpEntry(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	ctx := context.Background()
	r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"poll","title":"Deploy?","supports_replies":true,"options":[{"label":"Now","value":"now"},{"label":"Later","value":"later"}]}`, 200))
	call("h", "POST", "/v2/w/inbox/threads/"+string(r.ID)+"/reply", `{"body":"Which build?"}`, 200)
	// Insert 300 extra notes so a full journal load would return 302 entries.
	humanScope := s.ForHuman("h", []WorkspaceID{"w"})
	for i := 0; i < 300; i++ {
		if _, err := humanScope.Apply(ctx, r.ID, Event{Kind: "note", Body: fmt.Sprintf("extra-%03d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	threads, err := s.In("w").Poll(ctx, "a", []AskID{r.AskID}, 0)
	if err != nil || len(threads) != 1 {
		t.Fatalf("Poll returned %d threads, err=%v", len(threads), err)
	}
	if len(threads[0].Entries) != 1 || threads[0].Entries[0].Body != "Which build?" {
		t.Fatalf("Poll should load only the single follow-up entry, got %d: %+v", len(threads[0].Entries), threads[0].Entries)
	}
	contains(t, call("a", "GET", "/v2/w/asks?ids="+string(r.ID), "", 200), `"pending_follow_up":{"body":"Which build?"`)
}
