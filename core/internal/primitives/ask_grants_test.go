package primitives

import (
	"errors"
	"testing"
	"time"

	"agent-nexus-core/internal/auth"
)

func TestResolveAskChecksGrantChoiceRulingAndStakes(t *testing.T) {
	store, ctx := attentionFixture(t)
	now := time.Now().UTC()
	card, err := store.CreateWork(ctx, "placer", "", map[string]any{"title": "Deployment"})
	if err != nil {
		t.Fatal(err)
	}
	delegate := auth.Principal{ActorID: "preferred", AgentID: "preferred-id", PrincipalKind: "agent"}
	scoped := WithRequestAccessScope(ctx, AccessScope{ActorID: delegate.ActorID})
	rulingID := "R-20261130-01"
	if _, err = store.db.ExecContext(ctx, `INSERT INTO standing_rulings(id,kind,title_key,question,created_by,created_at,ruling_id,ruling_title,topic,body,status)
		VALUES(?,'operating','','','human',?,?, 'Deploy after green checks','deploy','Follow the green checks','active')`, rulingID, now.Format(time.RFC3339Nano), rulingID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.db.ExecContext(ctx, `INSERT INTO standing_ruling_names(name,ruling_id) VALUES(?,?)`, rulingID, rulingID); err != nil {
		t.Fatal(err)
	}
	file := func(title string, irreversible bool) string {
		t.Helper()
		ask, err := store.AppendTaskAttentionEvent(ctx, "placer", map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])}, "payload": map[string]any{
			"kind": "ask", "title": title, "subject_ref": card["ref"], "requester_actor_id": "placer", "recipient_actor_id": "human",
			"response_proposals": []string{"Deploy", "Wait"}, "stakes": map[string]any{"irreversible": irreversible},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return "event:" + anyStringValue(ask["id"])
	}
	ref := file("Deploy now?", false)
	under := "ruling:" + rulingID
	human := auth.Principal{ActorID: "human", AgentID: "human-id", PrincipalKind: string(auth.PrincipalKindHuman)}
	humanScope := WithRequestAccessScope(ctx, AccessScope{ActorID: human.ActorID})
	humanRef := file("Deploy later?", false)
	humanResult, err := store.ResolveAskUnderRuling(humanScope, human, humanRef, under, "Deploy")
	if err != nil {
		t.Fatalf("human resolving under a ruling: %v", err)
	}
	if payload := asMapValue(asMapValue(humanResult["event"])["payload"]); payload["basis"] != under || payload["decided_for"] != "human" {
		t.Fatalf("human answer provenance: %v", humanResult)
	}
	if _, err = store.ResolveAskUnderRuling(scoped, delegate, ref, under, "Deploy"); !errors.Is(err, auth.ErrAuthAdminRequired) {
		t.Fatalf("without grant: %v", err)
	}
	if _, err = store.db.ExecContext(ctx, `UPDATE agents SET metadata_json=json_set(metadata_json,'$.grants',json_array('asks.answer_under_ruling','asks.triage')) WHERE id=?`, delegate.AgentID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.ResolveAskUnderRuling(scoped, delegate, ref, under, "Deploy "); !errors.Is(err, ErrInvalidWorkRequest) {
		t.Fatalf("nonverbatim answer: %v", err)
	}
	if _, err = store.ResolveAskUnderRuling(scoped, delegate, file("Delete permanently?", true), under, "Deploy"); !errors.Is(err, ErrInvalidWorkRequest) {
		t.Fatalf("irreversible ask: %v", err)
	}
	topic, priority := "deploy", "p1"
	triaged, err := store.TriageAsk(scoped, delegate, ref, AskTriage{Topic: &topic, Priority: &priority, Note: "Check deploy status."})
	if err != nil || triaged["topic"] != topic || triaged["priority"] != priority || anyStringValue(triaged["note_event_ref"]) == "" {
		t.Fatalf("triage: %v (%v)", triaged, err)
	}
	result, err := store.ResolveAskUnderRuling(scoped, delegate, ref, under, "Deploy")
	if err != nil {
		t.Fatal(err)
	}
	payload := asMapValue(asMapValue(result["event"])["payload"])
	if payload["basis"] != under || payload["decided_for"] != "human" {
		t.Fatalf("answer provenance: %v", result)
	}
	for human, want := range map[string]int{"human": 2, "other": 0} {
		reader := WithRequestAccessScope(ctx, AccessScope{ActorID: human})
		brief, err := store.Brief(reader, BriefReader{ActorID: human, Kind: "human"}, time.Now())
		if err != nil {
			t.Fatalf("brief for %s: %v", human, err)
		}
		if answers := brief["decided_for_you"].([]map[string]any); len(answers) != want {
			t.Fatalf("answers for %s: %v", human, answers)
		}
	}
	if _, err = store.RevokeOperatingRuling(ctx, "human", rulingID, now); err != nil {
		t.Fatal(err)
	}
	if _, err = store.ResolveAskUnderRuling(scoped, delegate, file("Deploy next?", false), under, "Deploy"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked ruling: %v", err)
	}
}
