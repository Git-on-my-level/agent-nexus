package server

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func TestOperatingRulingDecideWindowUsesFractionalTimestamp(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	store := env.primitiveStore.(*primitives.Store)
	ctx := context.Background()
	whole := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	post := func(n int, created time.Time) string {
		t.Helper()
		id := fmt.Sprintf("R-20261127-%02d", n)
		_, err := store.ProposeOperatingRuling(ctx, "author", primitives.OperatingRulingProposal{
			RulingID: id, Scope: "workspace", Topic: "window", Title: id, Body: "Rule", SourceQuote: "Quote",
		}, created)
		if err != nil {
			t.Fatal(err)
		}
		return "ruling:" + id
	}
	older := post(1, whole)
	newer := post(2, whole.Add(500*time.Millisecond))
	for n := 3; n <= primitives.BriefSectionLimit+1; n++ {
		post(n, whole.Add(time.Second))
	}
	items, partial, err := store.OperatingRulingDecisions(ctx, whole.Add(time.Minute))
	if err != nil || !partial || len(items) != primitives.BriefSectionLimit {
		t.Fatalf("pending window has %d rows, partial=%v, err=%v", len(items), partial, err)
	}
	refs := map[string]bool{}
	for _, row := range items {
		refs[row["ref"].(string)] = true
	}
	if refs[older] || !refs[newer] {
		t.Fatalf("wrong same-second cutoff: older=%v newer=%v", refs[older], refs[newer])
	}
}

func TestValidOperatingRulingIDCalendarAndSequence(t *testing.T) {
	for id, want := range map[string]bool{
		"R-20261127-00": false, "R-20260229-01": false, "R-20261301-01": false,
		"R-20240229-01": true, "R-20261127-99": true,
	} {
		if got := primitives.ValidOperatingRulingID(id); got != want {
			t.Errorf("ValidOperatingRulingID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestOperatingRulingDecideAndProjection(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	ctx := context.Background()
	human := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "r45-human", "r45-human-actor", "r45-human", "r45-human-token")
	agent := seedNotificationTestAgent(t, env, "ruling.author")
	first, second := "R-20261126-08", "R-20261127-01"
	propose := func(id, key string, relations ...map[string]string) (int, map[string]any) {
		t.Helper()
		return hostHTTP(t, "POST", env.server.URL+"/rulings/propose", agent.AccessToken, map[string]any{
			"ruling_id": id, "title": "Fleet routing", "topic": "routing", "scope": "account",
			"body": "Use the enrolled host.", "source_quote": "Use the enrolled host.", "idempotency_key": key,
			"aliases": []string{"legacy-" + id}, "relations": relations,
		})
	}
	read := func(path, token string) map[string]any {
		t.Helper()
		status, p := hostHTTP(t, "GET", env.server.URL+path, token, nil)
		hostStatus(t, status, 200, p)
		return p
	}
	confirm := func(id, key, token string) (int, map[string]any) {
		t.Helper()
		return hostHTTP(t, "POST", env.server.URL+"/rulings/"+id+"/confirm", token, map[string]any{"idempotency_key": key})
	}
	status, made := propose(first, "new-rule")
	hostStatus(t, status, 201, made)
	status, replay := propose(first, "new-rule")
	hostStatus(t, status, 201, replay)
	if !reflect.DeepEqual(made, replay) {
		t.Fatalf("proposal replay changed: %v %v", made, replay)
	}
	// The unified projection includes the proposal throughout its lifecycle.
	projection := read("/rulings", human.AccessToken)
	proposals := projection["rulings"].([]any)
	if len(proposals) != 1 {
		t.Fatalf("expected one ruling proposal: %v", projection)
	}
	proposal := proposals[0].(map[string]any)
	if proposal["id"] != first || proposal["kind"] != "operating" || proposal["status"] != "proposed" || proposal["active"] != false {
		t.Fatalf("incorrect proposed ruling: %v", proposal)
	}
	for _, path := range []string{"/rulings/projection", "/rulings?include_revoked=true"} {
		if got := read(path, human.AccessToken); !reflect.DeepEqual(projection, got) {
			t.Fatalf("%s returned a different projection: %v", path, got)
		}
	}
	status, reused := propose(second, "new-rule")
	hostStatus(t, status, 409, reused)
	if !strings.Contains(fmt.Sprint(reused), "idempotency_conflict") {
		t.Fatalf("different content reused a request key: %v", reused)
	}
	brief := read("/brief", human.AccessToken)
	decisions := brief["decisions"].([]any)
	if len(decisions) != 1 || decisions[0].(map[string]any)["kind"] != "ruling_proposal" {
		t.Fatalf("expected one ruling confirmation: %v", decisions)
	}
	if decisions := read("/brief", agent.AccessToken)["decisions"].([]any); len(decisions) != 0 {
		t.Fatalf("agent sees human decisions: %v", decisions)
	}
	status, denied := confirm(first, "denied", agent.AccessToken)
	hostStatus(t, status, 403, denied)
	status, active := confirm(first, "accept-first", human.AccessToken)
	hostStatus(t, status, 200, active)
	status, redirect := propose(second, "new-second")
	hostStatus(t, status, 200, redirect)
	if redirect["redirected"] != "needs_relation" || !reflect.DeepEqual(redirect["missing_relations"], []any{first}) {
		t.Fatalf("missing relation was not redirected: %v", redirect)
	}
	status, pending := propose(second, "new-second", map[string]string{"kind": "supersedes", "ruling_id": first})
	hostStatus(t, status, 201, pending)
	before := read("/rulings", agent.AccessToken)
	status, accepted := confirm(second, "accept-second", human.AccessToken)
	hostStatus(t, status, 200, accepted)
	after := read("/rulings", agent.AccessToken)
	if before["source_revision"] == after["source_revision"] {
		t.Fatal("confirmation did not invalidate the revision")
	}
	rows := after["rulings"].([]any)
	old, next := rows[0].(map[string]any), rows[1].(map[string]any)
	if old["status"] != "superseded" || old["superseded_by"] != second || next["status"] != "active" || next["decided_by"] != human.ActorID || next["decided_at"] == "" {
		t.Fatalf("incorrect atomic supersession: %v", rows)
	}
	if left := read("/brief", human.AccessToken)["decisions"].([]any); len(left) != 0 {
		t.Fatalf("closed proposal still in Decide: %v", left)
	}
	status, denied = hostHTTP(t, "POST", env.server.URL+"/rulings/"+second+"/revoke", agent.AccessToken, map[string]any{})
	hostStatus(t, status, 403, denied)
	status, revoked := hostHTTP(t, "POST", env.server.URL+"/rulings/"+second+"/revoke", human.AccessToken, map[string]any{})
	hostStatus(t, status, 200, revoked)
	status, replay = confirm(second, "accept-second", human.AccessToken)
	hostStatus(t, status, 200, replay)
	if !reflect.DeepEqual(accepted, replay) {
		t.Fatalf("confirm must replay the saved receipt even after revoke: %v", replay)
	}
	dismissed := "R-20261127-03"
	status, pending = propose(dismissed, "dismissed-proposal")
	hostStatus(t, status, 201, pending)
	status, revoked = hostHTTP(t, "POST", env.server.URL+"/rulings/"+dismissed+"/revoke", human.AccessToken, map[string]any{})
	hostStatus(t, status, 200, revoked)
	status, denied = confirm(dismissed, "dismissed-confirmation", human.AccessToken)
	hostStatus(t, status, 409, denied)
}

func TestGuardedOperatingRulingConfirmation(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	ctx := context.Background()
	human := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "ruling-human", "ruling-human-actor", "ruling-human", "ruling-human-token")
	agent := seedNotificationTestAgent(t, env, "ruling.guard")
	const id = "R-20261128-01"
	propose := func(key, body string) string {
		t.Helper()
		status, result := hostHTTP(t, "POST", env.server.URL+"/rulings/propose", agent.AccessToken, map[string]any{
			"ruling_id": id, "title": "Routing rule", "topic": "routing", "scope": "workspace",
			"body": body, "source_quote": "The original source.", "idempotency_key": key,
		})
		hostStatus(t, status, 201, result)
		return result["ruling"].(map[string]any)["content_digest"].(string)
	}
	confirm := func(key, digest string) (int, map[string]any) {
		t.Helper()
		return hostHTTP(t, "POST", env.server.URL+"/rulings/"+id+"/confirm", human.AccessToken, map[string]any{
			"idempotency_key": key, "expected_content_digest": digest, "expected_status": "proposed",
		})
	}
	expectError := func(status int, body map[string]any, wantStatus int, code string) {
		t.Helper()
		hostStatus(t, status, wantStatus, body)
		if body["error"].(map[string]any)["code"] != code {
			t.Fatalf("wanted error %s, got %v", code, body)
		}
	}
	original := propose("original", "Use the old host.")
	status, result := hostHTTP(t, "POST", env.server.URL+"/rulings/withdraw", agent.AccessToken, map[string]any{
		"ruling_ids": []string{id}, "idempotency_key": "withdraw",
	})
	hostStatus(t, status, 200, result)
	status, result = confirm("withdrawn", original)
	expectError(status, result, 404, "not_found")
	status, result = hostHTTP(t, "GET", env.server.URL+"/brief/decisions/ruling:"+id, human.AccessToken, nil)
	expectError(status, result, 404, "not_found")

	current := propose("replacement", "Use the new host.")
	status, result = confirm("stale", original)
	expectError(status, result, 409, "ruling_changed")
	status, result = hostHTTP(t, "GET", env.server.URL+"/brief", human.AccessToken, nil)
	hostStatus(t, status, 200, result)
	if rows := result["decisions"].([]any); len(rows) != 1 {
		t.Fatalf("replacement should still be pending: %v", rows)
	}
	status, recorded := confirm("current", current)
	hostStatus(t, status, 200, recorded)
	status, result = confirm("current", current)
	hostStatus(t, status, 200, result)
	if !reflect.DeepEqual(recorded, result) {
		t.Fatalf("guarded confirmation must replay its receipt: %v", result)
	}
	status, result = confirm("other-key", current)
	expectError(status, result, 409, "ruling_already_decided")
	status, result = hostHTTP(t, "GET", env.server.URL+"/brief/decisions/ruling:"+id, human.AccessToken, nil)
	hostStatus(t, status, 200, result)
	ruling := result["decision"].(map[string]any)["ruling_proposal"].(map[string]any)
	if ruling["status"] != "active" || ruling["content_digest"] != current {
		t.Fatalf("wanted current ruling for reconciliation, got %v", ruling)
	}
	status, result = hostHTTP(t, "GET", env.server.URL+"/brief/decisions?limit=0", human.AccessToken, nil)
	hostStatus(t, status, 200, result)
	if result["total"] != float64(0) {
		t.Fatalf("confirmed ruling counted as pending: %v", result)
	}
}

func TestOperatingRulingPageAndConcurrentAliases(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	ctx := context.Background()
	store := env.primitiveStore.(*primitives.Store)
	now := time.Now()
	post := func(ctx context.Context, id, topic string, aliases ...string) error {
		_, err := store.ProposeOperatingRuling(ctx, "author", primitives.OperatingRulingProposal{RulingID: id, Scope: "workspace", Topic: topic, Title: id, Body: "Rule", SourceQuote: "Quote", Aliases: aliases}, now)
		return err
	}
	for i := 0; i < 101; i++ {
		if err := post(ctx, fmt.Sprintf("R-202611%02d-%02d", 1+i/99, i%99+1), "many"); err != nil {
			t.Fatal(err)
		}
	}
	page, revision, cursor, err := store.OperatingRulingPage(ctx, "")
	if err != nil || len(page) != 100 || (cursor == "" || cursor == page[99].RulingID) {
		t.Fatalf("first page length=%d cursor=%q err=%v", len(page), cursor, err)
	}
	tail, revisionAgain, cursor, err := store.OperatingRulingPage(ctx, cursor)
	if err != nil || len(tail) != 1 || cursor != "" || revisionAgain != revision {
		t.Fatalf("last page length=%d cursor=%q err=%v", len(tail), cursor, err)
	}
	errorsSeen := make(chan error, 2)
	for _, id := range []string{"R-20261128-01", "R-20261128-02"} {
		go func() { errorsSeen <- post(ctx, id, "many", "shared-alias") }()
	}
	first, second := <-errorsSeen, <-errorsSeen
	if !((first == nil && second == primitives.ErrConflict) || (second == nil && first == primitives.ErrConflict)) {
		t.Fatalf("one write must own the alias: %v, %v", first, second)
	}

	// Two agents can file before either sees an active rule. The second
	// confirmation must revalidate against the winner's committed state.
	submissions := []string{"R-20261129-01", "R-20261129-02"}
	for _, id := range submissions {
		if err := post(ctx, id, "competing"); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range submissions {
		go func() {
			_, err := store.ConfirmOperatingRuling(ctx, "human", id, primitives.OperatingRulingDecision{}, now)
			errorsSeen <- err
		}()
	}
	first, second = <-errorsSeen, <-errorsSeen
	if first == nil {
		first, second = second, first
	}
	var missing *primitives.RulingRelationsRequired
	if second != nil || !errors.As(first, &missing) || len(missing.Missing) != 1 {
		t.Fatalf("one confirmation must seek a relation to the winner: %v, %v", first, second)
	}
}

func TestOperatingRulingImportedHistory(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	store := env.primitiveStore.(*primitives.Store)
	ctx, now := context.Background(), time.Now()
	propose := func(id, hint, successor string, relations ...primitives.OperatingRulingRelation) {
		t.Helper()
		_, err := store.ProposeOperatingRuling(ctx, "importer", primitives.OperatingRulingProposal{
			RulingID: id, Scope: "account", Topic: "import-" + id[2:], Title: id, Body: "Rule", SourceQuote: "Quote",
			StatusHint: hint, SupersededByHint: successor, Relations: relations,
		}, now)
		if err != nil {
			t.Fatal(err)
		}
	}
	confirm := func(id, status, successor string) {
		t.Helper()
		r, err := store.ConfirmOperatingRuling(ctx, "human", id, primitives.OperatingRulingDecision{}, now)
		if err != nil || r.Status != status || r.SupersededBy != successor || r.DecidedAt == "" {
			t.Fatalf("confirm %s: status %q, successor %q, decided at %q, err %v", id, r.Status, r.SupersededBy, r.DecidedAt, err)
		}
	}
	retired, current := "R-20261126-01", "R-20261126-02"
	propose(retired, "superseded", current)
	propose(current, "active", "", primitives.OperatingRulingRelation{Kind: "supersedes", RulingID: retired})
	confirm(retired, "superseded", current)
	confirm(current, "active", "")
	confirm(retired, "superseded", current)
	retired, current = "R-20261126-03", "R-20261126-04"
	propose(retired, "superseded", current)
	propose(current, "active", "", primitives.OperatingRulingRelation{Kind: "supersedes", RulingID: retired})
	confirm(current, "active", "")
	confirm(retired, "superseded", current)
	for i, hint := range []string{"revoked", "spent", "historical"} {
		id := fmt.Sprintf("R-20261127-%02d", i+1)
		propose(id, hint, "")
		status := "revoked"
		if hint == "historical" {
			status = "active" // Explicit human approval of an unresolved historical entry.
		}
		confirm(id, status, "")
	}
}
