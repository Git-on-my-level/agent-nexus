package primitives

import (
	"agent-nexus-core/internal/testsql"
	"context"
	"fmt"
	"reflect"
	"testing"
)

func TestDocumentHistoryBatchesRevisionAndReferenceReads(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	db, counter := testsql.Open("file:" + ws.Layout().DatabasePath)
	defer db.Close()
	s := NewTestStore(db, ws.Layout().ArtifactContentDir)
	doc, rev, err := s.CreateDocument(ctx, "writer", map[string]any{"title": "History"}, "first", "text", nil)
	if err != nil {
		t.Fatal(err)
	}
	id := anyStringValue(doc["id"])
	var want []map[string]any
	for i := 0; i < 16; i++ {
		if i > 0 {
			_, rev, err = s.UpdateDocument(ctx, "writer", id, nil, anyStringValue(rev["revision_id"]), fmt.Sprint(i), "text", nil, nil)
			if err != nil {
				t.Fatal(err)
			}
		}
		row, err := s.GetDocumentRevisionByID(ctx, anyStringValue(rev["revision_id"]))
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, row)
	}
	scoped := WithRequestAccessScope(ctx, AccessScope{ActorID: "reader"})
	pin, finish, err := s.BeginResourceRead(scoped)
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	counter.Reset()
	got, err := s.ListDocumentHistory(pin, id)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("history differs from point reads: got %d revisions, want %d", len(got), len(want))
	}
	if count := counter.Count(); count > 9 {
		t.Fatalf("history took %d queries for %d revisions", count, len(got))
	}
}

func TestConcurrentInboxResolveReplayAndTiming(t *testing.T) {
	s, ctx := newWorkTreeTestStore(t)
	op := InboxMutation{ActorID: "writer", RequestScope: "resolve", RequestHash: "first", RequestKey: "shared"}
	id, _, err := s.ComposeInboxThread(ctx, InboxMutation{ActorID: "writer"}, InboxComposeInput{Subject: "Race", Body: "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	type result struct {
		replay bool
		err    error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, replay, err := s.TransitionInboxThread(ctx, op, id, InboxTransitionInput{Op: "resolve"})
			results <- result{replay, err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.replay == second.replay {
		t.Fatalf("same-key race: %+v %+v", first, second)
	}
	var events int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE thread_id=? AND type='inbox_thread_resolved'`, id).Scan(&events); err != nil || events != 1 {
		t.Fatalf("resolve events=%d err=%v", events, err)
	}
	timed, phases := WithInboxTimings(ctx)
	op.RequestKey = "second"
	if _, _, err = s.TransitionInboxThread(timed, op, id, InboxTransitionInput{Op: "resolve", Reason: "Second attestation"}); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"writer_wait", "state_read", "event_insert_triggers", "state_save", "receipt", "commit"} {
		if _, measured := phases[phase]; !measured {
			t.Errorf("missing %s (%v)", phase, phases)
		}
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE thread_id=? AND type='inbox_thread_resolved'`, id).Scan(&events); err != nil || events != 2 {
		t.Fatalf("distinct-key events=%d err=%v", events, err)
	}
}
