package server

import (
	"strings"
	"testing"

	"agent-nexus-core/internal/primitives"
)

// An adapter files about a pull request twice and then closes the ask by key
// once it merges, without tracking the ask id.
func TestAskSubjectKeyCoalesceAndRetireHTTP(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "off")
	f := newAskPolicyFixture(t)
	const key = "github:pr:owner/repo#119"
	brief := map[string]any{"subject_key": key, "situation": "The billing fix is ready.", "impact": "EU checkouts keep failing until it merges."}
	first := f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Merge the billing fix?", brief)}, 201)
	askID := anyString(nestedPolicyMap(first, "event")["id"])
	again := f.request(t, f.other, "POST", "/events", map[string]any{"event": f.ask(f.other, "Ship PR 119?", brief)}, 200)
	if again["deduplicated"] != true || again["deduplicated_by"] != "subject_key" || anyString(nestedPolicyMap(again, "event")["id"]) != askID {
		t.Fatalf("second filing did not coalesce onto %s: %v", askID, again)
	}

	retire := map[string]any{"subject_key": key, "reason": "The pull request merged.", "evidence": []string{"https://github.com/owner/repo/pull/119"}, "request_key": "merge-119"}
	f.request(t, f.agent, "POST", "/asks/retire", map[string]any{"subject_key": "bad key", "reason": "x", "evidence": []string{"x"}, "request_key": "k"}, 400)
	f.request(t, f.agent, "POST", "/asks/retire", map[string]any{"subject_key": key, "request_key": "k"}, 400)
	out := f.request(t, f.agent, "POST", "/asks/retire", retire, 200)
	retired, _ := out["retired"].([]any)
	if out["retired_count"] != float64(1) || len(retired) != 1 || anyString(retired[0].(map[string]any)["ask_id"]) != "event:"+askID {
		t.Fatalf("retire by key: %v", out)
	}
	if status := anyString(retired[0].(map[string]any)["status"]); status != "withdrawn_as_stale" {
		t.Fatalf("retired status = %s", status)
	}
	// Nothing open: an idempotent success, from a retry or a second adapter.
	if out = f.request(t, f.other, "POST", "/asks/retire", retire, 200); out["retired_count"] != float64(0) {
		t.Fatalf("retry retired again: %v", out)
	}
	// A retired key is free again: a new decision about it files normally.
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Revert the billing fix?", brief)}, 201)
}

// Placeholder boilerplate is rejected by default with guidance; --force
// --reason (authoring_override_reason) is the recorded escape hatch.
func TestAskPlaceholderBriefRejectedHTTP(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "off")
	f := newAskPolicyFixture(t)
	slop := map[string]any{"situation": "Agent requested approval.", "impact": "No context was provided.",
		"recommendation": map[string]any{"action": "Proceed with the request", "why": "No rationale was supplied."}}
	out := f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Approve the request?", slop)}, 422)
	message := anyString(nestedPolicyMap(out, "error")["message"])
	if !containsAll(message, "placeholder text", "situation", "impact") {
		t.Fatalf("422 lacks actionable guidance: %v", out)
	}
	slop["authoring_override_reason"] = "Imported verbatim from the legacy queue for audit."
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Approve the request?", slop)}, 201)
}

// An approval with one concrete action files as a two-option ask.
func TestAskApprovalSingleActionHTTP(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "off")
	f := newAskPolicyFixture(t)
	fields := map[string]any{"kind": "approval", "response_proposals": []string{"Merge Git-on-my-level/multica#119"},
		"situation": "The billing fix is reviewed and green.", "impact": "EU checkouts fail until it merges.",
		"recommendation": map[string]any{"action": "Merge Git-on-my-level/multica#119", "why": "It only reverts the broken rounding."}}
	out := f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Approve the billing fix merge?", fields)}, 201)
	event := nestedPolicyMap(out, "event")
	proposals, _ := nestedPolicyMap(event, "payload")["response_proposals"].([]any)
	if event["type"] != "human_attention_requested" || len(proposals) != 2 || proposals[1] != primitives.ApprovalDeclineOption {
		t.Fatalf("approval filed as %v with %v", event["type"], proposals)
	}
	delete(fields, "impact")
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Approve the docs merge?", fields)}, 422)
}

func containsAll(text string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(text, part) {
			return false
		}
	}
	return true
}
