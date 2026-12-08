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
