package server

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestAskQualityLintWarnsByDefaultAndEnforcesOnOptIn(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "")
	f := newAskPolicyFixture(t)
	vague := map[string]any{"situation": "See the PR before you answer.",
		"recommendation": map[string]any{"action": "Decide what you approve", "why": "The change is ready."}}
	contains := func(res map[string]any, code string) bool {
		raw, _ := json.Marshal(res)
		return bytes.Contains(raw, []byte(code))
	}

	// No workspace policy: quality findings warn and the ask is filed.
	res := f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Ship the checkout change?", vague)}, 201)
	if !contains(res, "external_without_link") || !contains(res, "circular_recommendation") {
		t.Fatalf("default lint did not warn: %v", res)
	}

	// A published policy that omits lint.quality still only warns.
	rules := policyTestRules("off")
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": rules}, 200)
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Ship the billing change?",
		qualityFields(vague, map[string]any{"topic": "billing", "by": "2d"}))}, 201)

	// Opting in to enforce returns 422 for the same ask.
	rules["lint"] = map[string]any{"mode": "off", "quality": "enforce"}
	rules["ask"] = map[string]any{"require": []string{"topic", "by"}, "provenance": "require"}
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 1, "rules": rules}, 200)
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Ship the search change?",
		qualityFields(vague, map[string]any{"topic": "search", "by": "2d"}))}, 422)
	// Provenance is required because the ask names a subject card.
	clean := map[string]any{"topic": "search", "by": "2d", "situation": "Search latency rose from 200ms to 900ms on 2026-12-08.",
		"recommendation": map[string]any{"action": "Roll back the index change", "why": "It caused the latency jump."}}
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Roll back the search index?", clean)}, 422)
	clean["checked_sources"] = []any{map[string]any{"ref": f.card, "note": "latency graph"}}
	clean["category"] = "human_decision"
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Roll back the search index?", clean)}, 201)
	inbox := f.request(t, f.human, "GET", "/brief/decisions", nil, 200)
	if !contains(inbox, "latency graph") || !contains(inbox, "human_decision") {
		t.Fatalf("provenance not projected: %v", inbox)
	}
}

func qualityFields(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
