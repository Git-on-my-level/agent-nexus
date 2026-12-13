package primitives

import (
	"agent-nexus-core/internal/requesttiming"
	"context"
	"testing"
)

func TestRevisionReplayTimesOuterWriterOnce(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	doc, _, err := s.CreateDocument(ctx, "owner", map[string]any{"title": "Timing"}, "first", "text", nil)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for attempt := 0; attempt < 2; attempt++ {
		timed, phases := requesttiming.Start(ctx)
		_, err = s.ExecuteWithReplay(timed, "docs.revise", "owner", "stable", "hash", 201, func(c context.Context) (map[string]any, error) {
			calls++
			_, revision, err := s.UpdateDocument(c, "owner", doc["id"].(string), nil, doc["head_revision_id"].(string), "second", "text", nil, nil)
			return revision, err
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"writer_wait", "writer_hold", "commit", "replay_lookup"} {
			if phases.Counts[key] != 1 || phases.Durations[key] <= 0 {
				t.Fatalf("attempt %d %s: %+v", attempt, key, phases)
			}
		}
		for _, key := range []string{"artifact_insert", "revision_history", "fts", "blob_promote", "savepoint_release", "receipt"} {
			if phases.Counts[key] != 1-attempt {
				t.Fatalf("attempt %d %s: %+v", attempt, key, phases)
			}
		}
	}
	if calls != 1 {
		t.Fatalf("committed revision executed %d times", calls)
	}
}

func TestMessageAppendTimingsDistinguishCommitFromReplay(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	board, err := store.CreateBoard(ctx, "owner", map[string]any{"title": "Timing"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := store.CreateWork(ctx, "owner", board["id"].(string), map[string]any{"title": "Timing"})
	if err != nil {
		t.Fatal(err)
	}
	threadID := card["thread_id"].(string)
	message := func(id string) map[string]any {
		return map[string]any{
			"id": id, "type": "message_posted", "summary": "Timing",
			"thread_id": threadID, "refs": []string{card["ref"].(string), "thread:" + threadID},
			"payload": map[string]any{"text": "Timing"}, "provenance": map[string]any{"sources": []string{"inferred"}},
		}
	}
	checkWrite := func(t *testing.T, phases *requesttiming.Phases) {
		t.Helper()
		for _, phase := range []string{"event_tx_begin", "event_quota", "event_store", "event_insert_triggers", "event_commit"} {
			if phases.Counts[phase] != 1 {
				t.Fatalf("expected one %s phase, got %+v", phase, phases)
			}
		}
		if phases.Marks["event_committed"].IsZero() {
			t.Fatal("missing successful commit marker")
		}
	}

	timed, phases := requesttiming.Start(ctx)
	if _, err := store.AppendEvent(timed, "owner", message("unkeyed")); err != nil {
		t.Fatal(err)
	}
	checkWrite(t, phases)

	timed, phases = requesttiming.Start(ctx)
	if _, replayed, err := store.AppendEventWithReplay(timed, "owner", "key", "hash", message("keyed"), nil); err != nil || replayed {
		t.Fatalf("first keyed append: replayed=%v, err=%v", replayed, err)
	}
	checkWrite(t, phases)
	if phases.Counts["event_replay_receipt"] != 1 {
		t.Fatal("missing replay receipt timing")
	}

	timed, phases = requesttiming.Start(ctx)
	if _, replayed, err := store.AppendEventWithReplay(timed, "owner", "key", "hash", message("keyed"), nil); err != nil || !replayed {
		t.Fatalf("second keyed append: replayed=%v, err=%v", replayed, err)
	}
	if phases.Counts["event_replay_lookup"] != 1 || phases.Counts["event_commit"] != 0 || !phases.Marks["event_committed"].IsZero() {
		t.Fatalf("replay recorded a fresh commit or missed its lookup: %+v", phases)
	}
}
