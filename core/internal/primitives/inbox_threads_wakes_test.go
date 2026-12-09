package primitives

import (
	"agent-nexus-core/internal/blob"
	"context"
	"database/sql"
	"strings"
	"testing"
)

// The batched wake read seeks inbox_thread_state by primary key, the owner's
// wakes on the anchor thread through idx_agent_wakeups_thread_trigger_created,
// and the trigger entry by primary key. It never scans a table. Ordering that
// index range by the fixed-width nanosecond key uses one sorter; raw
// created_at text is not chronological within a second.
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
	for _, bad := range []string{"SCAN s", "SCAN x", "SCAN e", "SCAN w", "USE TEMP B-TREE FOR GROUP BY", "USE TEMP B-TREE FOR DISTINCT"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("wake read plan contains %q:\n%s", bad, joined)
		}
	}
	if strings.Count(joined, "USE TEMP B-TREE") != 1 || !strings.Contains(joined, "USE TEMP B-TREE FOR ORDER BY") {
		t.Fatalf("wake read must sort only the index-bounded candidate range:\n%s", joined)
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

// Same-second RFC3339Nano values are not chronological as text: an exact
// second sorts after every fractional timestamp in that second, and a shorter
// fraction sorts after a longer one that shares its prefix. The latest wake
// is the later instant, including when an older failure shares that second.
func TestInboxThreadWakesLatestIsChronological(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	workspace, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("initialize workspace: %v", err)
	}
	defer workspace.Close()
	db := workspace.DB()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	const second = "2026-12-09T12:00:00"
	exec(`INSERT INTO inbox_thread_state(thread_id,mailbox,turn,subject,owner_agent_actor_id,last_activity_at,last_actor_id,created_at,anchor_thread_id)
		VALUES('inbox-1','waiting','waiting_on_agent','Wake','agent-1',?,'human',?,'anchor-1')`, second+"Z", second+"Z")
	exec(`INSERT INTO inbox_thread_state(thread_id,mailbox,turn,subject,owner_agent_actor_id,last_activity_at,last_actor_id,created_at,anchor_thread_id)
		VALUES('inbox-before','waiting','waiting_on_agent','Before','agent-1',?,'human',?,'anchor-before')`, "2026-12-09T12:00:05Z", "2026-12-09T12:00:05Z")
	for _, entry := range []struct{ event, thread string }{
		{"ev-exact", "inbox-1"},
		{"ev-half", "inbox-1"},
		{"ev-later", "inbox-1"},
		{"ev-other-owner", "inbox-1"},
		{"ev-before", "inbox-1"},
		{"ev-only-before", "inbox-before"},
	} {
		exec(`INSERT INTO inbox_thread_entries(event_id,thread_id,ts,kind) VALUES(?,?,?,'message')`, entry.event, entry.thread, second+"Z")
	}
	insertWake := func(id, status, actor, thread, event, at string) {
		t.Helper()
		exec(`INSERT INTO agent_wakeups(wakeup_id,status,target_handle,target_actor_id,thread_id,trigger_event_id,created_at,updated_at)
			VALUES(?,?,'agent',?,?,?,?,?)`, id, status, actor, thread, event, at, at)
	}
	// Lexicographic created_at DESC would pick wake-z (exact second) or
	// wake-m (".5Z" after ".51Z"). wake-a is the newest instant and the
	// smallest id, so an id tie-break cannot rescue a bad time order.
	insertWake("wake-z", "failed", "agent-1", "anchor-1", "ev-exact", second+"Z")
	insertWake("wake-m", "claimed", "agent-1", "anchor-1", "ev-half", second+".5Z")
	insertWake("wake-a", "requested", "agent-1", "anchor-1", "ev-later", second+".51Z")
	insertWake("wake-zzz", "requested", "agent-2", "anchor-1", "ev-other-owner", second+".99Z")
	insertWake("wake-other-event", "requested", "agent-1", "anchor-1", "ev-missing", second+".98Z")
	insertWake("wake-before", "failed", "agent-1", "anchor-1", "ev-before", "2026-12-09T11:59:59.9Z")
	insertWake("wake-only-before", "failed", "agent-1", "anchor-before", "ev-only-before", "2026-12-09T12:00:04.9Z")

	store := NewStore(db, blob.NewFilesystemBackend(workspace.Layout().ArtifactContentDir), workspace.Layout().ArtifactContentDir)
	got, err := store.InboxThreadWakes(ctx, []string{"inbox-1", "inbox-before"})
	if err != nil {
		t.Fatal(err)
	}
	wake, ok := got["inbox-1"]
	if !ok || wake.WakeupID != "wake-a" || wake.Status != "requested" {
		t.Fatalf("latest same-second wake = %#v, map %#v", wake, got)
	}
	if _, ok := got["inbox-before"]; ok {
		t.Fatalf("wake from the previous second must stay outside the bound: %#v", got)
	}
}

func TestRFC3339NanoChronoSQLOrdersWithinASecond(t *testing.T) {
	t.Parallel()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE t(id TEXT, created_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	const second = "2026-12-09T12:00:00"
	samples := []struct{ id, at string }{
		{"exact", second + "Z"},
		{"half", second + ".5Z"},
		{"later", second + ".51Z"},
		{"nano", second + ".500000001Z"},
		{"offset", second + ".4+00:00"},
		{"next", "2026-12-09T12:00:01.1Z"},
	}
	for _, sample := range samples {
		if _, err := db.Exec(`INSERT INTO t(id,created_at) VALUES(?,?)`, sample.id, sample.at); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := db.Query(`SELECT id FROM t ORDER BY ` + rfc3339NanoChronoSQL("created_at") + ` ASC, id ASC`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		got = append(got, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"exact", "offset", "half", "nano", "later", "next"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("chrono order = %v, want %v", got, want)
	}
}
