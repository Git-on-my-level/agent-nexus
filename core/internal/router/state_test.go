package router

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestStateStoreHandlesJSONNullFileWithoutPanic(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewStateStore(path)
	if err != nil {
		t.Fatalf("NewStateStore(null) error = %v", err)
	}
	if err := store.SetLastEventCursor("2026-12-26T00:00:00Z", "ev-1"); err != nil {
		t.Fatalf("SetLastEventCursor error = %v", err)
	}
	if got := store.LastEventID(); got != "ev-1" {
		t.Fatalf("LastEventID() = %q, want ev-1", got)
	}
	if got := store.LastEventTS(); got != "2026-12-26T00:00:00Z" {
		t.Fatalf("LastEventTS() = %q, want timestamp", got)
	}
	reloaded, err := NewStateStore(path)
	if err != nil {
		t.Fatalf("reload NewStateStore error = %v", err)
	}
	if reloaded.LastEventID() != "ev-1" {
		t.Fatalf("reloaded LastEventID() = %q, want ev-1", reloaded.LastEventID())
	}
}

func TestStateStoreUpdateDoesNotMutateInMemoryStateOnSaveFailure(t *testing.T) {
	t.Parallel()

	// Parent path is a regular file, so MkdirAll fails deterministically on
	// macOS and Linux before writing any temp file.
	root := t.TempDir()
	blocker := filepath.Join(root, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	store := &StateStore{
		path:   filepath.Join(blocker, "state.json"),
		values: map[string]any{"last_event_id": "ev-old"},
	}
	if err := store.Update(map[string]any{"last_event_id": "ev-new"}); err == nil {
		t.Fatal("expected Update to fail when parent path is a regular file")
	}
	if got := store.LastEventID(); got != "ev-old" {
		t.Fatalf("LastEventID() mutated to %q after failed save, want ev-old", got)
	}
}

func TestStateStoreConcurrentUpdateAndSnapshot(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.json")
	store, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				if err := store.Update(map[string]any{"last_event_id": "ev", "worker": id}); err != nil {
					t.Errorf("Update failed: %v", err)
					return
				}
				_ = store.Snapshot()
			}
		}(i)
	}
	wg.Wait()
}
