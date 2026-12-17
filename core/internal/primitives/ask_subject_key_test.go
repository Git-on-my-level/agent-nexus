package primitives

import (
	"context"
	"errors"
	"testing"
	"time"
)

func fileKeyedAsk(t *testing.T, ctx context.Context, s *Store, actor string, card map[string]any, title string, extra map[string]any) (map[string]any, error) {
	t.Helper()
	payload := map[string]any{"subject_ref": card["ref"], "requester_actor_id": actor, "kind": "ask", "title": title, "response_proposals": []string{"Merge", "Wait"}}
	for k, v := range extra {
		payload[k] = v
	}
	return s.AppendTaskAttentionEvent(ctx, actor, map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])}, "payload": payload})
}

// One open ask per subject_key, whatever the title, card or requester. A
// superseding ask and another key file normally; a bad key is rejected.
func TestSubjectKeyCoalescesOntoTheOpenAsk(t *testing.T) {
	t.Parallel()
	s, _, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	const key = "github:pr:owner/repo#119"
	first, err := fileKeyedAsk(t, ctx, s, "requester", card, "Merge the billing fix?", map[string]any{"subject_key": "  " + key + " "})
	if err != nil {
		t.Fatal(err)
	}
	if got := asMapValue(first["payload"])["subject_key"]; got != key {
		t.Fatalf("stored key = %v, want trimmed %s", got, key)
	}
	other, err := s.CreateWork(ctx, "requester", "", map[string]any{"title": "Another initiative", "phase": "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	otherCard, err := s.GetBoardCard(ctx, "", anyStringValue(other["id"]))
	if err != nil {
		t.Fatal(err)
	}
	var duplicate *DuplicateAskError
	for name, try := range map[string]func() (map[string]any, error){
		"other title": func() (map[string]any, error) {
			return fileKeyedAsk(t, ctx, s, "requester", card, "Ship PR 119 now?", map[string]any{"subject_key": key})
		},
		"other card": func() (map[string]any, error) {
			return fileKeyedAsk(t, ctx, s, "requester", otherCard, "Merge?", map[string]any{"subject_key": key})
		},
		"other requester": func() (map[string]any, error) {
			return fileKeyedAsk(t, ctx, s, "reviewer", card, "Merge it?", map[string]any{"subject_key": key})
		},
		"again": func() (map[string]any, error) {
			return fileKeyedAsk(t, ctx, s, "requester", card, "Merge again?", map[string]any{"subject_key": key, "again": true})
		},
	} {
		if _, err = try(); !errors.As(err, &duplicate) || duplicate.AskID != anyStringValue(first["id"]) || duplicate.SubjectKey != key {
			t.Fatalf("%s: want coalesce onto %v, got %v", name, first["id"], err)
		}
	}
	if _, err = fileKeyedAsk(t, ctx, s, "requester", card, "Merge the docs fix?", map[string]any{"subject_key": "github:pr:owner/repo#120"}); err != nil {
		t.Fatalf("another key must file: %v", err)
	}
	if _, err = fileKeyedAsk(t, ctx, s, "requester", card, "Merge the unkeyed fix?", nil); err != nil {
		t.Fatalf("an ask without a key must file: %v", err)
	}
	revised, err := fileKeyedAsk(t, ctx, s, "requester", card, "Merge the billing fix after rebase?", map[string]any{"subject_key": key, "supersedes": "event:" + anyStringValue(first["id"])})
	if err != nil {
		t.Fatalf("a superseding ask must file: %v", err)
	}
	for _, bad := range []any{"no-namespace", "github:pr:has space", 42, "Upper:case"} {
		if _, err = fileKeyedAsk(t, ctx, s, "requester", card, "Bad key?", map[string]any{"subject_key": bad}); !errors.Is(err, ErrInvalidWorkRequest) {
			t.Fatalf("key %v: want invalid request, got %v", bad, err)
		}
	}
	ids, err := s.OpenAsksBySubjectKey(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	// The superseded ask is withdrawn by the server handler, not the store, so
	// both may be open here; the newest comes first.
	if len(ids) == 0 || ids[0] != anyStringValue(revised["id"]) {
		t.Fatalf("open asks by key = %v, want newest %v first", ids, revised["id"])
	}
	if none, err := s.OpenAsksBySubjectKey(ctx, "loop:never-filed"); err != nil || len(none) != 0 {
		t.Fatalf("unknown key = %v %v", none, err)
	}
}

// Keyed asks on a shared card are flagged possibly_moot only by a decision
// note that cites their key (or the ask); an unrelated decision never flags
// them, even when the keyed ask is the card's only open ask.
func TestSubjectKeyScopesDecisionMoot(t *testing.T) {
	ctx, store, done, card := decisionMootFixture(t)
	defer done()
	ref := workString(card["ref"])
	file := func(key string) string {
		t.Helper()
		ask, err := store.AppendEvent(ctx, "agent-1", map[string]any{
			"type": "human_attention_requested", "summary": "Merge " + key + "?", "refs": []string{ref},
			"payload": map[string]any{"kind": "ask", "title": "Merge " + key + "?", "requester_actor_id": "agent-1", "subject_ref": ref, "subject_key": key},
		})
		if err != nil {
			t.Fatal(err)
		}
		return workString(ask["id"])
	}
	decideWith := func(evidence []string, refs ...string) {
		t.Helper()
		time.Sleep(5 * time.Millisecond)
		idRef := "card:" + workString(card["id"])
		payload := map[string]any{"kind": "card_message", "text": "Decided", "subject_ref": idRef, "subject_kind": "card", "subject_id": workString(card["id"]), "decided_by": "ada"}
		if len(evidence) > 0 {
			payload["evidence_refs"] = evidence
		}
		if _, err := store.AppendEvent(ctx, "owner", map[string]any{
			"type": "message_posted", "thread_id": workString(card["thread_id"]),
			"refs":    append([]string{idRef, "thread:" + workString(card["thread_id"])}, refs...),
			"payload": payload,
		}); err != nil {
			t.Fatal(err)
		}
	}
	decide := func(refs ...string) { t.Helper(); decideWith(nil, refs...) }
	flags := func(ids ...string) map[string]PossiblyMoot {
		t.Helper()
		var candidates []DecisionMootCandidate
		for _, id := range ids {
			candidates = append(candidates, DecisionMootCandidate{Key: id, AskID: id, SubjectRef: ref})
		}
		out, err := store.DecisionMoot(ctx, candidates)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	sole := file("github:pr:owner/repo#119")
	time.Sleep(5 * time.Millisecond)
	decide()
	if got := flags(sole); got[sole].Flagged {
		t.Fatalf("an unrelated card decision flagged the card's only keyed ask: %+v", got)
	}
	other := file("multica:SCA-9426")
	decide("github:pr:owner/repo#119")
	got := flags(sole, other)
	if !got[sole].Flagged || got[sole].Code != subjectDecidedCode {
		t.Fatalf("a note citing the key must flag its ask: %+v", got)
	}
	if got[other].Flagged {
		t.Fatalf("a note citing another key flagged this ask: %+v", got)
	}
	decide("event:" + other)
	if got = flags(other); !got[other].Flagged {
		t.Fatalf("citing the ask itself still flags a keyed ask: %+v", got)
	}
	// anx note --decided-by <human> --evidence <key>: the CLI's path, since
	// event refs only accept the contract's typed-ref prefixes.
	third := file("loop:loop-audit")
	decideWith([]string{"loop:loop-audit"})
	if got = flags(third); !got[third].Flagged || got[third].Code != subjectDecidedCode {
		t.Fatalf("a note citing the key as evidence must flag its ask: %+v", got)
	}
}

// An approval that names only the action to approve gets a decline option
// instead of being filed as a tell, and still needs a brief.
func TestApprovalPairsDeclineAndNeedsBrief(t *testing.T) {
	t.Parallel()
	s, _, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	approval := map[string]any{"kind": "approval", "response_proposals": []string{"Merge Git-on-my-level/multica#119"},
		"recommendation": map[string]any{"action": "Merge Git-on-my-level/multica#119", "why": "It reverts only the broken rounding and CI passed."}}
	var lint *AskLintError
	if _, err := fileKeyedAsk(t, ctx, s, "requester", card, "Approve the billing fix merge?", approval); !errors.As(err, &lint) || !lint.Result.Blocked {
		t.Fatalf("an approval without situation and impact must be rejected, got %v", err)
	}
	approval["situation"] = "Checkout fails for 3% of EU cards since Monday."
	approval["impact"] = "About 40 orders a day fail until the fix ships."
	filed, err := fileKeyedAsk(t, ctx, s, "requester", card, "Approve the billing fix merge?", approval)
	if err != nil {
		t.Fatal(err)
	}
	payload := asMapValue(filed["payload"])
	if filed["type"] != "human_attention_requested" {
		t.Fatalf("approval was filed as %v", filed["type"])
	}
	proposals, _ := normalizeStringSlice(payload["response_proposals"])
	if len(proposals) != 2 || proposals[1] != ApprovalDeclineOption {
		t.Fatalf("proposals = %v, want the action and %q", proposals, ApprovalDeclineOption)
	}
	alts, _ := payload["alternatives"].([]any)
	if len(alts) != 1 || asMapValue(alts[0])["action"] != ApprovalDeclineOption {
		t.Fatalf("alternatives = %v", payload["alternatives"])
	}
}
