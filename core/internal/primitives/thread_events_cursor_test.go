package primitives_test

import (
	"context"
	"testing"
	"time"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/primitives"
)

func TestThreadEventsResolveReferencesWithOneConnection(t *testing.T) {
	ws, err := initializeTestWorkspace(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	ws.DB().SetMaxOpenConns(1)
	store := primitives.NewStore(ws.DB(), blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const threadID = "thread-1"
	for _, id := range []string{"first", "second"} {
		_, err := ws.DB().ExecContext(ctx, `INSERT INTO events
			(id, type, ts, actor_id, thread_id, refs_json, payload_json)
			VALUES (?, 'message_posted', '2026-12-01T00:00:00Z', 'actor-1', ?, ?, '{}')`,
			id, threadID, `["thread:thread-1"]`)
		if err != nil {
			t.Fatal(err)
		}
	}

	events, err := store.ListEventsByThread(ctx, threadID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0]["id"] != "first" || events[1]["id"] != "second" {
		t.Fatalf("unexpected timeline order: %#v", events)
	}
}
