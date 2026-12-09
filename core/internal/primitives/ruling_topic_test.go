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
