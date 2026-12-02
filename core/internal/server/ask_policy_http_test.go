package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/schema"
	"agent-nexus-core/internal/storage"
)

type askPolicyFixture struct {
	handler             http.Handler
	store               *primitives.Store
	ws                  *storage.Workspace
	human, agent, other lockoutPrincipalSeed
	card, thread        string
}

func newAskPolicyFixture(t *testing.T) askPolicyFixture {
	t.Helper()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	db := ws.DB()
	registry := actors.NewStore(db)
	store := primitives.NewStore(db, blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir)
	contract, err := schema.Load("../../../contracts/anx-schema.yaml")
	if err != nil {
		t.Fatal(err)
	}
	out := askPolicyFixture{ws: ws, store: store,
		human: seedHumanPrincipalForLockoutTest(t, ctx, db, "ask-human-id", "ask-human", "ask-human", "token-ask-human"),
		agent: seedMachinePrincipalForLockoutTest(t, ctx, db, "ask-agent-id", "ask-agent", "ask.agent", "token-ask-agent"),
		other: seedMachinePrincipalForLockoutTest(t, ctx, db, "other-agent-id", "other-agent", "other.agent", "token-other-agent")}
	card, err := store.CreateWork(ctx, out.agent.ActorID, "", map[string]any{"title": "Filing test task"})
	if err != nil {
		t.Fatal(err)
	}
	out.card, out.thread = anyString(card["ref"]), anyString(card["thread_id"])
	maintainer := NewProjectionMaintainer(ProjectionMaintainerConfig{PrimitiveStore: store, Contract: contract, SystemActorID: actors.SystemActorID})
	out.handler = NewHandler("test", WithPrimitiveStore(store), WithSchemaContract(contract), WithAuthStore(auth.NewStore(db)),
		WithActorRegistry(registry), WithProjectionMaintainer(maintainer))
	return out
}

func (f askPolicyFixture) request(t *testing.T, who lockoutPrincipalSeed, method, path string, body any, status int) map[string]any {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+who.AccessToken)
	out := httptest.NewRecorder()
	f.handler.ServeHTTP(out, request)
	if out.Code != status {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, out.Code, status, out.Body)
	}
	var decoded map[string]any
	if err := json.Unmarshal(out.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func (f askPolicyFixture) ask(who lockoutPrincipalSeed, title string, fields map[string]any) map[string]any {
	payload := map[string]any{"kind": "ask", "title": title, "subject_ref": f.card, "requester_actor_id": who.ActorID,
		"recipient_actor_id": f.human.ActorID, "response_proposals": []string{"Proceed", "Wait"}, "delivery": "none"}
	for k, v := range fields {
		payload[k] = v
	}
	return map[string]any{"type": "human_attention_requested", "thread_id": f.thread, "summary": title,
		"refs": []string{"thread:" + f.thread, f.card}, "payload": payload, "provenance": map[string]any{"sources": []string{"inferred"}}}
}

func policyTestRules(mode string) map[string]any {
	return map[string]any{"schema": 1, "ask": map[string]any{"require": []string{"topic", "by"}}, "lint": map[string]any{"mode": mode}}
}

func nestedPolicyMap(mapValue map[string]any, key string) map[string]any {
	value, _ := mapValue[key].(map[string]any)
	return value
}

func TestAskPolicyHTTPFilingDryRunAndBatch(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "")
	f := newAskPolicyFixture(t)
	get := f.request(t, f.agent, "GET", "/ask-policy", nil, 200)
	if nestedPolicyMap(get, "active")["version"] != float64(0) {
		t.Fatalf("initial policy: %v", get)
	}
	set := map[string]any{"base_version": 0, "rules": policyTestRules("warn")}
	f.request(t, f.agent, "PUT", "/ask-policy", set, 403)
	f.request(t, f.human, "PUT", "/ask-policy", set, 200)
	event := f.ask(f.agent, "Choose a rollout window?", nil)
	first := f.request(t, f.agent, "POST", "/events", map[string]any{"event": event, "request_key": "ask-policy-replay"}, 201)
	second := f.request(t, f.agent, "POST", "/events", map[string]any{"event": event, "request_key": "ask-policy-replay"}, 201)
	raw, _ := json.Marshal(first)
	replayed, _ := json.Marshal(second)
	if !bytes.Equal(raw, replayed) || !bytes.Contains(raw, []byte("missing_by")) {
		t.Fatalf("warn or replay receipt: %s / %s", raw, replayed)
	}
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 1, "rules": policyTestRules("enforce")}, 200)
	dry := f.ask(f.agent, "Choose another rollout window?", nil)
	out := f.request(t, f.agent, "POST", "/ask-lint", map[string]any{"event": dry}, 200)
	if nestedPolicyMap(out, "ask_lint")["blocked"] != true {
		t.Fatalf("dry-run findings: %v", out)
	}
	out = f.request(t, f.agent, "POST", "/events", map[string]any{"event": dry}, 422)
	failure := nestedPolicyMap(out, "error")
	if failure["code"] != "ask_lint_failed" || !strings.Contains(anyString(failure["message"]), "decision deadline") ||
		!strings.Contains(anyString(failure["message"]), "topic slug") {
		t.Fatalf("blocking receipt: %v", out)
	}
	batch := map[string]any{"asks": []any{dry, f.ask(f.agent, "Choose the canary size?", nil)}}
	out = f.request(t, f.agent, "POST", "/asks/batch", batch, 422)
	members := nestedPolicyMap(nestedPolicyMap(out, "error"), "ask_lint")["members"].([]any)
	if len(members) != 2 {
		t.Fatalf("batch lint: %v", out)
	}
	if count := countPolicyFixtureAsks(t, f); count != 1 {
		t.Fatalf("dry run or atomic rejection wrote an ask: %d", count)
	}
	t.Setenv("ANX_ASK_LINT", "warn")
	f.request(t, f.agent, "POST", "/asks/batch", batch, 201)
}

func countPolicyFixtureAsks(t *testing.T, f askPolicyFixture) int {
	t.Helper()
	var count int
	if err := f.ws.DB().QueryRow("SELECT count(*) FROM brief_asks").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestAskPolicyHTTPProxyReviewAndSkipSignal(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	f := newAskPolicyFixture(t)
	set := map[string]any{"base_version": 0, "rules": policyTestRules("warn")}
	f.request(t, f.human, "PUT", "/ask-policy", set, 200)
	file := func(title string, proposals []string) string {
		out := f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, title, map[string]any{"response_proposals": proposals, "topic": "alerts"})}, 201)
		return anyString(nestedPolicyMap(out, "event")["id"])
	}
	respond := func(id, text, outcome, reason string) {
		path := "/inbox/" + primitives.HumanAttentionInboxItemID("ask", f.thread, id, id) + "/respond"
		body := map[string]any{"idempotency_key": "decide-" + id, "response_text": text, "outcome": outcome, "notify_mode": "none"}
		if reason != "" {
			body["skip_reason"] = reason
		}
		f.request(t, f.human, "POST", path, body, 201)
	}
	id := file("Decide the alert interval?", []string{"Proceed", "Wait"})
	proposal := map[string]any{"base_version": 1, "patch": map[string]any{"lint": map[string]any{"mode": "enforce", "rules": map[string]string{"recently_skipped": "enforce"}}},
		"notes_md": "Keep decisions short.", "rationale": "We have a deadline.", "source_quote": "Use the deadline.", "evidence": []string{"event:" + id}, "idempotency_key": "policy-tighten"}
	f.request(t, f.agent, "POST", "/ask-policy/propose", proposal, 201)
	decision := file("Confirm policy v2?", []string{"Confirm policy v2", "Hold"})
	respond(decision, "Confirm policy v2", "answered", "")
	f.request(t, f.agent, "POST", "/ask-policy/2/confirm", map[string]any{"decision_ref": "event:" + decision}, 200)
	proposal["base_version"], proposal["idempotency_key"] = 2, "policy-relax"
	proposal["patch"] = map[string]any{"lint": map[string]string{"mode": "warn"}}
	f.request(t, f.agent, "POST", "/ask-policy/propose", proposal, 201)
	f.request(t, f.agent, "POST", "/ask-policy/3/confirm", map[string]any{"decision_ref": "event:" + decision}, 403)
	respond(id, "Skip", "skipped", "The change is already scheduled.")
	event := f.ask(f.agent, "Decide the alert interval?", map[string]any{"topic": "alerts", "by": "2d"})
	result := f.request(t, f.agent, "POST", "/events", map[string]any{"event": event}, 201)
	raw, _ := json.Marshal(nestedPolicyMap(result, "ask_lint"))
	if !bytes.Contains(raw, []byte("recently_skipped")) || !bytes.Contains(raw, []byte(`"severity":"info"`)) || nestedPolicyMap(result, "ask_lint")["blocked"] == true {
		t.Fatalf("skip result: %s", raw)
	}
	crossRequester := f.ask(f.other, "Check the alert rollout status?", map[string]any{"topic": "alerts", "by": "2d"})
	other := f.request(t, f.other, "POST", "/events", map[string]any{"event": crossRequester}, 201)
	otherLint, _ := json.Marshal(nestedPolicyMap(other, "ask_lint"))
	if !bytes.Contains(otherLint, []byte("recently_skipped")) || bytes.Contains(otherLint, []byte(id)) {
		t.Fatalf("topic and subject skip should be informational and redact identity: %s", otherLint)
	}
	orient := f.request(t, f.agent, "GET", "/brief", nil, 200)
	skip := orient["skipped_signals"].([]any)
	if len(skip) != 1 || nestedPolicyMap(orient, "ask_policy")["version"] != float64(2) || skip[0].(map[string]any)["reason"] != "The change is already scheduled." {
		t.Fatalf("orient signals: %v", skip)
	}
	t.Setenv("ANX_ASK_LINT", "off")
	sample := f.ask(f.other, "Check the alert rollout status again?", map[string]any{"topic": "alerts"})
	dry := f.request(t, f.other, "POST", "/ask-lint", map[string]any{"event": sample}, 200)
	if lint := nestedPolicyMap(dry, "ask_lint"); lint["mode"] != "off" || len(lint["findings"].([]any)) != 0 {
		t.Fatalf("kill switch left findings enabled: %v", dry)
	}
	f.request(t, f.other, "POST", "/events", map[string]any{"event": sample}, 201)
}

func TestAskPolicyHTTPPrivateDuplicateUsesNoIdentity(t *testing.T) {
	f := newAskPolicyFixture(t)
	ctx := context.Background()
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": policyTestRules("warn")}, 200)
	private, err := f.store.CreateWork(ctx, f.other.ActorID, "", map[string]any{"title": "Private card"})
	if err != nil {
		t.Fatal(err)
	}
	privateThread := anyString(private["thread_id"])
	if _, err = f.store.PatchThread(ctx, f.other.ActorID, privateThread, map[string]any{"pm_actor_id": f.other.ActorID}, nil); err != nil {
		t.Fatal(err)
	}
	original := f.ask(f.agent, "Retry 6 pending jobs?", map[string]any{"topic": "jobs", "by": "2d"})
	original["refs"] = []string{f.card, "thread:" + privateThread}
	// The same requester filed this before the referenced thread became private.
	stored, err := f.store.AppendTaskAttentionEvent(ctx, f.agent.ActorID, original)
	if err != nil {
		t.Fatal(err)
	}
	incoming := f.ask(f.agent, "Retry 7 pending jobs?", map[string]any{"topic": "jobs", "by": "2d"})
	out := f.request(t, f.agent, "POST", "/ask-lint", map[string]any{"event": incoming}, 200)
	raw, _ := json.Marshal(out)
	if !bytes.Contains(raw, []byte("possible_duplicate")) || bytes.Contains(raw, []byte(anyString(stored["id"]))) ||
		bytes.Contains(raw, []byte("Retry 6 pending jobs")) {
		t.Fatalf("private normalized duplicate: %s", raw)
	}
	filed := f.request(t, f.agent, "POST", "/events", map[string]any{"event": incoming}, 201)
	id := anyString(nestedPolicyMap(filed, "event")["id"])
	brief := f.request(t, f.human, "GET", "/brief/decisions/"+id, nil, 200)
	projected, _ := json.Marshal(nestedPolicyMap(brief, "decision")["lint"])
	if !bytes.Contains(projected, []byte("possible_duplicate")) || bytes.Contains(projected, []byte(anyString(stored["id"]))) ||
		bytes.Contains(projected, []byte("Retry 6 pending jobs")) {
		t.Fatalf("projected private normalized duplicate: %s", projected)
	}
}

func TestAskMatcherHTTPShadowAndActivation(t *testing.T) {
	f := newAskPolicyFixture(t)
	now := time.Now().UTC()
	ruling := "R-20261201-01"
	body := map[string]any{"ruling_id": ruling, "scope": "workspace", "topic": "alerts", "title": "Use rollout notice", "body": "Inform the operator.", "source_quote": "Send a notice for this.",
		"idempotency_key": "ruling-propose", "matcher": map[string]any{"predicates": []any{map[string]any{"field": "topic", "op": "eq", "value": "alerts"}},
			"effect": "tell", "expires_at": now.AddDate(0, 0, 30).Format(time.RFC3339)}}
	proposed := f.request(t, f.agent, "POST", "/rulings/propose", body, 201)
	if nestedPolicyMap(nestedPolicyMap(proposed, "ruling"), "preview")["scanned"] != float64(0) {
		t.Fatalf("preview: %v", proposed)
	}
	path := "/rulings/" + ruling
	tests := f.request(t, f.other, "POST", path+"/matcher/test", map[string]any{"event": f.ask(f.other, "Send new alert?", map[string]any{"topic": "alerts"})}, 200)
	if tests["matched"] != true {
		t.Fatalf("matcher test: %v", tests)
	}
	denied := f.request(t, f.human, "POST", path+"/confirm", map[string]any{"idempotency_key": "initial-live", "mode": "live"}, 400)
	if message := anyString(nestedPolicyMap(denied, "error")["message"]); !strings.Contains(message, "workspace ask policy") {
		t.Fatalf("direct live without policy permission: %v", denied)
	}
	f.request(t, f.human, "POST", path+"/confirm", map[string]any{"idempotency_key": "shadow", "mode": "shadow"}, 200)
	shadow := f.request(t, f.other, "POST", "/events", map[string]any{"event": f.ask(f.other, "Review alert volume?", map[string]any{"topic": "alerts"})}, 201)
	if nestedPolicyMap(shadow, "event")["type"] != "human_attention_requested" {
		t.Fatalf("shadow redirect: %v", shadow)
	}
	var effect string
	if err := f.ws.DB().QueryRow("SELECT effect_applied FROM ruling_match_log WHERE ruling_id=?", ruling).Scan(&effect); err != nil || effect != "would_tell" {
		t.Fatalf("shadow log=%q %v", effect, err)
	}
	brief := f.request(t, f.other, "GET", "/brief", nil, 200)
	relevant := brief["rulings_for_you"].([]any)
	if len(relevant) != 1 || relevant[0].(map[string]any)["ref"] != "ruling:"+ruling {
		t.Fatalf("brief rulings for requester with a matching topic: %v", relevant)
	}
	f.request(t, f.human, "POST", path+"/confirm", map[string]any{"idempotency_key": "policy-off", "mode": "live"}, 400)
	rules := policyTestRules("warn")
	rules["rulings"] = map[string]any{"auto_resolve": "tell"}
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": rules}, 200)
	f.request(t, f.human, "POST", path+"/confirm", map[string]any{"idempotency_key": "live", "mode": "live"}, 200)
	live := f.request(t, f.other, "POST", "/events", map[string]any{"event": f.ask(f.other, "Review another alert?", map[string]any{"topic": "alerts"})}, 201)
	if live["redirected"] != "tell" {
		t.Fatalf("live ruling: %v", live)
	}
	own := f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Review my own alert?", map[string]any{"topic": "alerts"})}, 201)
	raw, _ := json.Marshal(own)
	if own["redirected"] != nil || !bytes.Contains(raw, []byte("already_ruled")) {
		t.Fatalf("proposer match: %s", raw)
	}
}

func TestAskMatcherHTTPAnswerAndBreadth(t *testing.T) {
	f := newAskPolicyFixture(t)
	ctx := context.Background()
	source, err := f.store.AppendEvent(ctx, f.human.ActorID, map[string]any{"type": "message_posted", "thread_id": f.thread,
		"refs": []string{f.card}, "payload": map[string]any{"text": "Proceed for the reversible rollout."}})
	if err != nil {
		t.Fatal(err)
	}
	makeProposal := func(id, topic, effect string) map[string]any {
		m := map[string]any{"predicates": []any{map[string]any{"field": "topic", "op": "eq", "value": topic}},
			"effect": effect, "expires_at": time.Now().UTC().AddDate(0, 0, 30).Format(time.RFC3339)}
		if effect == "answer" {
			m["answer"] = "Proceed"
		}
		return map[string]any{"ruling_id": id, "scope": "workspace", "topic": topic, "title": "Ruling on " + topic, "body": "Use the documented procedure.",
			"source_quote": "Proceed for the reversible rollout.", "source": "event:" + anyString(source["id"]), "idempotency_key": "proposal-" + id, "matcher": m}
	}
	f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, "Choose the canary?", map[string]any{"topic": "breadth"})}, 201)
	f.request(t, f.agent, "POST", "/rulings/propose", makeProposal("R-20261201-02", "breadth", "surface"), 400)
	id := "R-20261201-03"
	path := "/rulings/" + id + "/confirm"
	f.request(t, f.agent, "POST", "/rulings/propose", makeProposal(id, "answer", "answer"), 201)
	f.request(t, f.human, "POST", path, map[string]any{"idempotency_key": "answer-shadow", "mode": "shadow"}, 200)
	f.request(t, f.human, "POST", path, map[string]any{"idempotency_key": "answer-live-off", "mode": "live"}, 400)
	rules := policyTestRules("warn")
	rules["rulings"] = map[string]any{"auto_resolve": "answer_reversible"}
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": rules}, 200)
	f.request(t, f.human, "POST", path, map[string]any{"idempotency_key": "answer-live", "mode": "live"}, 200)
	irreversible := f.ask(f.other, "Choose the permanent rollout?", map[string]any{"topic": "answer", "stakes": map[string]any{"irreversible": true}})
	out := f.request(t, f.other, "POST", "/events", map[string]any{"event": irreversible}, 201)
	if out["answered_by_ruling"] == true {
		t.Fatalf("irreversible match: %v", out)
	}
	reversible := f.ask(f.other, "Choose a reversible rollout?", map[string]any{"topic": "answer", "by": "2d"})
	req := map[string]any{"event": reversible, "request_key": "answer-replay"}
	out = f.request(t, f.other, "POST", "/events", req, 200)
	if out["answered_by_ruling"] != true || out["answer"] != "Proceed" {
		t.Fatalf("answer: %v", out)
	}
	f.request(t, f.other, "POST", "/events", req, 200)
	var uses int
	if err := f.ws.DB().QueryRow("SELECT uses FROM standing_rulings WHERE ruling_id=?", id).Scan(&uses); err != nil || uses != 2 {
		t.Fatalf("uses=%d err=%v, want one surface and one answer", uses, err)
	}
	brief := f.request(t, f.human, "GET", "/brief", nil, 200)
	results := brief["decided_for_you"].([]any)
	if len(results) != 1 || results[0].(map[string]any)["answer"] != "Proceed" {
		t.Fatalf("decided for you: %v", results)
	}
	self := "R-20261201-04"
	f.request(t, f.human, "POST", "/rulings/propose", makeProposal(self, "self", "surface"), 201)
	f.request(t, f.human, "POST", "/rulings/"+self+"/confirm", map[string]any{"idempotency_key": "self", "mode": "shadow"}, 400)
}

func TestAskNotADecisionRulingUsesExactTitle(t *testing.T) {
	f := newAskPolicyFixture(t)
	event := f.ask(f.agent, "Cancel 6 stuck work items?", nil)
	filed := f.request(t, f.agent, "POST", "/events", map[string]any{"event": event}, 201)
	id := anyString(nestedPolicyMap(filed, "event")["id"])
	path := "/asks/event:" + id + "/retire"
	f.request(t, f.human, "POST", path, map[string]any{"request_key": "send-back", "reason": "Inform me", "evidence": []string{"event:" + id}}, 200)
	f.request(t, f.human, "POST", "/rulings", map[string]any{"ask_ref": "event:" + id, "kind": "not_a_decision"}, 201)
	file := func(title string) map[string]any {
		return f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, title, nil)}, 201)
	}
	if out := file("Cancel 8 stuck work items?"); out["redirected"] != nil || nestedPolicyMap(out, "event")["type"] != "human_attention_requested" {
		t.Fatalf("different title should file a new ask: %v", out)
	}
	if out := file("Cancel 6 stuck work items?"); out["redirected"] != "tell" {
		t.Fatalf("exact title should redirect: %v", out)
	}
}
