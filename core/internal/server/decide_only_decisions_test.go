package server

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"agent-nexus-core/internal/primitives"
)

// One question is one Decide row; a standing ruling answers a covered ask
// without a row; "not a decision" turns the next copy into an fyi; and any
// agent may retire a stale ask, which the asker then reads in its brief.
func TestDecideHoldsOnlyDecisions(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	ctx := context.Background()
	store := env.primitiveStore.(*primitives.Store)
	asker := seedNotificationTestAgent(t, env, "decide.asker")
	tender := seedNotificationTestAgent(t, env, "decide.tender")
	human := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "decide-human", "decide-human-actor", "decide-human", "decide-human-token")
	work, err := store.CreateWork(ctx, asker.ActorID, "", map[string]any{"title": "Decide subject", "phase": "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := store.GetBoardCard(ctx, "", anyString(work["id"]))
	if err != nil {
		t.Fatal(err)
	}
	file := func(title string, extra map[string]any) (int, map[string]any) {
		t.Helper()
		payload := map[string]any{"kind": "ask", "title": title, "requester_actor_id": asker.ActorID, "subject_ref": card["ref"], "response_proposals": []any{"Yes", "No"}, "situation": "The nightly report ran."}
		for k, v := range extra {
			payload[k] = v
		}
		return hostHTTP(t, "POST", env.server.URL+"/events", asker.AccessToken, map[string]any{"actor_id": asker.ActorID, "event": map[string]any{
			"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyString(card["ref"]), "thread:" + anyString(card["thread_id"])}, "summary": title,
			"provenance": map[string]any{"sources": []string{"actor_statement:test"}}, "payload": payload}})
	}
	brief := func(token string) map[string]any {
		t.Helper()
		status, p := hostHTTP(t, "GET", env.server.URL+"/brief", token, nil)
		hostStatus(t, status, 200, p)
		return p
	}

	status, first := file("Rerun the counts-only diagnostic?", nil)
	hostStatus(t, status, 201, first)
	firstID := anyString(first["event"].(map[string]any)["id"])
	status, repeat := file("rerun the counts only diagnostic", nil)
	hostStatus(t, status, 200, repeat)
	if repeat["deduplicated"] != true || anyString(repeat["event"].(map[string]any)["id"]) != firstID {
		t.Fatalf("a repeat must return the open ask: %v", repeat)
	}
	if got := len(brief(human.AccessToken)["decisions"].([]any)); got != 1 {
		t.Fatalf("decisions=%d, want 1", got)
	}

	// Superseding closes the old ask instead of leaving two rows.
	status, replacement := file("Rerun the counts-only diagnostic twice?", map[string]any{"supersedes": "event:" + firstID})
	hostStatus(t, status, 201, replacement)
	replacementID := anyString(replacement["event"].(map[string]any)["id"])
	decisions := brief(human.AccessToken)["decisions"].([]any)
	if len(decisions) != 1 || anyString(decisions[0].(map[string]any)["event_ref"]) != "event:"+replacementID {
		t.Fatalf("supersede must leave only the new ask: %v", decisions)
	}

	// Any agent may retire a stale ask; the asker reads why in its brief.
	status, retired := hostHTTP(t, "POST", env.server.URL+"/asks/"+url.PathEscape("event:"+replacementID)+"/retire", tender.AccessToken, map[string]any{"request_key": "tend-1", "reason": "The diagnostic already ran.", "evidence": []string{anyString(card["ref"])}})
	hostStatus(t, status, 200, retired)
	returned := brief(asker.AccessToken)["returned_to_you"].([]any)
	if len(returned) != 1 || anyString(returned[0].(map[string]any)["reason"]) != "The diagnostic already ran." {
		t.Fatalf("returned_to_you=%v", returned)
	}
	if by := returned[0].(map[string]any)["returned_by"].(map[string]any); anyString(by["id"]) != tender.ActorID {
		t.Fatalf("returned_by=%v", by)
	}

	// An agent cannot make a ruling; a human can, and it answers the next ask.
	status, p := hostHTTP(t, "POST", env.server.URL+"/rulings", asker.AccessToken, map[string]any{"ask_ref": "event:" + firstID, "kind": "answer", "answer": "Yes, counts-only reruns never need me."})
	hostStatus(t, status, 403, p)
	status, p = hostHTTP(t, "POST", env.server.URL+"/rulings", human.AccessToken, map[string]any{"ask_ref": "event:" + firstID, "kind": "answer", "answer": "Yes, counts-only reruns never need me."})
	hostStatus(t, status, 201, p)
	rulingID := anyString(p["ruling"].(map[string]any)["id"])
	status, covered := file("Rerun the counts-only diagnostic?", nil)
	hostStatus(t, status, 200, covered)
	if covered["answered_by_ruling"] != true || anyString(covered["ruling"].(map[string]any)["answer"]) != "Yes, counts-only reruns never need me." {
		t.Fatalf("a covered ask must return the ruling: %v", covered)
	}
	status, list := hostHTTP(t, "GET", env.server.URL+"/rulings", asker.AccessToken, nil)
	hostStatus(t, status, 200, list)
	if rulings := list["rulings"].([]any); len(rulings) != 1 || rulings[0].(map[string]any)["uses"].(float64) != 1 {
		t.Fatalf("rulings=%v", list)
	}
	// A retry with the same request key replays the first response and counts
	// the use once.
	retry := map[string]any{"actor_id": asker.ActorID, "request_key": "covered-retry", "event": map[string]any{
		"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyString(card["ref"]), "thread:" + anyString(card["thread_id"])}, "summary": "Rerun the counts-only diagnostic?",
		"provenance": map[string]any{"sources": []string{"actor_statement:test"}},
		"payload":    map[string]any{"kind": "ask", "title": "Rerun the counts-only diagnostic?", "requester_actor_id": asker.ActorID, "subject_ref": card["ref"], "response_proposals": []any{"Yes", "No"}}}}
	for i := 0; i < 2; i++ {
		status, p = hostHTTP(t, "POST", env.server.URL+"/events", asker.AccessToken, retry)
		hostStatus(t, status, 200, p)
		if p["answered_by_ruling"] != true {
			t.Fatalf("retry %d: %v", i, p)
		}
	}
	status, list = hostHTTP(t, "GET", env.server.URL+"/rulings", asker.AccessToken, nil)
	if list["rulings"].([]any)[0].(map[string]any)["uses"].(float64) != 2 {
		t.Fatalf("a retried covered ask must count once: %v", list)
	}
	// --again reaches the human even when a ruling exists: the facts changed.
	status, again := file("Rerun the counts-only diagnostic?", map[string]any{"again": true})
	hostStatus(t, status, 201, again)
	status, p = hostHTTP(t, "POST", env.server.URL+"/rulings/"+rulingID+"/revoke", human.AccessToken, map[string]any{})
	hostStatus(t, status, 200, p)

	// A not_a_decision ruling is scoped to the requester and exact title.
	digestTitle := "Daily digest 2026-11-12: change any priorities?"
	status, digest := file(digestTitle, nil)
	hostStatus(t, status, 201, digest)
	digestID := anyString(digest["event"].(map[string]any)["id"])
	// A ruling is made from an ask the human has dealt with, never an open one.
	status, p = hostHTTP(t, "POST", env.server.URL+"/rulings", human.AccessToken, map[string]any{"ask_ref": "event:" + digestID, "kind": "not_a_decision"})
	hostStatus(t, status, 409, p)
	status, p = hostHTTP(t, "POST", env.server.URL+"/asks/"+url.PathEscape("event:"+digestID)+"/retire", human.AccessToken, map[string]any{"request_key": "send-back", "reason": "Not a decision: this is information, not a choice.", "evidence": []string{"event:" + digestID}})
	hostStatus(t, status, 200, p)
	status, p = hostHTTP(t, "POST", env.server.URL+"/rulings", human.AccessToken, map[string]any{"ask_ref": "event:" + digestID, "kind": "not_a_decision"})
	hostStatus(t, status, 201, p)
	notADecisionID := p["ruling"].(map[string]any)["id"]

	before := len(brief(human.AccessToken)["decisions"].([]any))
	// The next date is a different title now that digit folding is gone.
	status, next := file("Daily digest 2026-11-13: change any priorities?", nil)
	hostStatus(t, status, http.StatusCreated, next)
	nextEvent := next["event"].(map[string]any)
	if next["redirected"] != nil || nextEvent["type"] != "human_attention_requested" || nextEvent["payload"].(map[string]any)["kind"] != "ask" {
		t.Fatalf("the next digest must file a new ask: %v", next)
	}
	if got := len(brief(human.AccessToken)["decisions"].([]any)); got != before+1 {
		t.Fatalf("decisions grew from %d to %d, want %d", before, got, before+1)
	}

	status, told := file(digestTitle, nil)
	hostStatus(t, status, http.StatusCreated, told)
	toldEvent := told["event"].(map[string]any)
	if told["redirected"] != "tell" || toldEvent["type"] != "message_posted" || toldEvent["payload"].(map[string]any)["redirected_by_ruling"] != "ruling:"+anyString(notADecisionID) {
		t.Fatalf("the matching digest must be redirected by its ruling: %v", told)
	}
	after := brief(human.AccessToken)
	if got := len(after["decisions"].([]any)); got != before+1 {
		t.Fatalf("redirect changed the decision count to %d, want %d", got, before+1)
	}
	fyi := after["fyi"].([]any)
	if len(fyi) != 1 || anyString(fyi[0].(map[string]any)["title"]) != digestTitle || anyString(fyi[0].(map[string]any)["text"]) != "The nightly report ran." {
		t.Fatalf("fyi=%v", fyi)
	}
}

func TestCreateStandingRulingIdempotency(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	ctx := context.Background()
	store := env.primitiveStore.(*primitives.Store)
	asker := seedNotificationTestAgent(t, env, "ruling.asker")
	human := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "ruling-human", "ruling-human-actor", "ruling-human", "ruling-human-token")
	work, err := store.CreateWork(ctx, asker.ActorID, "", map[string]any{"title": "Calibration", "phase": "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := store.GetBoardCard(ctx, "", anyString(work["id"]))
	if err != nil {
		t.Fatal(err)
	}
	file := func(title string) (int, map[string]any) {
		return hostHTTP(t, "POST", env.server.URL+"/events", asker.AccessToken, map[string]any{"actor_id": asker.ActorID, "event": map[string]any{
			"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyString(card["ref"]), "thread:" + anyString(card["thread_id"])}, "summary": title,
			"provenance": map[string]any{"sources": []string{"actor_statement:test"}},
			"payload":    map[string]any{"kind": "ask", "title": title, "requester_actor_id": asker.ActorID, "subject_ref": card["ref"], "response_proposals": []any{"Yes", "No"}}}})
	}
	status, ask := file("Rerun calibration?")
	hostStatus(t, status, 201, ask)
	askID := anyString(ask["event"].(map[string]any)["id"])
	status, resp := hostHTTP(t, "POST", env.server.URL+"/asks/"+url.PathEscape("event:"+askID)+"/retire", human.AccessToken, map[string]any{"request_key": "retire-ruling-ask", "reason": "Settled.", "evidence": []string{anyString(card["ref"])}})
	hostStatus(t, status, 200, resp)

	// First ruling commits under ruling-key-1.
	status, first := hostHTTP(t, "POST", env.server.URL+"/rulings", human.AccessToken, map[string]any{"ask_ref": "event:" + askID, "kind": "answer", "answer": "First answer.", "idempotency_key": "ruling-key-1"})
	hostStatus(t, status, 201, first)
	firstID := anyString(first["ruling"].(map[string]any)["id"])

	// A newer ruling replaces it under ruling-key-2.
	status, newer := hostHTTP(t, "POST", env.server.URL+"/rulings", human.AccessToken, map[string]any{"ask_ref": "event:" + askID, "kind": "answer", "answer": "Updated answer.", "idempotency_key": "ruling-key-2"})
	hostStatus(t, status, 201, newer)

	// Retrying ruling-key-1 replays first without revoking newer.
	status, replayed := hostHTTP(t, "POST", env.server.URL+"/rulings", human.AccessToken, map[string]any{"ask_ref": "event:" + askID, "kind": "answer", "answer": "First answer.", "idempotency_key": "ruling-key-1"})
	hostStatus(t, status, 201, replayed)
	if anyString(replayed["ruling"].(map[string]any)["id"]) != firstID {
		t.Fatalf("replayed ruling id = %v, want %s", replayed, firstID)
	}

	// Reusing ruling-key-1 with a different body returns 409 idempotency_conflict.
	status, conflict := hostHTTP(t, "POST", env.server.URL+"/rulings", human.AccessToken, map[string]any{"ask_ref": "event:" + askID, "kind": "answer", "answer": "Different answer.", "idempotency_key": "ruling-key-1"})
	hostStatus(t, status, 409, conflict)
	if errObj, _ := conflict["error"].(map[string]any); anyString(errObj["code"]) != "idempotency_conflict" {
		t.Fatalf("conflict=%v", conflict)
	}

	// The newer ruling must still be the active one answering subsequent asks.
	status, covered := file("Rerun calibration?")
	hostStatus(t, status, 200, covered)
	if covered["answered_by_ruling"] != true || anyString(covered["ruling"].(map[string]any)["answer"]) != "Updated answer." {
		t.Fatalf("newer ruling must stay active after stale replay: %v", covered)
	}
}
