package server

import (
	"context"
	"net/http/httptest"
	"slices"

	"agent-nexus-core/internal/primitives"
	"reflect"
	"testing"
)

func TestBuildCardLifecycleEventsPreferCanonicalFields(t *testing.T) {
	t.Parallel()

	board := map[string]any{"id": "board-1", "thread_id": "t-board", "refs": []any{}}
	card := map[string]any{
		"id":            "c1",
		"thread_id":     "card-thread",
		"column_key":    "ready",
		"assignee_refs": []any{"actor:alice"},
		"document_ref":  "document:doc-1",
		"related_refs":  []any{"thread:thr-1", "topic:t1"},
	}

	for _, ev := range []map[string]any{
		buildCardCreatedEvent(board, card),
		buildCardArchivedEvent(board, card),
		buildCardTrashedEvent(board, card),
	} {
		payload, ok := ev["payload"].(map[string]any)
		if !ok {
			t.Fatalf("expected payload map, got %#v", ev["payload"])
		}
		if !reflect.DeepEqual(payload["related_refs"], []any{"thread:thr-1", "topic:t1"}) {
			t.Fatalf("related_refs: %#v", payload["related_refs"])
		}
		if payload["document_ref"] != "document:doc-1" {
			t.Fatalf("document_ref: %#v", payload["document_ref"])
		}
		if _, ok := payload["parent_thread"]; ok {
			t.Fatalf("expected payload to omit parent_thread, got %#v", payload)
		}
		if _, ok := payload["pinned_document_id"]; ok {
			t.Fatalf("expected payload to omit pinned_document_id, got %#v", payload)
		}
	}
}

func TestBuildCardUpdatedEventAssigneeRefsAndRelatedRefs(t *testing.T) {
	t.Parallel()

	board := map[string]any{"id": "board-1", "thread_id": "t-board", "refs": []any{}}
	prev := map[string]any{
		"id":            "c1",
		"thread_id":     "ct",
		"assignee_refs": []any{"actor:alice"},
		"related_refs":  []any{"thread:thr-1", "topic:t1"},
	}
	upd := map[string]any{
		"id":            "c1",
		"thread_id":     "ct",
		"assignee_refs": []any{"actor:bob"},
		"related_refs":  []any{"thread:thr-1", "topic:t2"},
	}

	ev := buildCardUpdatedEvent(board, prev, upd, []string{"assignee_refs", "related_refs"})
	payload, ok := ev["payload"].(map[string]any)
	if !ok {
		t.Fatalf("expected payload map, got %#v", ev["payload"])
	}

	if !reflect.DeepEqual(payload["previous_assignee_refs"], []any{"actor:alice"}) {
		t.Fatalf("previous_assignee_refs: %#v", payload["previous_assignee_refs"])
	}
	if !reflect.DeepEqual(payload["assignee_refs"], []any{"actor:bob"}) {
		t.Fatalf("assignee_refs: %#v", payload["assignee_refs"])
	}
	if !reflect.DeepEqual(payload["previous_related_refs"], []any{"thread:thr-1", "topic:t1"}) {
		t.Fatalf("previous_related_refs: %#v", payload["previous_related_refs"])
	}
	if !reflect.DeepEqual(payload["related_refs"], []any{"thread:thr-1", "topic:t2"}) {
		t.Fatalf("related_refs: %#v", payload["related_refs"])
	}
	if _, ok := payload["parent_thread"]; ok {
		t.Fatalf("expected payload to omit parent_thread, got %#v", payload)
	}
}

func TestBoardCardUpdateRelatedRefsRetainReportLifecycle(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	store := primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	board, err := store.CreateBoard(ctx, "owner", map[string]any{"title": "Report board"})
	if err != nil {
		t.Fatal(err)
	}
	boardID := anyString(board["id"])
	topic, err := store.CreateTopic(ctx, "owner", map[string]any{"title": "Related topic", "summary": "Report lifecycle fixture"})
	if err != nil {
		t.Fatal(err)
	}
	topicRef := anyString(topic.Topic["ref"])
	topicID := anyString(topic.Topic["id"])
	created, err := store.CreateBoardCard(ctx, "owner", boardID, primitives.AddBoardCardInput{Title: "Report card", Refs: []string{topicRef}})
	if err != nil {
		t.Fatal(err)
	}
	cardID := anyString(created.Card["id"])
	dueAt := "2026-05-01T00:00:00Z"
	token := anyString(created.Board["updated_at"])
	updated, err := store.UpdateBoardCard(ctx, "owner", boardID, cardID, primitives.UpdateBoardCardInput{DueAt: &dueAt, IfBoardUpdatedAt: &token})
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, fields := range [][]string{{"due_at"}, {"related_refs"}} {
		previous := created.Card
		if fields[0] == "related_refs" {
			// Exercise a related-ref edit from an empty snapshot as well.
			previous = map[string]any{"id": cardID}
		}
		ev := buildCardUpdatedEvent(updated.Board, previous, updated.Card, fields)
		legacy, err := store.AppendEvent(ctx, "owner", buildCardUpdatedEvent(updated.Board, previous, updated.Card, fields))
		if err != nil {
			t.Fatal(err)
		}
		compact, err := store.AppendBoardCardUpdate(ctx, "owner", ev)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range []map[string]any{legacy, compact} {
			id := anyString(row["id"])
			stored, err := store.GetEvent(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if refs := stringSliceAny(stored["payload"].(map[string]any)["related_refs"]); !slices.Equal(refs, []string{topicRef}) {
				t.Fatalf("%s event lost its related refs: %v", fields[0], refs)
			}
			if slices.Contains(stringSliceAny(stored["refs"]), topicRef) {
				t.Fatal("fixture must exercise payload-only lifecycle refs")
			}
			ids = append(ids, id)
		}
	}
	check := func(want bool) {
		t.Helper()
		page, err := store.ListEventsPage(ctx, primitives.EventListFilter{ReportSubjects: true, ReportEventIDs: ids, Limit: len(ids) + 1})
		if err != nil {
			t.Fatal(err)
		}
		wantCount := 0
		if want {
			wantCount = len(ids)
		}
		if len(page.Events) != wantCount {
			t.Fatalf("SQL report lifecycle returned %d events, want %d", len(page.Events), wantCount)
		}
		reader := reportReader{r: httptest.NewRequest("GET", "/", nil), opts: handlerOptions{primitiveStore: store}, visibility: map[string]bool{}}
		for _, id := range ids {
			event, err := store.GetEvent(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if got := reader.activeEvent(event); got != want {
				t.Fatalf("report reader lifecycle for %s: %v, want %v", id, got, want)
			}
		}
	}
	check(true)
	if _, err := store.ArchiveTopic(ctx, "owner", topicID); err != nil {
		t.Fatal(err)
	}
	check(false)
}
