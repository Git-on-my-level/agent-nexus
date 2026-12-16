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

// A filed batch collapses to its first member. A ruling that cites only a
// later member must still flag the collapsed decision on the brief surfaces.
func TestCollapsedBatchKeepsLaterMemberMoot(t *testing.T) {
	ctx, store, done, card := decisionMootFixture(t)
	defer done()
	threadID := workString(card["thread_id"])
	subject := workString(card["ref"])
	file := func(title string) {
		t.Helper()
		if _, err := store.AppendEvent(ctx, "agent-1", map[string]any{
			"type": "human_attention_requested", "thread_id": threadID, "summary": title,
			"refs": []string{"thread:" + threadID, subject},
			"payload": map[string]any{
				"kind": "ask", "title": title, "requester_actor_id": "agent-1",
				"recipient_actor_id": "reader", "subject_ref": subject, "batch_id": "askbatch_moot",
			},
		}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	file("Approve the budget?")
	file("Approve the contingency?")

	rows, err := store.db.QueryContext(ctx, `SELECT ask_id FROM brief_asks WHERE batch_id=? ORDER BY decide_by, created_at, ask_id`, "askbatch_moot")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil || len(ids) != 2 {
		t.Fatalf("batch members = %v (%v)", ids, err)
	}
	survivor, cited := ids[0], ids[1]
	now := time.Now().UTC().Add(time.Minute)
	if _, err = store.ProposeOperatingRuling(ctx, "author", OperatingRulingProposal{
		RulingID: "R-20261209-02", Scope: "workspace", Topic: "budget", Title: "Budget",
		Body: "Approve budgets under the cap.", SourceQuote: "Approve it.", Source: "event:" + cited,
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err = store.ConfirmOperatingRuling(ctx, "human", "R-20261209-02", OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	reader := BriefReader{ActorID: "reader", Kind: "human"}
	readAt := time.Now().UTC()
	assertCollapsedMoot := func(surface string, decision map[string]any) {
		t.Helper()
		batch, _ := decision["batch"].(map[string]any)
		if batch["count"] != 2 || decision["event_ref"] != "event:"+survivor {
			t.Fatalf("%s collapsed the wrong row: event=%v batch=%v", surface, decision["event_ref"], batch)
		}
		flag, _ := decision["possibly_moot"].(map[string]any)
		if flag["flagged"] != true || flag["code"] != linkedRulingCode || flag["ruling_ref"] != "ruling:R-20261209-02" {
			t.Fatalf("%s dropped the later member's flag: %v", surface, flag)
		}
	}
	page, _, _, err := store.BriefDecisionPage(ctx, reader, readAt, 50, "")
	if err != nil || len(page) != 1 {
		t.Fatalf("decision page = %#v %v", page, err)
	}
	assertCollapsedMoot("page", page[0])
	one, err := store.BriefDecision(ctx, reader, readAt, cited)
	if err != nil {
		t.Fatal(err)
	}
	assertCollapsedMoot("permalink", one)
	brief, err := store.Brief(ctx, reader, readAt)
	if err != nil {
		t.Fatal(err)
	}
	decisions, _ := brief["decisions"].([]map[string]any)
	if len(decisions) != 1 {
		t.Fatalf("brief decisions = %#v", decisions)
	}
	assertCollapsedMoot("brief", decisions[0])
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

// P3: on a card with several open asks, a decision note flags only the ask it
// cites; unrelated asks sharing the card are not possibly_moot.
func TestSubjectDecidedFlagsOnlyCitedAskOnSharedCard(t *testing.T) {
	ctx, store, done, card := decisionMootFixture(t)
	defer done()
	ref := workString(card["ref"])
	cited := fileDecisionMootAsk(t, ctx, store, ref)
	unrelated := fileDecisionMootAsk(t, ctx, store, ref)
	time.Sleep(5 * time.Millisecond)
	idRef := "card:" + workString(card["id"])
	if _, err := store.AppendEvent(ctx, "owner", map[string]any{
		"type": "message_posted", "thread_id": workString(card["thread_id"]),
		"refs":    []string{idRef, "event:" + workString(cited["id"])},
		"payload": map[string]any{"kind": "card_message", "text": "Approved the budget", "subject_ref": idRef, "decided_by": "ada"},
	}); err != nil {
		t.Fatal(err)
	}
	flags, err := store.DecisionMoot(ctx, []DecisionMootCandidate{
		{Key: "cited", AskID: workString(cited["id"]), SubjectRef: ref},
		{Key: "unrelated", AskID: workString(unrelated["id"]), SubjectRef: ref},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !flags["cited"].Flagged || flags["unrelated"].Flagged {
		t.Fatalf("flags = %+v, want only the cited ask", flags)
	}
}
