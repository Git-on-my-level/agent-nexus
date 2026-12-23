package server

import "testing"

func TestAskSupersedeAndStructuredLintOverHTTP(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "")
	f := newAskPolicyFixture(t)
	file := func(who lockoutPrincipalSeed, title string, fields map[string]any, status int) map[string]any {
		t.Helper()
		return f.request(t, who, "POST", "/events", map[string]any{"event": f.ask(who, title, fields)}, status)
	}
	codes := func(lint map[string]any) map[string]map[string]any {
		out := map[string]map[string]any{}
		findings, _ := lint["findings"].([]any)
		for _, raw := range findings {
			finding := raw.(map[string]any)
			out[anyString(finding["code"])] = finding
		}
		return out
	}
	crammed := map[string]any{"situation": "Issue #610 lists both."}
	first := file(f.agent, "Refund the customer? Hire the vendor?", crammed, 201)
	found := codes(nestedPolicyMap(first, "ask_lint"))
	for _, code := range []string{"multiple_decisions", "named_source_without_link", "missing_recommendation"} {
		if found[code]["level"] != "warn" || found[code]["message"] == "" || found[code]["fix"] == nil {
			t.Fatalf("%s = %v in %v", code, found[code], first)
		}
	}
	firstID := anyString(nestedPolicyMap(first, "event")["id"])
	next := file(f.agent, "Refund the customer?", map[string]any{"situation": "They were charged twice.", "supersedes": "event:" + firstID,
		"recommendation": map[string]any{"action": "Refund $40", "why": "It was our error."}}, 201)
	nextRef := "event:" + anyString(nestedPolicyMap(next, "event")["id"])
	outcome := f.request(t, f.agent, "GET", "/asks/event:"+firstID, nil, 200)
	if outcome["status"] != "withdrawn" || outcome["superseded_by"] != nextRef {
		t.Fatalf("outcome = %v, want superseded_by %s", outcome, nextRef)
	}

	// Clients cannot forge the pointer through an ordinary withdrawal.
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": map[string]any{"type": "human_attention_withdrawn", "thread_id": f.thread, "summary": "Withdraw",
		"refs": []string{nextRef}, "provenance": map[string]any{"sources": []string{"inferred"}},
		"payload": map[string]any{"request_event_id": nextRef[len("event:"):], "request_event_ref": nextRef, "withdrawn_by_actor_id": f.agent.ActorID, "reason": "Done", "superseded_by": "event:" + firstID}}}, 201)
	if outcome = f.request(t, f.agent, "GET", "/asks/"+nextRef, nil, 200); outcome["status"] != "withdrawn" || outcome["superseded_by"] != nil {
		t.Fatalf("forged pointer accepted: %v", outcome)
	}

	// Strict mode is opt-in and rejects the same ask.
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": map[string]any{"schema": 1, "lint": map[string]any{"mode": "warn", "quality": "enforce"}}}, 200)
	rejected := file(f.agent, "Refund the customer? Hire the second vendor?", crammed, 422)
	if found = codes(nestedPolicyMap(nestedPolicyMap(rejected, "error"), "ask_lint")); found["multiple_decisions"]["level"] != "enforce" {
		t.Fatalf("strict findings = %v", rejected)
	}
}
