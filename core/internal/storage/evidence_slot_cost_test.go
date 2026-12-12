package storage_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/storage"
)

func TestSourceRefSlotWriteCost(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	store := primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	card, err := store.CreateWork(ctx, "actor", "", map[string]any{"title": "Evidence cost"})
	if err != nil {
		t.Fatal(err)
	}
	// total_changes is connection-local and includes cascading trigger writes.
	conn, err := ws.DB().Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	changes := func() int {
		var n int
		if err := conn.QueryRowContext(ctx, "SELECT total_changes()").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	write := func(refs []map[string]string) int {
		raw, err := json.Marshal(refs)
		if err != nil {
			t.Fatal(err)
		}
		before := changes()
		if _, err = conn.ExecContext(ctx, `UPDATE work_metadata SET metadata_json=json_set(metadata_json,'$.source_refs',json(?)) WHERE card_id=?`, string(raw), card["id"]); err != nil {
			t.Fatal(err)
		}
		return changes() - before
	}
	ref := func(i int) map[string]string {
		return map[string]string{"authority": "tracker", "connection_id": "one", "native_id": fmt.Sprintf("item-%d", i), "identifier": fmt.Sprintf("TASK-%d", i)}
	}
	refs := make([]map[string]string, 64)
	for i := range refs {
		refs[i] = ref(i)
	}
	write(refs)
	tail := write(append(refs, ref(64)))
	write(refs)
	head := write(append([]map[string]string{ref(64)}, refs...))
	write(refs)
	slices.Reverse(refs)
	reverse := write(refs)
	t.Logf("64 refs: append=%d prepend=%d reverse=%d", tail, head, reverse)
	if tail <= 1 || head < tail-5 || head > tail+5 || reverse > 10 {
		t.Fatalf("unexpected evidence write cost: append=%d prepend=%d reverse=%d", tail, head, reverse)
	}
}
