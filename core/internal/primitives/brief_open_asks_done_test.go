package primitives

import (
	"context"
	"testing"
	"time"
)

// An ask whose inbox thread was resolved to the done mailbox is not waiting on
// the human, so orient's open_asks must drop it, whichever way the thread got
// there, and show it again when the thread is reopened.
func TestBriefOpenAsksSkipResolvedInboxThreads(t *testing.T) {
	store, _, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	file := func(requester, title string) string {
		t.Helper()
		payload := map[string]any{"kind": "ask", "title": title, "subject_ref": card["ref"], "requester_actor_id": requester, "response_proposals": []string{"Yes", "No"}}
		event, err := store.AppendTaskAttentionEvent(ctx, requester, map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])}, "payload": payload})
		if err != nil {
			t.Fatal(err)
		}
		return anyStringValue(event["id"])
	}
	listed := func() map[string]bool {
		t.Helper()
		brief, err := store.Brief(ctx, BriefReader{ActorID: "upkeep-agent", Kind: "agent"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, item := range brief["open_asks"].([]map[string]any) {
			out[anyStringValue(item["event_ref"])] = true
		}
		return out
	}
	settled := file("requester-a", "Approve the bucket permission for the staging role?")
	dismissed := file("requester-b", "Decouple the billing replay from the ramp?")
	pending := file("requester-c", "Which basis judges the conversion goal?")
	before := listed()
	for _, id := range []string{settled, dismissed, pending} {
		if !before["event:"+id] {
			t.Fatalf("open ask %s missing before resolve: %v", id, before)
		}
	}

	// The requester settles its own ask with a resolving reply, as agents do
	// after the human answered somewhere else.
	if _, _, err := store.ReplyInboxThread(ctx, InboxMutation{ActorID: "requester-a", ActorDisplay: "Requester A", RequestScope: "test", RequestKey: "settle", RequestHash: "settle"}, settled, InboxReplyInput{Body: "Approved in chat and applied.", Resolve: true}); err != nil {
		t.Fatal(err)
	}
	// The human resolves another thread from the Inbox.
	human := InboxMutation{ActorID: "human", ActorDisplay: "Human", ActorIsHuman: true, RequestScope: "test", RequestKey: "resolve", RequestHash: "resolve"}
	if _, _, err := store.TransitionInboxThread(ctx, human, dismissed, InboxTransitionInput{Op: "resolve", Reason: "Handled"}); err != nil {
		t.Fatal(err)
	}
	after := listed()
	if after["event:"+settled] || after["event:"+dismissed] {
		t.Fatalf("asks on done threads still counted open: %v", after)
	}
	if !after["event:"+pending] {
		t.Fatalf("unresolved ask dropped: %v", after)
	}

	// Resolving never answers the proposal: reopening brings it back.
	human.RequestKey, human.RequestHash = "reopen", "reopen"
	if _, _, err := store.TransitionInboxThread(ctx, human, dismissed, InboxTransitionInput{Op: "reopen"}); err != nil {
		t.Fatal(err)
	}
	if reopened := listed(); !reopened["event:"+dismissed] {
		t.Fatalf("reopened ask missing: %v", reopened)
	}
}
