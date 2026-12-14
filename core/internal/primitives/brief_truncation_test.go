package primitives

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestBriefOpenAsksUsesCurrentMailbox(t *testing.T) {
	store, ws, ask := dispositionFixture(t, "none")
	ctx := context.Background()
	id := anyStringValue(ask["id"])
	check := func(want bool) {
		t.Helper()
		brief, err := store.Brief(ctx, BriefReader{ActorID: "upkeep-agent", Kind: "agent"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		asks := brief["open_asks"].([]map[string]any)
		for _, item := range asks {
			if item["event_ref"] == "event:"+id {
				if !want {
					t.Fatalf("closed ask %s still in open_asks", id)
				}
				return
			}
		}
		if want {
			t.Fatalf("open ask %s missing from open_asks", id)
		}
	}
	check(true)
	actor := InboxMutation{ActorID: "human", ActorIsHuman: true}
	if _, _, err := store.TransitionInboxThread(ctx, actor, id, InboxTransitionInput{Op: "snooze", Until: time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	check(false)
	if _, _, err := store.TransitionInboxThread(ctx, actor, id, InboxTransitionInput{Op: "reopen"}); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err := answerDeliveryFixture(store, ask, "answered"); err != nil {
		t.Fatal(err)
	}
	if mailbox, _, _ := threadMailbox(t, ws, id); mailbox != "done" {
		t.Fatalf("mailbox = %q, want done", mailbox)
	}
	check(false)

	// Simulate an existing ask fact that still reports open despite the answer.
	if _, err := ws.DB().Exec(`UPDATE brief_asks SET state='open',response_event_id='',answered_at=NULL,responder='' WHERE ask_id=?`, id); err != nil {
		t.Fatal(err)
	}
	check(false)
}

// open_asks reads one row past its limit, so an agent doing upkeep can tell a
// full page from the whole list.
func TestBriefOpenAsksTruncationFlag(t *testing.T) {
	store, _, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	add := func(i int) {
		t.Helper()
		payload := map[string]any{"kind": "ask", "title": fmt.Sprintf("Distinct open question %03d", i), "subject_ref": card["ref"],
			"requester_actor_id": fmt.Sprintf("requester-%02d", i%7), "response_proposals": []string{"Yes", "No"}}
		if _, err := store.AppendTaskAttentionEvent(ctx, fmt.Sprintf("requester-%02d", i%7), map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])}, "payload": payload}); err != nil {
			t.Fatal(err)
		}
	}
	read := func() ([]map[string]any, map[string]bool) {
		t.Helper()
		brief, err := store.Brief(ctx, BriefReader{ActorID: "upkeep-agent", Kind: "agent"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return brief["open_asks"].([]map[string]any), brief["truncated"].(map[string]bool)
	}
	// The fixture may already hold open asks; fill exactly to the limit.
	baseline, _ := read()
	for i := len(baseline); i < BriefSectionLimit; i++ {
		add(i)
	}
	asks, truncated := read()
	if len(asks) != BriefSectionLimit || truncated["open_asks"] {
		t.Fatalf("exactly the limit must not read truncated: %d %v", len(asks), truncated)
	}
	for _, key := range []string{"fyi", "decided_for_you", "lapsed_asks"} {
		if _, ok := truncated[key]; !ok {
			t.Fatalf("truncated.%s missing: %v", key, truncated)
		}
	}
	add(BriefSectionLimit)
	asks, truncated = read()
	if len(asks) != BriefSectionLimit || !truncated["open_asks"] {
		t.Fatalf("one past the limit must read truncated with %d rows: %d %v", BriefSectionLimit, len(asks), truncated)
	}
}

func TestBriefFYITruncationAtCandidateLimit(t *testing.T) {
	store, _, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	add := func() {
		t.Helper()
		if _, err := store.AppendEvent(ctx, "requester", map[string]any{
			"type": "message_posted", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])},
			"payload": map[string]any{"kind": "fyi", "title": "Same headline", "text": "Daily update"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	for range briefFYIScan {
		add()
	}
	check := func(want bool) {
		t.Helper()
		build := briefBuild{s: store, ctx: ctx, reader: BriefReader{Kind: "human"}, now: time.Now()}
		fyi, truncated, err := build.fyi()
		if err != nil || len(fyi) != 1 || fyi[0]["repeats"] != briefFYIScan-1 || truncated != want {
			t.Fatalf("FYI = %v, truncated = %v (want %v), err = %v", fyi, truncated, want, err)
		}
	}
	check(false)
	add()
	check(true)
}
