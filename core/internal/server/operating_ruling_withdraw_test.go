package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

// Withdrawing proposals releases their names so a merged ruling can carry
// them, and an agent confirms the merged ruling only on a recorded human
// decision that names it.
func TestOperatingRulingWithdrawMergeAndRecordedConfirm(t *testing.T) {
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	ctx := context.Background()
	store := env.primitiveStore.(*primitives.Store)
	human := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "merge-human", "merge-human-actor", "merge-human", "merge-human-token")
	author := seedNotificationTestAgent(t, env, "ruling.author")
	other := seedNotificationTestAgent(t, env, "ruling.other")
	post := func(path, token string, body map[string]any) (int, map[string]any) {
		t.Helper()
		return hostHTTP(t, "POST", env.server.URL+path, token, body)
	}
	propose := func(token, id, key string, aliases []string, relations ...map[string]string) (int, map[string]any) {
		t.Helper()
		return post("/rulings/propose", token, map[string]any{
			"ruling_id": id, "title": "Rule " + id, "topic": "deploy", "scope": "workspace",
			"body": "Body " + id, "source_quote": "Quote", "idempotency_key": key, "aliases": aliases, "relations": relations,
		})
	}
	withdraw := func(token, key string, ids ...string) (int, map[string]any) {
		t.Helper()
		return post("/rulings/withdraw", token, map[string]any{"ruling_ids": ids, "idempotency_key": key})
	}
	confirm := func(token, id, key, ref string) (int, map[string]any) {
		t.Helper()
		body := map[string]any{"idempotency_key": key}
		if ref != "" {
			body["decision_ref"] = ref
		}
		return post("/rulings/"+id+"/confirm", token, body)
	}
	a, b, c := "R-20261112-01", "R-20261114-01", "R-20261120-02"
	status, payload := propose(author.AccessToken, a, "a", []string{"R1"})
	hostStatus(t, status, 201, payload)
	status, payload = propose(author.AccessToken, b, "b", []string{"R17"}, map[string]string{"kind": "amends", "ruling_id": a})
	hostStatus(t, status, 201, payload)
	status, payload = propose(other.AccessToken, c, "c", []string{"R28"})
	hostStatus(t, status, 201, payload)

	// Another agent's proposal is not yours to withdraw; nothing changes.
	status, payload = withdraw(author.AccessToken, "w-foreign", a, b, c)
	hostStatus(t, status, 403, payload)
	// A remaining proposal that relates to one in the set blocks it.
	status, payload = withdraw(author.AccessToken, "w-dangling", a)
	hostStatus(t, status, 409, payload)
	if !strings.Contains(fmt.Sprint(payload), b) {
		t.Fatalf("dangling relation was not named: %v", payload)
	}
	status, payload = withdraw(author.AccessToken, "w-own", a, b)
	hostStatus(t, status, 200, payload)
	status, replay := withdraw(author.AccessToken, "w-own", a, b)
	hostStatus(t, status, 200, replay)
	// A human may withdraw any proposal.
	status, payload = withdraw(human.AccessToken, "w-human", c)
	hostStatus(t, status, 200, payload)
	if pending, _, err := store.OperatingRulingDecisions(ctx, time.Now()); err != nil || len(pending) != 0 {
		t.Fatalf("withdrawn proposals still reach Decide: %v %v", pending, err)
	}

	// The merged ruling carries the withdrawn IDs and their legacy names.
	merged := "R-20261128-02"
	status, payload = propose(author.AccessToken, merged, "merged", []string{a, b, c, "R1", "R17", "R28"})
	hostStatus(t, status, 201, payload)
	// A live ruling's ID cannot become another ruling's alias.
	status, payload = propose(author.AccessToken, "R-20261128-03", "steal", []string{merged})
	hostStatus(t, status, 409, payload)
	// Nor can a withdrawn ID be proposed again once a ruling holds it.
	status, payload = propose(author.AccessToken, a, "again", nil)
	hostStatus(t, status, 409, payload)

	note := func(text, decidedBy string) string {
		t.Helper()
		p := map[string]any{"kind": "card_message", "text": text}
		if decidedBy != "" {
			p["decided_by"] = decidedBy
		}
		event, err := store.AppendEvent(ctx, author.ActorID, map[string]any{"type": "message_posted", "thread_id": "rulings", "refs": []string{"thread:rulings"}, "payload": p})
		if err != nil {
			t.Fatal(err)
		}
		return "event:" + fmt.Sprint(event["id"])
	}
	// Without a human's auth-admin grant an agent cannot confirm at all.
	status, payload = confirm(author.AccessToken, merged, "not-admin", note("Decided: confirm "+merged, "David"))
	hostStatus(t, status, 403, payload)
	hp, err := env.authStore.AuthenticateAccessToken(ctx, human.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	ap, err := env.authStore.AuthenticateAccessToken(ctx, author.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = env.authStore.SetAuthAdmin(ctx, ap.AgentID, true, hp); err != nil {
		t.Fatal(err)
	}
	status, payload = confirm(author.AccessToken, merged, "no-ref", "")
	hostStatus(t, status, 403, payload)
	foreign, err := store.AppendEvent(ctx, other.ActorID, map[string]any{"type": "message_posted", "thread_id": "rulings", "refs": []string{"thread:rulings"}, "payload": map[string]any{"text": "Confirm " + merged, "decided_by": "David"}})
	if err != nil {
		t.Fatal(err)
	}
	status, payload = confirm(author.AccessToken, merged, "foreign", "event:"+fmt.Sprint(foreign["id"]))
	hostStatus(t, status, 400, payload)
	status, payload = confirm(author.AccessToken, merged, "undecided", note("Confirm "+merged, ""))
	hostStatus(t, status, 400, payload)
	status, payload = confirm(author.AccessToken, merged, "unrelated", note("Confirm R-20261128-09", "David"))
	hostStatus(t, status, 400, payload)
	status, payload = confirm(author.AccessToken, merged, "missing", "event:missing")
	hostStatus(t, status, 400, payload)
	decision := note("Decided: confirm "+merged+" as the deploy ruling.", "David")
	status, payload = confirm(author.AccessToken, merged, "decided", decision)
	hostStatus(t, status, 200, payload)
	ruling := payload["ruling"].(map[string]any)
	if ruling["status"] != "active" || ruling["decision_recorded"] != true || ruling["decision_ref"] != nil || ruling["decided_for"] != "David" || fmt.Sprint(ruling["decided_by"]) == "" {
		t.Fatalf("recorded confirmation lost its provenance or exposed the event: %v", ruling)
	}
	page, _, _, err := store.OperatingRulingPage(ctx, "")
	if err != nil || len(page) != 1 || page[0].RulingID != merged || len(page[0].Aliases) != 6 || page[0].DecisionRef != decision {
		t.Fatalf("projection after merge: %+v %v", page, err)
	}
	// Active rulings are not withdrawable.
	status, payload = withdraw(human.AccessToken, "w-active", merged)
	hostStatus(t, status, 409, payload)
	// Every withdrawn proposal is archived whole.
	var archived int
	if err := env.workspace.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM standing_ruling_withdrawals WHERE ruling_id IN (?,?,?) AND json_extract(record_json,'$.body') LIKE 'Body %'`, a, b, c).Scan(&archived); err != nil || archived != 3 {
		t.Fatalf("withdrawn proposals were not archived: %d %v", archived, err)
	}
	// The storage guard sees referrers the caller's scope may hide, and
	// deletes only rows marked for withdrawal.
	for _, id := range []string{"R-20261128-04", "R-20261128-05"} {
		status, payload = propose(author.AccessToken, id, "guard-"+id, nil, map[string]string{"kind": "independent", "ruling_id": merged})
		hostStatus(t, status, 201, payload)
	}
	db := env.workspace.DB()
	if _, err := db.ExecContext(ctx, `DELETE FROM standing_rulings WHERE ruling_id='R-20261128-04'`); err == nil || !strings.Contains(err.Error(), "still referenced") {
		t.Fatalf("an unmarked proposal was deleted: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE standing_rulings SET relations_json='[{"kind":"independent","ruling_id":"R-20261128-02"},{"kind":"amends","ruling_id":"R-20261128-04"}]' WHERE ruling_id='R-20261128-05'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE standing_rulings SET status='withdrawing' WHERE ruling_id='R-20261128-04'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM standing_rulings WHERE ruling_id='R-20261128-04'`); err == nil || !strings.Contains(err.Error(), "still referenced") {
		t.Fatalf("a referenced proposal was deleted: %v", err)
	}
}
