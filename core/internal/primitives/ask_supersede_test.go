package primitives

import (
	"context"
	"errors"
	"testing"
)

func requireAskStatus(t *testing.T, s *Store, ask map[string]any, status, supersededBy string) {
	t.Helper()
	out, err := s.AskOutcome(context.Background(), "event:"+anyStringValue(ask["id"]))
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != status || anyStringValue(out["superseded_by"]) != supersededBy {
		t.Fatalf("status=%v superseded_by=%v, want %s %q", out["status"], out["superseded_by"], status, supersededBy)
	}
}

func TestSupersedeClosesOwnOpenAskWithPointer(t *testing.T) {
	t.Parallel()
	s, _, card, first := askDeliveryFixture(t)
	ctx := context.Background()
	// The CLI may name the ask by handle ref rather than event id.
	next, err := fileKeyedAsk(t, ctx, s, "requester", card, "Proceed after the rebase?", map[string]any{"supersedes": first["ref"]})
	if err != nil {
		t.Fatal(err)
	}
	nextRef := "event:" + anyStringValue(next["id"])
	if got := asMapValue(next["payload"])["supersedes"]; got != "event:"+anyStringValue(first["id"]) {
		t.Fatalf("supersedes stored as %v", got)
	}
	requireAskStatus(t, s, first, "withdrawn", nextRef)
	requireAskStatus(t, s, next, "open", "")
	var status, summary string
	if err = s.db.QueryRowContext(ctx, `SELECT json_extract(e.payload_json,'$.payload.status'),json_extract(e.payload_json,'$.summary') FROM events e JOIN human_attention_request_resolutions r ON r.resolution_event_id=e.id WHERE r.request_event_id=?`, first["id"]).Scan(&status, &summary); err != nil || status != "superseded" {
		t.Fatalf("lifecycle record status=%q summary=%q err=%v", status, summary, err)
	}
	// Superseding a closed ask again files normally and keeps the first pointer.
	if _, err = fileKeyedAsk(t, ctx, s, "requester", card, "Proceed after the second rebase?", map[string]any{"supersedes": first["ref"]}); err != nil {
		t.Fatal(err)
	}
	requireAskStatus(t, s, first, "withdrawn", nextRef)
}

func TestSupersedeKeepsAnsweredAsk(t *testing.T) {
	t.Parallel()
	for _, outcome := range []string{"answered", "needs_context"} {
		t.Run(outcome, func(t *testing.T) {
			s, _, card, first := askDeliveryFixture(t)
			if _, err := answerDeliveryFixture(s, first, outcome); err != nil {
				t.Fatal(err)
			}
			next, err := fileKeyedAsk(t, context.Background(), s, "requester", card, "Proceed after the rebase?", map[string]any{"supersedes": first["ref"]})
			if err != nil {
				t.Fatal(err)
			}
			requireAskStatus(t, s, first, outcome, "")
			requireAskStatus(t, s, next, "open", "")
		})
	}
}

// Another requester's ask closes only for the same subject_key on the same
// card, named explicitly.
func TestSupersedeAcrossRequestersNeedsSameDecision(t *testing.T) {
	t.Parallel()
	s, _, card, unkeyed := askDeliveryFixture(t)
	ctx := context.Background()
	const key = "github:pr:owner/repo#119"
	keyed, err := fileKeyedAsk(t, ctx, s, "requester", card, "Merge the billing fix?", map[string]any{"subject_key": key})
	if err != nil {
		t.Fatal(err)
	}
	ref := "event:" + anyStringValue(keyed["id"])
	if _, err = fileKeyedAsk(t, ctx, s, "reviewer", card, "Take over the plan?", map[string]any{"supersedes": "event:" + anyStringValue(unkeyed["id"])}); err != nil {
		t.Fatal(err)
	}
	requireAskStatus(t, s, unkeyed, "open", "")
	if _, err = fileKeyedAsk(t, ctx, s, "reviewer", card, "Merge the docs fix?", map[string]any{"subject_key": "github:pr:owner/repo#120", "supersedes": ref}); err != nil {
		t.Fatal(err)
	}
	requireAskStatus(t, s, keyed, "open", "")

	work, err := s.CreateWork(ctx, "reviewer", "", map[string]any{"title": "Another initiative", "phase": "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	otherCard, err := s.GetBoardCard(ctx, "", anyStringValue(work["id"]))
	if err != nil {
		t.Fatal(err)
	}
	var duplicate *DuplicateAskError
	if _, err = fileKeyedAsk(t, ctx, s, "reviewer", otherCard, "Merge it from here?", map[string]any{"subject_key": key, "supersedes": ref}); !errors.As(err, &duplicate) || duplicate.AskID != anyStringValue(keyed["id"]) {
		t.Fatalf("another card must coalesce onto the open ask, got %v", err)
	}
	next, err := fileKeyedAsk(t, ctx, s, "reviewer", card, "Merge the billing fix after rebase?", map[string]any{"subject_key": key, "supersedes": ref})
	if err != nil {
		t.Fatal(err)
	}
	requireAskStatus(t, s, keyed, "withdrawn", "event:"+anyStringValue(next["id"]))
}

func TestSupersedeIsAtomicWithFiling(t *testing.T) {
	t.Parallel()
	s, ws, card, first := askDeliveryFixture(t)
	if _, err := ws.DB().Exec(`CREATE TRIGGER fail_supersede BEFORE INSERT ON events WHEN NEW.type='human_attention_withdrawn' BEGIN SELECT RAISE(ABORT,'withdrawal rejected'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := fileKeyedAsk(t, context.Background(), s, "requester", card, "Proceed after the rebase?", map[string]any{"supersedes": first["ref"]}); err == nil {
		t.Fatal("expected the filing to roll back")
	}
	var asks int
	if err := ws.DB().QueryRow(`SELECT count(*) FROM events WHERE type='human_attention_requested'`).Scan(&asks); err != nil || asks != 1 {
		t.Fatalf("asks=%d err=%v, want only the original", asks, err)
	}
	requireAskStatus(t, s, first, "open", "")
}

func TestSupersedeIgnoresUnknownAskAndFyi(t *testing.T) {
	t.Parallel()
	s, _, card, first := askDeliveryFixture(t)
	ctx := context.Background()
	if _, err := fileKeyedAsk(t, ctx, s, "requester", card, "Proceed with an unknown ref?", map[string]any{"supersedes": "event:never-filed"}); err != nil {
		t.Fatal(err)
	}
	// One option files as an fyi, which replaces no question.
	if _, err := fileKeyedAsk(t, ctx, s, "requester", card, "Proceeding", map[string]any{"supersedes": first["ref"], "response_proposals": []string{"Proceed"}}); err != nil {
		t.Fatal(err)
	}
	requireAskStatus(t, s, first, "open", "")
}

func TestSupersedeFromBatchMember(t *testing.T) {
	t.Parallel()
	s, _, card, first := askDeliveryFixture(t)
	member := func(title string, extra map[string]any) map[string]any {
		payload := map[string]any{"subject_ref": card["ref"], "requester_actor_id": "requester", "kind": "ask", "title": title, "response_proposals": []string{"Merge", "Wait"}}
		for k, v := range extra {
			payload[k] = v
		}
		return map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])}, "payload": payload}
	}
	out, _, err := s.AppendTaskAttentionEventBatch(context.Background(), "requester", "", "", []map[string]any{
		member("Merge the refund?", map[string]any{"supersedes": first["ref"]}), member("Add the vendor?", nil)})
	if err != nil {
		t.Fatal(err)
	}
	requireAskStatus(t, s, first, "withdrawn", "event:"+anyStringValue(out["events"].([]map[string]any)[0]["id"]))
}

func TestAskSupersededByReadsOldAndNewRecords(t *testing.T) {
	for want, payload := range map[string]map[string]any{
		"event:new": {"reason": "Superseded by event:new", "superseded_by": "event:new"},
		"event:old": {"reason": "Superseded by event:old"},
		"":          {"reason": "No longer needed"},
	} {
		if got := AskSupersededBy(payload); got != want {
			t.Errorf("%v = %q, want %q", payload, got, want)
		}
	}
}
