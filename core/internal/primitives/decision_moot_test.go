package primitives

import (
	"context"
	"testing"
	"time"

	"agent-nexus-core/internal/blob"
)

func decisionMootFixture(t *testing.T) (context.Context, *Store, func(), map[string]any) {
	t.Helper()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(ws.DB(), blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir)
	board, err := store.CreateBoard(ctx, "owner", map[string]any{"title": "Work"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := store.CreateWork(ctx, "owner", workString(board["id"]), map[string]any{"title": "Budget plan"})
	if err != nil {
		t.Fatal(err)
	}
	return ctx, store, func() { ws.Close() }, card
}

func fileDecisionMootAsk(t *testing.T, ctx context.Context, store *Store, subjectRef string) map[string]any {
	t.Helper()
	ask, err := store.AppendEvent(ctx, "agent-1", map[string]any{
		"type": "human_attention_requested", "summary": "Approve the budget?",
		"refs":    []string{subjectRef},
		"payload": map[string]any{"kind": "ask", "title": "Approve the budget?", "requester_actor_id": "agent-1", "subject_ref": subjectRef},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ask
}

// The CLI writes a decision note on card:<uuid> (cardMessageTarget), while an
// ask usually names card:<handle>. Both must meet on the canonical card id.
func TestSubjectDecidedAcrossCardSpellings(t *testing.T) {
	ctx, store, done, card := decisionMootFixture(t)
	defer done()
	handleRef := workString(card["ref"])
	idRef := "card:" + workString(card["id"])
	if handleRef == idRef {
		t.Fatalf("fixture needs distinct handle and id spellings: %s", handleRef)
	}
	ask := fileDecisionMootAsk(t, ctx, store, handleRef)
	askID := workString(ask["id"])
	time.Sleep(5 * time.Millisecond)

	before, err := store.DecisionMoot(ctx, []DecisionMootCandidate{{Key: "a", AskID: "event:" + askID, SubjectRef: handleRef}})
	if err != nil || len(before) != 0 {
		t.Fatalf("flagged before any decision: %+v %v", before, err)
	}
	// Exactly what anx note --decided-by posts: refs and subject_ref name the
	// card by id, the note lives on the card's thread.
	note, err := store.AppendEvent(ctx, "owner", map[string]any{
		"type": "message_posted", "thread_id": workString(card["thread_id"]),
		"refs":    []string{idRef, "thread:" + workString(card["thread_id"])},
		"payload": map[string]any{"kind": "card_message", "text": "Approved in chat", "subject_ref": idRef, "subject_kind": "card", "subject_id": workString(card["id"]), "decided_by": "ada"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, spelling := range []string{handleRef, idRef} {
		flags, err := store.DecisionMoot(ctx, []DecisionMootCandidate{{Key: "a", AskID: askID, SubjectRef: spelling}})
		if err != nil {
			t.Fatal(err)
		}
		flag := flags["a"]
		if !flag.Flagged || flag.Code != subjectDecidedCode || flag.DecidedBy != "ada" || flag.NoteRef != "event:"+noteEventID(t, store, ctx, note) {
			t.Fatalf("%s: %+v", spelling, flag)
		}
	}
	// A decision older than the ask does not make a newer ask moot.
	later := fileDecisionMootAsk(t, ctx, store, handleRef)
	flags, err := store.DecisionMoot(ctx, []DecisionMootCandidate{{Key: "b", AskID: workString(later["id"]), SubjectRef: handleRef}})
	if err != nil || len(flags) != 0 {
		t.Fatalf("older decision flagged a newer ask: %+v %v", flags, err)
	}
}

func noteEventID(t *testing.T, store *Store, ctx context.Context, note map[string]any) string {
	t.Helper()
	var id string
	if err := store.db.QueryRowContext(ctx, `SELECT event_id FROM card_human_decisions LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if handle := workString(note["handle"]); handle != "" {
		var stored string
		if err := store.db.QueryRowContext(ctx, `SELECT id FROM events WHERE handle=?`, handle).Scan(&stored); err != nil || stored != id {
			t.Fatalf("indexed event %s is not the note %s (%v)", id, stored, err)
		}
	}
	return id
}

// A ruling citing the ask as its source, decided after it, flags linked_ruling.
func TestLinkedRulingFlagsOpenAsk(t *testing.T) {
	ctx, store, done, card := decisionMootFixture(t)
	defer done()
	ask := fileDecisionMootAsk(t, ctx, store, workString(card["ref"]))
	askID := workString(ask["id"])
	var stored string
	if err := store.db.QueryRowContext(ctx, `SELECT id FROM events WHERE id=? OR handle=?`, askID, askID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(time.Minute)
	if _, err := store.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: "R-20261209-01", Scope: "workspace", Topic: "budget", Title: "Budget",
		Body: "Approve budgets under the cap.", SourceQuote: "Approve it.", Source: "event:" + stored,
	}, now); err != nil {
		t.Fatal(err)
	}
	flags, err := store.DecisionMoot(ctx, []DecisionMootCandidate{{Key: "a", AskID: askID}})
	if err != nil || len(flags) != 0 {
		t.Fatalf("a proposed ruling flagged: %+v %v", flags, err)
	}
	if _, err = store.ConfirmOperatingRuling(ctx, "human", "R-20261209-01", OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	flags, err = store.DecisionMoot(ctx, []DecisionMootCandidate{{Key: "a", AskID: askID}})
	if err != nil {
		t.Fatal(err)
	}
	if flag := flags["a"]; !flag.Flagged || flag.Code != linkedRulingCode || flag.RulingRef != "ruling:R-20261209-01" {
		t.Fatalf("%+v", flags)
	}
}

// A decision note on a private thread that names a public card never flags
// that card's ask for a reader who cannot open the note.
func TestPrivateDecisionNoteDoesNotFlagPublicAsk(t *testing.T) {
	ctx, store, done, public := decisionMootFixture(t)
	defer done()
	privateBoard, err := store.CreateBoard(ctx, "owner", map[string]any{"title": "Private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.PatchThread(ctx, "owner", workString(privateBoard["thread_id"]), map[string]any{"pm_actor_id": "owner"}, nil); err != nil {
		t.Fatal(err)
	}
	private, err := store.CreateWork(ctx, "owner", workString(privateBoard["id"]), map[string]any{"title": "Secret"})
	if err != nil {
		t.Fatal(err)
	}
	publicRef := workString(public["ref"])
	ask := fileDecisionMootAsk(t, ctx, store, publicRef)
	time.Sleep(5 * time.Millisecond)
	if _, err = store.AppendEvent(ctx, "owner", map[string]any{
		"type": "message_posted", "thread_id": workString(private["thread_id"]),
		"refs":    []string{publicRef, workString(private["ref"])},
		"payload": map[string]any{"decided_by": "ada", "text": "Approved in private"},
	}); err != nil {
		t.Fatal(err)
	}
	candidate := []DecisionMootCandidate{{Key: "a", AskID: workString(ask["id"]), SubjectRef: publicRef}}
	stranger := WithAccessScope(ctx, AccessScope{ActorID: "stranger"})
	if flags, err := store.DecisionMoot(stranger, candidate); err != nil || len(flags) != 0 {
		t.Fatalf("private note leaked onto the public ask: %+v %v", flags, err)
	}
	owner := WithAccessScope(ctx, AccessScope{ActorID: "owner"})
	flags, err := store.DecisionMoot(owner, candidate)
	if err != nil || flags["a"].Code != subjectDecidedCode {
		t.Fatalf("owner lost the visible decision: %+v %v", flags, err)
	}
}
