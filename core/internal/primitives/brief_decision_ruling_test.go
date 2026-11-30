package primitives

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBriefDecisionResolvesOperatingRuling(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	now := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	const id = "R-20261130-02"
	ref := "ruling:" + id
	if _, err = s.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: id, Scope: "workspace", Topic: "review",
		Title: "Omi: review, deploy, routing and hosts", Body: "One ruling.",
		SourceQuote: "Can you give me one ruling instead?",
	}, now); err != nil {
		t.Fatal(err)
	}
	reader := BriefReader{Kind: "human", ActorID: "reader"}

	for _, raw := range []string{ref, id} {
		got, err := s.BriefDecision(ctx, reader, now, raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got["ref"] != ref || got["inbox_item_id"] != ref || got["kind"] != "ruling_proposal" {
			t.Fatalf("%s identity = %#v", raw, got)
		}
		if got["title"] != "Omi: review, deploy, routing and hosts" {
			t.Fatalf("%s title = %#v", raw, got["title"])
		}
		proposals, _ := got["proposals"].([]string)
		if len(proposals) != 1 || proposals[0] != "Confirm ruling" {
			t.Fatalf("%s proposals = %#v", raw, got["proposals"])
		}
		proposal, _ := got["ruling_proposal"].(map[string]any)
		if proposal["status"] != "proposed" || proposal["ruling_id"] != id {
			t.Fatalf("%s ruling_proposal = %#v", raw, proposal)
		}
	}

	if _, err = s.BriefDecision(ctx, reader, now, "ruling:R-20261130-99"); !errors.Is(err, ErrBriefDecisionNotFound) {
		t.Fatalf("missing ruling: %v", err)
	}

	if _, err = s.ConfirmOperatingRuling(ctx, "human", id, OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	confirmed, err := s.BriefDecision(ctx, reader, now.Add(time.Minute), ref)
	if err != nil {
		t.Fatal(err)
	}
	if proposals, _ := confirmed["proposals"].([]string); len(proposals) != 0 {
		t.Fatalf("confirmed proposals = %#v", confirmed["proposals"])
	}
	proposal, _ := confirmed["ruling_proposal"].(map[string]any)
	if proposal["status"] != "active" {
		t.Fatalf("confirmed status = %#v", proposal)
	}

	if _, err = s.RevokeOperatingRuling(ctx, "human", id, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	revoked, err := s.BriefDecision(ctx, reader, now.Add(2*time.Minute), ref)
	if err != nil {
		t.Fatal(err)
	}
	proposal, _ = revoked["ruling_proposal"].(map[string]any)
	if proposal["status"] != "revoked" {
		t.Fatalf("revoked status = %#v", proposal)
	}
	if proposals, _ := revoked["proposals"].([]string); len(proposals) != 0 {
		t.Fatalf("revoked proposals = %#v", revoked["proposals"])
	}
}
