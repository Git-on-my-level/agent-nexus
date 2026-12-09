package server

import (
	"context"
	"testing"
	"time"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/primitives"
)

// An open ask with no subject can still be cited by a later ruling.
// GET /inbox/threads must flag linked_ruling the same way GET /inbox does.
func TestSubjectlessAskLinkedRulingOnThreadSummary(t *testing.T) {
	ctx := context.Background()
	workspace, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = workspace.Close() })
	store := primitives.NewStore(workspace.DB(), blob.NewFilesystemBackend(workspace.Layout().ArtifactContentDir), workspace.Layout().ArtifactContentDir)
	board, err := store.CreateBoard(ctx, "owner", map[string]any{"title": "Work"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := store.CreateWork(ctx, "owner", anyString(board["id"]), map[string]any{"title": "Loose ask"})
	if err != nil {
		t.Fatal(err)
	}
	threadID := anyString(card["thread_id"])
	ask, err := store.AppendEvent(ctx, "agent-1", map[string]any{
		"type": "human_attention_requested", "thread_id": threadID, "summary": "Approve without a subject?",
		"refs": []string{"thread:" + threadID},
		"payload": map[string]any{
			"kind": "ask", "title": "Approve without a subject?",
			"requester_actor_id": "agent-1", "recipient_actor_id": "reader",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	askID := anyString(ask["id"])
	var stored, subject, open, inboxThread string
	if err = workspace.DB().QueryRowContext(ctx, `SELECT id FROM events WHERE id=? OR handle=?`, askID, askID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if err = workspace.DB().QueryRowContext(ctx, `SELECT thread_id, subject_ref, open_proposal_event_id FROM inbox_thread_state WHERE open_proposal_event_id=?`, stored).Scan(&inboxThread, &subject, &open); err != nil {
		t.Fatal(err)
	}
	if subject != "" || open == "" {
		t.Fatalf("fixture subject=%q open=%q", subject, open)
	}
	now := time.Now().UTC().Add(time.Minute)
	if _, err = store.ProposeOperatingRuling(ctx, "author", primitives.OperatingRulingProposal{
		RulingID: "R-20261209-03", Scope: "workspace", Topic: "budget", Title: "Budget",
		Body: "Approve budgets under the cap.", SourceQuote: "Approve it.", Source: "event:" + stored,
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err = store.ConfirmOperatingRuling(ctx, "human", "R-20261209-03", primitives.OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	st := primitives.InboxThreadState{ThreadID: inboxThread, OpenProposalEventID: open, SubjectRef: subject}
	flags := inboxThreadDecisionMoot(ctx, handlerOptions{primitiveStore: store}, []primitives.InboxThreadState{st})
	flag := flags[inboxThread]
	if !flag.Flagged || flag.Code != "linked_ruling" || flag.RulingRef != "ruling:R-20261209-03" {
		t.Fatalf("subjectless thread was not flagged: %+v", flags)
	}
	summary := inboxSummaryContext{moot: flags, parents: map[string]string{}, subjects: map[string]primitives.InboxSubjectCard{}, now: time.Now()}.summary(st)
	shown, _ := summary["possibly_moot"].(primitives.PossiblyMoot)
	if !shown.Flagged || shown.Code != "linked_ruling" {
		t.Fatalf("thread summary omitted the flag: %#v", summary["possibly_moot"])
	}
}
