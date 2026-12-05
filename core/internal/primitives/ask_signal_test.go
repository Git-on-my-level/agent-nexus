package primitives

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"agent-nexus-core/internal/askpolicy"
)

func TestRouteOpsHygiene(t *testing.T) {
	rules := askpolicy.Default()
	rules.Routing.OpsAgent = "actor:ops"
	loop := map[string]any{"title": "Restore reliable loop runs?", "kind": "ask"}
	routeOpsHygiene(rules, loop, "actor:agent")
	if loop["recipient_actor_id"] != "actor:ops" || loop["category"] != "ops_hygiene" {
		t.Fatal(loop)
	}
	reserved := map[string]any{"title": "Restore reliable loop runs?", "stakes": map[string]any{"cost": "$50"}}
	routeOpsHygiene(rules, reserved, "actor:agent")
	if reserved["category"] != "human_decision" || reserved["recipient_actor_id"] != nil {
		t.Fatal(reserved)
	}
	escalated := map[string]any{
		"title": "Restore reliable loop runs?",
		"escalation": map[string]any{
			"reason":    "The loop still fails after a restart.",
			"attempted": "Restarted the worker and checked the last receipt.",
		},
	}
	routeOpsHygiene(rules, escalated, "actor:agent")
	if escalated["category"] != "human_decision" || escalated["routed_to"] != nil {
		t.Fatal(escalated)
	}
	ordinary := map[string]any{"title": "Approve the March payment?"}
	routeOpsHygiene(rules, ordinary, "actor:agent")
	if ordinary["recipient_actor_id"] != nil {
		t.Fatal(ordinary)
	}
}

func TestConfirmSupersedesSameTopicProposals(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	for _, id := range []string{"R-20261205-01", "R-20261205-02"} {
		if _, err = s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
			RulingID: id, Scope: "workspace", Topic: "review",
			Title: id, Body: "One ruling.", SourceQuote: "Use one ruling.",
		}, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.ConfirmOperatingRuling(ctx, "human", "R-20261205-01", OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var status, by string
	if err = ws.DB().QueryRow(`SELECT status, COALESCE(superseded_by,'') FROM standing_rulings WHERE ruling_id='R-20261205-02'`).Scan(&status, &by); err != nil {
		t.Fatal(err)
	}
	if status != "superseded" || by != "R-20261205-01" {
		t.Fatalf("status=%s by=%s", status, by)
	}
}

func TestOpsAgentWithdrawsWithSuccessor(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	rules := askpolicy.Default()
	rules.Routing.OpsAgent = "ops"
	raw, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ws.DB().ExecContext(ctx, `INSERT INTO ask_policy(version,status,rules_json,digest,created_by,created_at) VALUES(1,'active',?, 'digest', 'human', ?)`, string(raw), now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"R-20261205-03", "R-20261205-04"} {
		if _, err = s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
			RulingID: id, Scope: "workspace", Topic: "review",
			Title: id, Body: "One ruling.", SourceQuote: "Use one ruling.",
		}, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.ConfirmOperatingRuling(ctx, "human", "R-20261205-03", OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Confirming the first already superseded the second. File a fresh proposal.
	if _, err = s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: "R-20261205-05", Scope: "workspace", Topic: "review",
		Title: "Later", Body: "Still open.", SourceQuote: "Use one ruling.",
		Relations: []OperatingRulingRelation{{Kind: "independent", RulingID: "R-20261205-03"}},
	}, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.WithdrawOperatingRulingsAudited(ctx, "ops", false, []string{"R-20261205-05"}, "R-20261205-03", "Replaced by the confirmed review ruling.", now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = ws.DB().QueryRow(`SELECT count(*) FROM standing_rulings WHERE ruling_id='R-20261205-05'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("proposal still present: %d %v", n, err)
	}
}

func TestDecisionMootFromLaterNote(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	if _, err = ws.DB().Exec(`INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('note-1','message_posted','2026-12-05T12:00:00Z','human','["card:budget"]','{"payload":{"decided_by":"ada","text":"Approved"}}')`); err != nil {
		t.Fatal(err)
	}
	item := map[string]any{
		"created_at": "2026-12-05T11:00:00Z",
		"subject":    map[string]any{"ref": "card:budget"},
		"event_ref":  "event:ask-1",
	}
	if err = s.AnnotateDecisionMoot(ctx, []map[string]any{item}); err != nil {
		t.Fatal(err)
	}
	flag, _ := item["possibly_moot"].(map[string]any)
	if flag["flagged"] != true || flag["code"] != "subject_decided" {
		t.Fatal(item["possibly_moot"])
	}
}

func TestPrivateDecisionNoteDoesNotFlagPublicCard(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	publicBoard, err := s.CreateBoard(ctx, "owner", map[string]any{"title": "Public"})
	if err != nil {
		t.Fatal(err)
	}
	public, err := s.CreateWork(ctx, "owner", workString(publicBoard["id"]), map[string]any{"title": "Budget"})
	if err != nil {
		t.Fatal(err)
	}
	privateBoard, err := s.CreateBoard(ctx, "owner", map[string]any{"title": "Private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchThread(ctx, "owner", workString(privateBoard["thread_id"]), map[string]any{"pm_actor_id": "owner"}, nil); err != nil {
		t.Fatal(err)
	}
	private, err := s.CreateWork(ctx, "owner", workString(privateBoard["id"]), map[string]any{"title": "Secret"})
	if err != nil {
		t.Fatal(err)
	}
	publicRef := workString(public["ref"])
	if _, err = s.AppendEvent(ctx, "owner", map[string]any{
		"type":      "message_posted",
		"thread_id": workString(private["thread_id"]),
		"refs":      []string{publicRef, workString(private["ref"])},
		"payload":   map[string]any{"decided_by": "ada", "text": "Approved in private"},
	}); err != nil {
		t.Fatal(err)
	}
	item := map[string]any{
		"created_at": "2020-01-01T00:00:00Z",
		"subject":    map[string]any{"ref": publicRef},
		"event_ref":  "event:ask-public",
	}
	stranger := WithAccessScope(ctx, AccessScope{ActorID: "stranger"})
	if err = s.AnnotateDecisionMoot(stranger, []map[string]any{item}); err != nil {
		t.Fatal(err)
	}
	if item["possibly_moot"] != nil {
		t.Fatalf("private note leaked onto the public card: %+v", item["possibly_moot"])
	}
	owner := WithAccessScope(ctx, AccessScope{ActorID: "owner"})
	if err = s.AnnotateDecisionMoot(owner, []map[string]any{item}); err != nil {
		t.Fatal(err)
	}
	flag, _ := item["possibly_moot"].(map[string]any)
	if flag["flagged"] != true || flag["code"] != "subject_decided" || flag["ask_ref"] == "event:" {
		t.Fatalf("owner lost the visible decision: %+v", item["possibly_moot"])
	}
}
