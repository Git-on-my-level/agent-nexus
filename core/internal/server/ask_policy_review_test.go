package server

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func TestAskBatchDoesNotLintSiblings(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	f := newAskPolicyFixture(t)
	rules := map[string]any{
		"lint": map[string]any{"mode": "enforce", "rules": map[string]string{"possible_duplicate": "enforce"}},
		"ask":  map[string]any{"batching": map[string]any{"min_group": 2, "group_by": []string{"title_key"}}},
	}
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": rules}, 200)
	batch := f.request(t, f.agent, "POST", "/asks/batch", map[string]any{"asks": []any{
		f.ask(f.agent, "Cancel 3 stuck jobs?", nil),
		f.ask(f.agent, "Cancel 4 stuck jobs?", nil),
	}}, 201)
	raw, _ := json.Marshal(batch["ask_lint"])
	if bytes.Contains(raw, []byte("possible_duplicate")) || bytes.Contains(raw, []byte("batchable")) || countPolicyFixtureAsks(t, f) != 2 {
		t.Fatalf("batch members affected lint: %s", raw)
	}
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Cancel 5 stuck jobs?", nil)}, 422)
}

func TestAskPolicyHTTPDecidesWithRedactedEvidence(t *testing.T) {
	f := newAskPolicyFixture(t)
	private := round4PrivateCard(t, f.store, f.agent.ActorID)
	thread := anyString(private["thread_id"])
	hidden := f.request(t, f.agent, "POST", "/events", map[string]any{"event": map[string]any{
		"type": "message_posted", "thread_id": thread, "refs": []string{"thread:" + thread},
		"summary": "Private evidence", "payload": map[string]string{"text": "Private evidence"},
		"provenance": map[string]any{"sources": []string{"inferred"}},
	}}, 201)
	hiddenID := anyString(nestedPolicyMap(hidden, "event")["id"])
	f.request(t, f.human, "GET", "/events/"+hiddenID, nil, 404)
	public := f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Pick a release day?", nil)}, 201)
	publicRef := "event:" + anyString(nestedPolicyMap(public, "event")["id"])
	proposal := map[string]any{
		"base_version": 0, "patch": map[string]any{"lint": map[string]string{"mode": "warn"}},
		"rationale": "Try warnings first", "source_quote": "Private source quote",
		"evidence": []string{publicRef, "event:" + hiddenID}, "idempotency_key": "policy-hidden-reject",
	}
	f.request(t, f.agent, "POST", "/ask-policy/propose", proposal, 201)
	view := f.request(t, f.human, "GET", "/ask-policy", nil, 200)
	pending := view["proposed"].([]any)
	if len(pending) != 1 {
		t.Fatalf("proposal disappeared: %v", view)
	}
	evidence := pending[0].(map[string]any)["evidence"].([]any)
	raw, _ := json.Marshal(view)
	if len(evidence) != 1 || evidence[0] != publicRef || bytes.Contains(raw, []byte(hiddenID)) || bytes.Contains(raw, []byte("Private source quote")) {
		t.Fatalf("wrong evidence redaction: %s", raw)
	}
	if other := f.request(t, f.other, "GET", "/ask-policy/versions", nil, 200); len(other["versions"].([]any)) != 0 {
		t.Fatalf("another agent saw the proposal in history: %v", other)
	}
	f.request(t, f.human, "POST", "/ask-policy/1/reject", nil, 200)
	proposal["idempotency_key"] = "policy-hidden-confirm"
	f.request(t, f.agent, "POST", "/ask-policy/propose", proposal, 201)
	f.request(t, f.human, "POST", "/ask-policy/2/confirm", nil, 200)
	history := f.request(t, f.human, "GET", "/ask-policy/versions?limit=1", nil, 200)
	if history["next_before"] != float64(2) || history["versions"].([]any)[0].(map[string]any)["status"] != "active" {
		t.Fatalf("latest policy history: %v", history)
	}
	history = f.request(t, f.human, "GET", "/ask-policy/versions?before=2", nil, 200)
	if rows := history["versions"].([]any); len(rows) != 1 || rows[0].(map[string]any)["status"] != "rejected" {
		t.Fatalf("older policy history: %v", history)
	}
}

func TestAskApprovalUsesCanonicalInboxID(t *testing.T) {
	f := newAskPolicyFixture(t)
	event := f.ask(f.agent, "Approve the rollout window?", map[string]any{"kind": "approval", "request_id": "release-approval",
		"situation": "The release window opens tonight.", "impact": "Customers see the new billing page tomorrow."})
	out := f.request(t, f.agent, "POST", "/events", map[string]any{"event": event}, 201)
	askID := anyString(nestedPolicyMap(out, "event")["id"])
	want := primitives.HumanAttentionInboxItemID("ask", f.thread, "release-approval", askID)
	brief := f.request(t, f.human, "GET", "/brief/decisions/"+askID, nil, 200)
	if got := nestedPolicyMap(brief, "decision")["inbox_item_id"]; got != want {
		t.Fatalf("approval brief inbox id = %v, want %s", got, want)
	}
	f.request(t, f.human, "GET", "/inbox/"+want, nil, 200)
}

func TestAskLintLegacyNonAskPayload(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "off")
	f := newAskPolicyFixture(t)
	fields := map[string]any{"kind": "review", "by": "when ready", "why_different": 42, "facets": true, "lint_waivers": "legacy"}
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Approve the unlinked screen?", fields)}, 201)
	fields["kind"] = "ask"
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Approve the unlinked screen?", fields)}, 400)
	t.Setenv("ANX_ASK_REVIEW_LINKS", "enforce")
	fields["kind"] = "review"
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Approve the unlinked screen?", fields)}, 422)
}

func TestAskMatcherWithdrawAndRepropose(t *testing.T) {
	f := newAskPolicyFixture(t)
	db := f.ws.DB()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(context.Background(), "PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	body := matcherReviewProposal()
	f.request(t, f.agent, "POST", "/rulings/propose", body, 201)
	id := anyString(body["ruling_id"])
	f.request(t, f.agent, "POST", "/rulings/withdraw", map[string]any{"ruling_ids": []string{id}, "idempotency_key": "matcher-withdraw"}, 200)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM ruling_matchers WHERE ruling_id=?", id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("withdraw left %d matcher rows: %v", count, err)
	}
	body["idempotency_key"] = "matcher-repropose"
	f.request(t, f.agent, "POST", "/rulings/propose", body, 201)
}

func TestAskMatcherRevokeReceiptMatchesBrief(t *testing.T) {
	f := newAskPolicyFixture(t)
	body := matcherReviewProposal()
	id := anyString(body["ruling_id"])
	proposed := f.request(t, f.agent, "POST", "/rulings/propose", body, 201)
	brief := f.request(t, f.human, "GET", "/brief", nil, 200)
	decisions := brief["decisions"].([]any)
	if len(decisions) != 1 {
		t.Fatalf("expected one ruling proposal in Decide, got %v", decisions)
	}
	proposal := nestedPolicyMap(decisions[0].(map[string]any), "ruling_proposal")
	digest := anyString(proposal["content_digest"])
	if digest == "" || digest != nestedPolicyMap(proposed, "ruling")["content_digest"] || proposal["matcher"] == nil {
		t.Fatalf("expected the matcher proposal and its digest in Decide, got %v", proposal)
	}

	for _, attempt := range []string{"first revoke", "already revoked"} {
		out := f.request(t, f.human, "POST", "/rulings/"+id+"/revoke", nil, 200)
		ruling := nestedPolicyMap(out, "ruling")
		if ruling["status"] != "revoked" || ruling["content_digest"] != digest || ruling["matcher"] == nil {
			t.Errorf("%s: expected revoked matcher with digest %q, got %v", attempt, digest, ruling)
		}
	}
	after := f.request(t, f.human, "GET", "/brief", nil, 200)
	if decisions := after["decisions"].([]any); len(decisions) != 0 {
		t.Fatalf("revoked matcher proposal still in Decide: %v", decisions)
	}
}

func TestAskMatcherRevokePreservesScopedReceipt(t *testing.T) {
	f := newAskPolicyFixture(t)
	private := round4PrivateCard(t, f.store, f.agent.ActorID)
	body := matcherReviewProposal()
	id := anyString(body["ruling_id"])
	nestedPolicyMap(body, "matcher")["predicates"] = []any{
		map[string]any{"field": "facets.card", "op": "eq", "value": private["ref"]},
	}
	proposed := f.request(t, f.agent, "POST", "/rulings/propose", body, 201)
	brief := f.request(t, f.human, "GET", "/brief", nil, 200)
	decisions := brief["decisions"].([]any)
	if len(decisions) != 1 {
		t.Fatalf("expected one ruling proposal in Decide, got %v", decisions)
	}
	proposal := nestedPolicyMap(decisions[0].(map[string]any), "ruling_proposal")
	digest := anyString(proposal["content_digest"])
	if digest == "" || digest == nestedPolicyMap(proposed, "ruling")["content_digest"] || proposal["matcher"] != nil {
		t.Fatal("expected a scoped proposal digest with the private matcher omitted")
	}
	for _, attempt := range []string{"first revoke", "already revoked"} {
		out := f.request(t, f.human, "POST", "/rulings/"+id+"/revoke", nil, 200)
		ruling := nestedPolicyMap(out, "ruling")
		if ruling["status"] != "revoked" || ruling["content_digest"] != digest || ruling["matcher"] != nil {
			t.Errorf("%s: expected a scoped revoke receipt with the same digest", attempt)
		}
	}
}

func TestAskMatcherExpiredPromotionNeedsNewProposal(t *testing.T) {
	f := newAskPolicyFixture(t)
	body := matcherReviewProposal()
	f.request(t, f.agent, "POST", "/rulings/propose", body, 201)
	id := anyString(body["ruling_id"])
	path := "/rulings/" + id + "/confirm"
	f.request(t, f.human, "POST", path, map[string]any{"mode": "shadow", "idempotency_key": "matcher-shadow"}, 200)
	db := f.ws.DB()
	if _, err := db.Exec("UPDATE ruling_matchers SET expires_at=?,active=0 WHERE ruling_id=?", time.Now().UTC().Add(-time.Hour).Format(time.RFC3339), id); err != nil {
		t.Fatal(err)
	}
	out := f.request(t, f.human, "POST", path, map[string]any{"mode": "live", "idempotency_key": "matcher-expired-live"}, 400)
	if message := anyString(nestedPolicyMap(out, "error")["message"]); !strings.Contains(message, "propose a new ruling") {
		t.Fatalf("expired promotion gave no renewal guidance: %v", out)
	}
	var active int
	var mode string
	if err := db.QueryRow("SELECT active,mode FROM ruling_matchers WHERE ruling_id=?", id).Scan(&active, &mode); err != nil || active != 0 || mode != "shadow" {
		t.Fatalf("expired matcher changed: active=%d mode=%s err=%v", active, mode, err)
	}
	body["ruling_id"], body["idempotency_key"] = "R-20261201-18", "matcher-fresh-proposal"
	body["relations"] = []map[string]string{{"kind": "supersedes", "ruling_id": id}}
	f.request(t, f.agent, "POST", "/rulings/propose", body, 201)
	f.request(t, f.human, "POST", "/rulings/R-20261201-18/confirm", map[string]any{"mode": "live", "idempotency_key": "matcher-fresh-live"}, 200)
	if err := db.QueryRow("SELECT active,mode FROM ruling_matchers WHERE ruling_id='R-20261201-18'").Scan(&active, &mode); err != nil || active != 1 || mode != "live" {
		t.Fatalf("fresh matcher did not go live: active=%d mode=%s err=%v", active, mode, err)
	}
}

func matcherReviewProposal() map[string]any {
	return map[string]any{
		"ruling_id": "R-20261201-17", "scope": "workspace", "topic": "alerts", "title": "Use rollout notice",
		"body": "Inform the operator.", "source_quote": "Send a notice for this.", "idempotency_key": "matcher-proposal",
		"matcher": map[string]any{
			"effect": "surface", "expires_at": time.Now().UTC().AddDate(0, 0, 30).Format(time.RFC3339),
			"predicates": []any{map[string]any{"field": "topic", "op": "eq", "value": "alerts"}},
		},
	}
}

func TestAskMatcherHTTPRejectsLongRegex(t *testing.T) {
	f := newAskPolicyFixture(t)
	body := matcherReviewProposal()
	nestedPolicyMap(body, "matcher")["regex"] = strings.Repeat("a", 201)
	out := f.request(t, f.agent, "POST", "/rulings/propose", body, 400)
	if message := anyString(nestedPolicyMap(out, "error")["message"]); !strings.Contains(message, "regex") {
		t.Fatalf("matcher regex error: %v", out)
	}
}

func TestAskPolicyRejectsUnregisteredRoutes(t *testing.T) {
	f := newAskPolicyFixture(t)
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": policyTestRules("warn")}, 200)
	before := f.request(t, f.human, "GET", "/ask-policy", nil, 200)
	want := nestedPolicyMap(before, "active")["version"]
	if want != float64(1) {
		t.Fatalf("expected seeded active policy version 1, got %v", want)
	}
	for _, c := range []struct {
		method, path string
		status       int
	}{
		{"POST", "/ask-policy", 405},
		{"DELETE", "/ask-policy", 405},
		{"PATCH", "/ask-policy", 405},
		{"GET", "/ask-policy/propose", 405},
		{"GET", "/ask-policy/1/confirm", 405},
		{"POST", "/ask-policy/1/confirm/", 404},
		{"POST", "/ask-policy/1/other", 404},
	} {
		got := f.request(t, f.human, c.method, c.path, map[string]any{}, c.status)
		if c.status == 405 && anyString(nestedPolicyMap(got, "error")["code"]) != "method_not_allowed" {
			t.Fatalf("%s %s: %#v", c.method, c.path, got)
		}
	}
	after := f.request(t, f.human, "GET", "/ask-policy", nil, 200)
	if got := nestedPolicyMap(after, "active")["version"]; got != want {
		t.Fatalf("active policy version after unregistered requests = %v, want %v", got, want)
	}
}

func TestRulingMatcherTestRejectsPathAliases(t *testing.T) {
	f := newAskPolicyFixture(t)
	now := time.Now().UTC()
	id := "R-20261201-81"
	f.request(t, f.agent, "POST", "/rulings/propose", map[string]any{
		"ruling_id": id, "scope": "workspace", "topic": "alerts", "title": "Use rollout notice",
		"body": "Inform the operator.", "source_quote": "Send a notice for this.",
		"idempotency_key": "ruling-alias-path",
		"matcher": map[string]any{
			"predicates": []any{map[string]any{"field": "topic", "op": "eq", "value": "alerts"}},
			"effect":     "tell", "expires_at": now.AddDate(0, 0, 30).Format(time.RFC3339),
		},
	}, 201)
	event := f.ask(f.other, "Send new alert?", map[string]any{"topic": "alerts"})
	for _, c := range []struct {
		method, path string
		status       int
	}{
		{"POST", "/rulings/" + id + "/matcher", 404},
		{"POST", "/rulings/" + id + "/matcher/extra", 404},
		{"GET", "/rulings/" + id + "/matcher/test", 405},
		{"GET", "/rulings/not-a-ruling", 404},
	} {
		got := f.request(t, f.other, c.method, c.path, map[string]any{"event": event}, c.status)
		if raw, _ := json.Marshal(got); bytes.Contains(bytes.ToLower(raw), []byte("matched")) {
			t.Fatalf("alias leaked matcher: %s %s %s", c.method, c.path, raw)
		}
	}
}
