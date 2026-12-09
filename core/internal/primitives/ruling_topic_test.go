package primitives

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"agent-nexus-core/internal/askpolicy"
)

func newRulingTopicStore(t *testing.T) (*Store, func(string, ...OperatingRulingRelation) string, time.Time) {
	t.Helper()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	propose := func(id string, relations ...OperatingRulingRelation) string {
		t.Helper()
		if _, err := s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
			RulingID: id, Scope: "workspace", Topic: "deploy", Title: "Rule " + id,
			Body: "Body " + id, SourceQuote: "Quote", Relations: relations,
		}, now); err != nil {
			t.Fatalf("propose %s: %v", id, err)
		}
		return id
	}
	return s, propose, now
}

func rulingStatus(t *testing.T, s *Store, id string) (string, string) {
	t.Helper()
	var status, by string
	if err := s.db.QueryRowContext(context.Background(), `SELECT status,superseded_by FROM standing_rulings WHERE ruling_id=?`, id).Scan(&status, &by); err != nil {
		t.Fatal(err)
	}
	return status, by
}

// Confirming a ruling supersedes ordinary competing proposals in its topic,
// but a losing proposal keeps its place when its own relations declare it
// independent of, an amendment to, or a successor of the winner.
func TestConfirmSupersedesTopicProposalsRespectingLoserRelations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, propose, now := newRulingTopicStore(t)
	winner := propose("R-20261209-01")
	competing := propose("R-20261209-02")
	independent := propose("R-20261209-03", OperatingRulingRelation{Kind: "independent", RulingID: winner})
	amends := propose("R-20261209-04", OperatingRulingRelation{Kind: "amends", RulingID: winner})
	successor := propose("R-20261209-05", OperatingRulingRelation{Kind: "supersedes", RulingID: winner})
	// A relation to some other ruling does not shield a competitor of the winner.
	elsewhere := propose("R-20261209-06", OperatingRulingRelation{Kind: "independent", RulingID: competing})
	other, err := s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: "R-20261209-07", Scope: "workspace", Topic: "review", Title: "Other topic",
		Body: "Body", SourceQuote: "Quote",
	}, now)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.ConfirmOperatingRuling(ctx, "human", winner, OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		winner: "active", competing: "superseded", elsewhere: "superseded",
		independent: "proposed", amends: "proposed", successor: "proposed", other.RulingID: "proposed",
	} {
		status, by := rulingStatus(t, s, id)
		if status != want {
			t.Errorf("%s status = %q, want %q", id, status, want)
		}
		if want == "superseded" && by != winner {
			t.Errorf("%s superseded_by = %q, want %q", id, by, winner)
		}
	}
	// The kept amendment still confirms on top of the winner.
	if _, err := s.ConfirmOperatingRuling(ctx, "human", amends, OperatingRulingDecision{}, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("confirm kept amendment: %v", err)
	}
	if status, _ := rulingStatus(t, s, winner); status != "active" {
		t.Fatalf("amendment changed the winner to %q", status)
	}
}

// The winner's own independent or amends relation also keeps a proposal open.
func TestConfirmKeepsProposalsTheWinnerRelatesTo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, propose, now := newRulingTopicStore(t)
	kept := propose("R-20261209-01")
	winner := propose("R-20261209-02", OperatingRulingRelation{Kind: "independent", RulingID: kept})
	if _, err := s.ConfirmOperatingRuling(ctx, "human", winner, OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if status, _ := rulingStatus(t, s, kept); status != "proposed" {
		t.Fatalf("kept proposal status = %q", status)
	}
}

func setOpsAgent(t *testing.T, s *Store, ops string, now time.Time) {
	t.Helper()
	rules := askpolicy.Default()
	rules.Routing = &askpolicy.Routing{OpsAgent: ops}
	raw, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(context.Background(), `INSERT INTO ask_policy(version,status,rules_json,digest,created_by,created_at) VALUES (1,'active',?,?,'human',?)`,
		string(raw), askpolicy.Digest(raw, ""), now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
}

// The workspace ops agent withdraws another agent's proposal only when it names
// the active ruling in the same scope and topic that replaced it, with a reason.
func TestOpsAgentWithdrawNeedsActiveSupersederAndReason(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, propose, now := newRulingTopicStore(t)
	winner := propose("R-20261209-01")
	kept := propose("R-20261209-02", OperatingRulingRelation{Kind: "amends", RulingID: winner})
	if _, err := s.ConfirmOperatingRuling(ctx, "human", winner, OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	const reason = "Replaced by the confirmed deploy ruling."
	withdraw := func(actor, by, why string) error {
		_, err := s.WithdrawOperatingRulingsAudited(ctx, actor, false, []string{kept}, by, why, now.Add(2*time.Minute))
		return err
	}
	if err := withdraw("actor:ops", winner, reason); !errors.Is(err, ErrRulingNotYours) {
		t.Fatalf("withdraw before ops agent is configured: %v", err)
	}
	setOpsAgent(t, s, "actor:ops", now)
	for name, err := range map[string]error{
		"other agent":    withdraw("actor:someone", winner, reason),
		"short reason":   withdraw("actor:ops", winner, "short"),
		"not active":     withdraw("actor:ops", kept, reason),
		"missing ruling": withdraw("actor:ops", "R-20261209-99", reason),
		"no superseder":  withdraw("actor:ops", "", reason),
	} {
		if !errors.Is(err, ErrRulingNotYours) {
			t.Errorf("%s: err = %v, want ErrRulingNotYours", name, err)
		}
	}
	if err := withdraw("ops", winner, reason); err != nil {
		t.Fatalf("ops agent withdraw: %v", err)
	}
	var record string
	if err := s.db.QueryRowContext(ctx, `SELECT record_json FROM standing_ruling_withdrawals WHERE ruling_id=?`, kept).Scan(&record); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(record), &got); err != nil {
		t.Fatal(err)
	}
	if got["withdrawal_reason"] != reason || got["withdrawal_superseded_by"] != winner {
		t.Fatalf("withdrawal record = %v", got)
	}
}

func rulingRelations(t *testing.T, s *Store, id string) []OperatingRulingRelation {
	t.Helper()
	var raw string
	if err := s.db.QueryRowContext(context.Background(), `SELECT relations_json FROM standing_rulings WHERE ruling_id=?`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var relations []OperatingRulingRelation
	if err := json.Unmarshal([]byte(raw), &relations); err != nil {
		t.Fatal(err)
	}
	return relations
}

func hasRulingRelation(relations []OperatingRulingRelation, id string) bool {
	for _, rel := range relations {
		if rel.RulingID == id {
			return true
		}
	}
	return false
}

// A competitor superseded by topic confirmation no longer pins a proposal that
// was kept open. The competitor cannot be withdrawn, so its edge to that
// proposal would otherwise block the proposal, including an ops-agent withdraw.
func TestSupersededCompetitorDoesNotBlockWithdrawal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, propose, now := newRulingTopicStore(t)
	winner := propose("R-20261209-01")
	kept := propose("R-20261209-02", OperatingRulingRelation{Kind: "amends", RulingID: winner})
	other := propose("R-20261209-03")
	competitor := propose("R-20261209-04",
		OperatingRulingRelation{Kind: "independent", RulingID: kept},
		OperatingRulingRelation{Kind: "independent", RulingID: other},
	)
	if _, err := s.ConfirmOperatingRuling(ctx, "human", winner, OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{other, competitor} {
		status, by := rulingStatus(t, s, id)
		if status != "superseded" || by != winner {
			t.Fatalf("%s status = %q by %q", id, status, by)
		}
	}
	if status, _ := rulingStatus(t, s, kept); status != "proposed" {
		t.Fatalf("kept proposal status = %q", status)
	}
	relations := rulingRelations(t, s, competitor)
	if hasRulingRelation(relations, kept) || !hasRulingRelation(relations, other) {
		t.Fatalf("competitor relations = %+v", relations)
	}
	setOpsAgent(t, s, "actor:ops", now)
	if _, err := s.WithdrawOperatingRulingsAudited(ctx, "ops", false, []string{kept}, winner, "Replaced by the confirmed deploy ruling.", now.Add(2*time.Minute)); err != nil {
		t.Fatalf("ops withdraw kept proposal: %v", err)
	}
}

// An explicit supersedes of a same-scope proposal drops that proposal's edges
// to proposals that stay open. The amendment names the winner, so the winner
// itself does not pin it; only the superseded competitor would.
func TestExplicitSupersedeReleasesOpenProposal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, _, now := newRulingTopicStore(t)
	const kept, competitor, winner = "R-20261209-01", "R-20261209-02", "R-20261209-03"
	// The amendment names the winner before that row exists, which an import may do.
	if _, err := s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: kept, Scope: "workspace", Topic: "deploy", Title: "Kept",
		Body: "Body", SourceQuote: "Quote", StatusHint: "active",
		Relations: []OperatingRulingRelation{{Kind: "amends", RulingID: winner}},
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: competitor, Scope: "workspace", Topic: "deploy", Title: "Competitor",
		Body: "Body", SourceQuote: "Quote",
		Relations: []OperatingRulingRelation{{Kind: "independent", RulingID: kept}},
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: winner, Scope: "workspace", Topic: "deploy", Title: "Winner",
		Body: "Body", SourceQuote: "Quote",
		Relations: []OperatingRulingRelation{{Kind: "supersedes", RulingID: competitor}},
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmOperatingRuling(ctx, "human", winner, OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if status, by := rulingStatus(t, s, competitor); status != "superseded" || by != winner {
		t.Fatalf("competitor status = %q by %q", status, by)
	}
	if status, _ := rulingStatus(t, s, kept); status != "proposed" {
		t.Fatalf("kept proposal status = %q", status)
	}
	if relations := rulingRelations(t, s, competitor); hasRulingRelation(relations, kept) {
		t.Fatalf("explicitly superseded proposal still names %s: %+v", kept, relations)
	}
	if _, err := s.WithdrawOperatingRulings(ctx, "human", true, []string{kept}, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("withdraw kept proposal: %v", err)
	}
}

// A confirm that finishes superseded is not an active replacement, so it does
// not retire the proposals it names. An active confirm still does, including
// when the proposal is outside the confirmer's topic and the topic sweep
// cannot see it.
func TestNonActiveConfirmDoesNotSupersedeProposals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name            string
		hint            string
		targetTopic     string
		wantErr         bool
		confirmerStatus string
		targetStatus    string
	}{
		{name: "active", hint: "", targetTopic: "review", confirmerStatus: "active", targetStatus: "superseded"},
		{name: "active hint", hint: "active", targetTopic: "review", confirmerStatus: "active", targetStatus: "superseded"},
		{name: "historical", hint: "historical", targetTopic: "review", confirmerStatus: "active", targetStatus: "superseded"},
		{name: "superseded import", hint: "superseded", targetTopic: "deploy", wantErr: true, confirmerStatus: "proposed", targetStatus: "proposed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			s, _, now := newRulingTopicStore(t)
			const target, confirmer = "R-20261209-01", "R-20261209-02"
			if _, err := s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
				RulingID: target, Scope: "workspace", Topic: tc.targetTopic, Title: "Target",
				Body: "Body", SourceQuote: "Quote",
			}, now); err != nil {
				t.Fatal(err)
			}
			successor := ""
			if tc.hint == "superseded" {
				successor = "R-20261209-03"
			}
			if _, err := s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
				RulingID: confirmer, Scope: "workspace", Topic: "deploy", Title: "Confirmer",
				Body: "Body", SourceQuote: "Quote", StatusHint: tc.hint, SupersededByHint: successor,
				Relations: []OperatingRulingRelation{{Kind: "supersedes", RulingID: target}},
			}, now); err != nil {
				t.Fatal(err)
			}
			_, err := s.ConfirmOperatingRuling(ctx, "human", confirmer, OperatingRulingDecision{}, now.Add(time.Minute))
			if tc.wantErr {
				if !errors.Is(err, ErrRulingRelationChanged) {
					t.Fatalf("confirm: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if status, _ := rulingStatus(t, s, confirmer); status != tc.confirmerStatus {
				t.Fatalf("confirmer status = %q, want %q", status, tc.confirmerStatus)
			}
			status, by := rulingStatus(t, s, target)
			if status != tc.targetStatus {
				t.Fatalf("target status = %q, want %q", status, tc.targetStatus)
			}
			if tc.targetStatus == "superseded" && by != confirmer {
				t.Fatalf("target superseded_by = %q, want %q", by, confirmer)
			}
		})
	}
}

func TestExplicitSupersedePreservesEdgeToTopicCompetitorClosedTogether(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, _, now := newRulingTopicStore(t)
	const competitor, openKeep, explicit, winner = "R-20261209-01", "R-20261209-02", "R-20261209-03", "R-20261209-04"
	for _, p := range []OperatingRulingProposal{
		{RulingID: competitor, Scope: "workspace", Topic: "deploy", Title: "Competitor", Body: "Body", SourceQuote: "Quote"},
		{RulingID: openKeep, Scope: "workspace", Topic: "billing", Title: "Open keep", Body: "Body", SourceQuote: "Quote"},
		{
			RulingID: explicit, Scope: "workspace", Topic: "other", Title: "Explicit target", Body: "Body", SourceQuote: "Quote",
			Relations: []OperatingRulingRelation{
				{Kind: "independent", RulingID: competitor},
				{Kind: "independent", RulingID: openKeep},
			},
		},
		{
			RulingID: winner, Scope: "workspace", Topic: "deploy", Title: "Winner", Body: "Body", SourceQuote: "Quote",
			Relations: []OperatingRulingRelation{
				{Kind: "supersedes", RulingID: explicit},
			},
		},
	} {
		if _, err := s.ProposeOperatingRuling(ctx, "author", p, now); err != nil {
			t.Fatalf("propose %s: %v", p.RulingID, err)
		}
	}
	if _, err := s.ConfirmOperatingRuling(ctx, "human", winner, OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	for _, id := range []string{explicit, competitor} {
		if status, by := rulingStatus(t, s, id); status != "superseded" || by != winner {
			t.Fatalf("%s = (%q, %q), want (superseded, %s)", id, status, by, winner)
		}
	}
	got := rulingRelations(t, s, explicit)
	if len(got) != 1 || got[0].RulingID != competitor || got[0].Kind != "independent" {
		t.Fatalf("explicit relations = %+v, want [{Kind:independent RulingID:%s}]", got, competitor)
	}
	if _, err := s.WithdrawOperatingRulings(ctx, "author", false, []string{openKeep}, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("withdraw still-open %s: %v", openKeep, err)
	}
}
