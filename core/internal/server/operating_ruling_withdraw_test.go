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
// them, and an agent confirms the merged ruling only on an ask that names it
// and that a human answered with Confirm.
func TestOperatingRulingWithdrawMergeAndAnsweredConfirm(t *testing.T) {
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
	// A retry with a new key after the withdrawal committed still succeeds,
	// proven by the archive; an ID that never existed is not found.
	status, payload = withdraw(author.AccessToken, "w-own-retry", a, b)
	hostStatus(t, status, 200, payload)
	status, payload = withdraw(author.AccessToken, "w-typo", "R-20261112-09")
	hostStatus(t, status, 404, payload)
	// The archive proves only the caller's own withdrawals.
	status, payload = withdraw(other.AccessToken, "w-probe", a)
	hostStatus(t, status, 404, payload)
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
	digest := fmt.Sprint(payload["ruling"].(map[string]any)["content_digest"])
	if !strings.HasPrefix(digest, merged+"@") {
		t.Fatalf("missing content digest: %v", payload)
	}
	// A live ruling's ID cannot become another ruling's alias.
	status, payload = propose(author.AccessToken, "R-20261128-03", "steal", []string{merged})
	hostStatus(t, status, 409, payload)
	// Nor can a withdrawn ID be proposed again once a ruling holds it.
	status, payload = propose(author.AccessToken, a, "again", nil)
	hostStatus(t, status, 409, payload)

	ask := func(title string) string {
		t.Helper()
		event, err := store.AppendEvent(ctx, author.ActorID, map[string]any{"type": "human_attention_requested", "thread_id": "rulings", "refs": []string{"thread:rulings"},
			"payload": map[string]any{"kind": "ask", "title": title, "details": "Rulings:\n- " + digest, "requester_actor_id": author.ActorID, "subject_ref": "thread:rulings", "response_proposals": []string{"Confirm all", "Hold"}}})
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(event["id"])
	}
	answer := func(askID, responder, outcome, text string) {
		t.Helper()
		_, _, err := store.AppendHumanAttentionResponse(ctx, responder, askID, "inbox:"+askID, "", "", map[string]any{
			"type": "human_attention_responded", "thread_id": "rulings", "refs": []string{"event:" + askID, "thread:rulings"},
			"payload": map[string]any{"request_event_ref": "event:" + askID, "requester_actor_id": author.ActorID, "responding_actor_id": responder, "outcome": outcome, "response_text": text, "subject_ref": "thread:rulings"},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	status, payload = confirm(author.AccessToken, merged, "no-ref", "")
	hostStatus(t, status, 403, payload)
	unanswered := ask("Confirm " + merged + "?")
	status, payload = confirm(author.AccessToken, merged, "unanswered", "event:"+unanswered)
	hostStatus(t, status, 400, payload)
	held := ask("Confirm " + merged + "?")
	answer(held, human.ActorID, "answered", "Hold")
	status, payload = confirm(author.AccessToken, merged, "held", "event:"+held)
	hostStatus(t, status, 400, payload)
	byAgent := ask("Confirm " + merged + "?")
	answer(byAgent, other.ActorID, "answered", "Confirm all")
	status, payload = confirm(author.AccessToken, merged, "by-agent", "event:"+byAgent)
	hostStatus(t, status, 400, payload)
	unrelated, err := store.AppendEvent(ctx, author.ActorID, map[string]any{"type": "human_attention_requested", "thread_id": "rulings", "refs": []string{"thread:rulings"},
		"payload": map[string]any{"kind": "ask", "title": "Confirm R-20261128-09?", "details": "- R-20261128-09@0000000000000000", "requester_actor_id": author.ActorID, "subject_ref": "thread:rulings"}})
	if err != nil {
		t.Fatal(err)
	}
	answer(fmt.Sprint(unrelated["id"]), human.ActorID, "answered", "Confirm all")
	status, payload = confirm(author.AccessToken, merged, "unrelated", "event:"+fmt.Sprint(unrelated["id"]))
	hostStatus(t, status, 400, payload)
	review, err := store.AppendEvent(ctx, author.ActorID, map[string]any{"type": "human_attention_requested", "thread_id": "rulings", "refs": []string{"thread:rulings"},
		"payload": map[string]any{"kind": "review", "title": "Grant access for " + merged, "requester_actor_id": author.ActorID, "subject_ref": "thread:rulings"}})
	if err != nil {
		t.Fatal(err)
	}
	answer(fmt.Sprint(review["id"]), human.ActorID, "approved", "Approve")
	status, payload = confirm(author.AccessToken, merged, "review", "event:"+fmt.Sprint(review["id"]))
	hostStatus(t, status, 400, payload)
	hidden, err := store.AppendEvent(ctx, author.ActorID, map[string]any{"type": "human_attention_requested", "thread_id": "rulings", "refs": []string{"thread:rulings"},
		"payload": map[string]any{"kind": "ask", "title": "Proceed?", "requester_actor_id": author.ActorID, "subject_ref": "thread:rulings", "note": digest}})
	if err != nil {
		t.Fatal(err)
	}
	answer(fmt.Sprint(hidden["id"]), human.ActorID, "answered", "Confirm all")
	status, payload = confirm(author.AccessToken, merged, "hidden", "event:"+fmt.Sprint(hidden["id"]))
	hostStatus(t, status, 400, payload)
	status, payload = confirm(author.AccessToken, merged, "missing", "event:missing")
	hostStatus(t, status, 400, payload)
	for n, reply := range []string{"Confirm R-20261128-09", "Confirm all except " + merged} {
		unselected := ask("Confirm " + merged + " and R-20261128-09?")
		answer(unselected, human.ActorID, "answered", reply)
		status, payload = confirm(author.AccessToken, merged, fmt.Sprintf("unselected-%d", n), "event:"+unselected)
		hostStatus(t, status, 400, payload)
	}
	// A revised ask no longer counts, whatever the human then answered.
	revised := ask("Confirm " + merged + "?")
	if _, err := env.workspace.DB().ExecContext(ctx, `INSERT INTO ask_presentation_heads(ask_id,revision,event_id) VALUES(?,1,?)`, revised, revised); err != nil {
		t.Fatal(err)
	}
	answer(revised, human.ActorID, "answered", "Confirm all")
	status, payload = confirm(author.AccessToken, merged, "revised", "event:"+revised)
	hostStatus(t, status, 400, payload)
	decided := ask("Confirm " + merged + " as the deploy ruling?")
	answer(decided, human.ActorID, "answered", "Confirm all")
	status, payload = confirm(author.AccessToken, merged, "decided", "event:"+decided)
	hostStatus(t, status, 200, payload)
	ruling := payload["ruling"].(map[string]any)
	if ruling["status"] != "active" || ruling["decision_recorded"] != true || ruling["decision_ref"] != nil || ruling["decided_for"] != "merge-human" || fmt.Sprint(ruling["decided_by"]) == "" {
		t.Fatalf("answered confirmation lost its provenance or exposed the ask: %v", ruling)
	}
	page, _, _, err := store.OperatingRulingPage(ctx, "")
	if err != nil || len(page) != 1 || page[0].RulingID != merged || len(page[0].Aliases) != 6 || page[0].DecisionRef != "event:"+decided {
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
	// An answered ask covers only the content it listed: a withdrawn and
	// reproposed ID with other text needs a new ask.
	stale := "R-20261128-06"
	status, payload = propose(author.AccessToken, stale, "stale-a", nil, map[string]string{"kind": "independent", "ruling_id": merged}, map[string]string{"kind": "independent", "ruling_id": "R-20261128-05"})
	hostStatus(t, status, 201, payload)
	staleDigest := fmt.Sprint(payload["ruling"].(map[string]any)["content_digest"])
	staleAsk, err := store.AppendEvent(ctx, author.ActorID, map[string]any{"type": "human_attention_requested", "thread_id": "rulings", "refs": []string{"thread:rulings"},
		"payload": map[string]any{"kind": "ask", "title": "Confirm " + stale + "?", "details": "- " + staleDigest, "requester_actor_id": author.ActorID, "subject_ref": "thread:rulings"}})
	if err != nil {
		t.Fatal(err)
	}
	answer(fmt.Sprint(staleAsk["id"]), human.ActorID, "answered", "Confirm all")
	status, payload = withdraw(author.AccessToken, "w-stale", stale)
	hostStatus(t, status, 200, payload)
	status, payload = post("/rulings/propose", author.AccessToken, map[string]any{
		"ruling_id": stale, "title": "Rule " + stale, "topic": "deploy", "scope": "workspace", "body": "Different body", "source_quote": "Quote", "idempotency_key": "stale-b",
		"relations": []map[string]string{{"kind": "independent", "ruling_id": merged}, {"kind": "independent", "ruling_id": "R-20261128-05"}},
	})
	hostStatus(t, status, 201, payload)
	status, payload = confirm(author.AccessToken, stale, "stale", "event:"+fmt.Sprint(staleAsk["id"]))
	hostStatus(t, status, 400, payload)
	// An ask that does not list an active ruling's digest never reports a
	// confirmation of it.
	other1 := ask("Confirm something else?")
	if _, err := env.workspace.DB().ExecContext(ctx, `UPDATE events SET payload_json=json_set(payload_json,'$.payload.details','- R-20261128-09@0000000000000000') WHERE id=?`, other1); err != nil {
		t.Fatal(err)
	}
	answer(other1, human.ActorID, "answered", "Confirm all")
	status, payload = confirm(author.AccessToken, merged, "active-unlisted", "event:"+other1)
	hostStatus(t, status, 400, payload)
}
