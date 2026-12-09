package primitives

import (
	"agent-nexus-core/internal/blob"
	"context"
	"strings"
	"testing"
)

// The batched wake read seeks inbox_thread_state by primary key, the owner's
// wakes on the anchor thread through idx_agent_wakeups_thread_trigger_created,
// and the trigger entry by primary key; it never scans a table.
func TestInboxThreadWakesUsesIndexes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	workspace, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("initialize workspace: %v", err)
	}
	defer workspace.Close()
	db := workspace.DB()
	rows, err := db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+inboxThreadWakesSQL(2), "a", "b")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	joined := strings.Join(plan, "\n")
	for _, bad := range []string{"SCAN s", "SCAN x", "SCAN e", "SCAN w", "USE TEMP B-TREE"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("wake read plan contains %q:\n%s", bad, joined)
		}
	}
	if !strings.Contains(joined, "idx_agent_wakeups_thread_trigger_created") {
		t.Fatalf("wake read must seek the anchor-thread wake index:\n%s", joined)
	}

	store := NewStore(db, blob.NewFilesystemBackend(workspace.Layout().ArtifactContentDir), workspace.Layout().ArtifactContentDir)
	got, err := store.InboxThreadWakes(ctx, []string{"", "missing"})
	if err != nil || len(got) != 0 {
		t.Fatalf("missing threads must yield no wakes: %#v %v", got, err)
	}
}
