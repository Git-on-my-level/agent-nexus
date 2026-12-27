package desk

import (
	"context"
	"database/sql"
	"maps"
	"testing"
	"time"
)

func checkCounts(t *testing.T, s *SQLiteStore) {
	t.Helper()
	ctx := context.Background()
	var done, waiting, snoozed, inbox int
	var unanswered int
	err := s.db.QueryRow(`SELECT count(closed_at),
		count(*) FILTER(WHERE closed_at IS NULL AND turn='needs_agent' AND coalesce(snoozed_until,0)<=?1),
		count(*) FILTER(WHERE closed_at IS NULL AND snoozed_until>?1),
		count(*) FILTER(WHERE closed_at IS NULL AND turn='needs_human' AND coalesce(snoozed_until,0)<=?1),
		count(*) FILTER(WHERE closed_at IS NULL AND tell=0 AND t.agent_id='a' AND NOT EXISTS(
			SELECT 1 FROM desk_answers a WHERE a.workspace_id=t.workspace_id AND a.thread_id=t.thread_id))
		FROM desk_threads t JOIN desk_asks USING(workspace_id,thread_id) WHERE workspace_id='w'`,
		time.Now().UnixNano()).Scan(&done, &waiting, &snoozed, &inbox, &unanswered)
	if err != nil {
		t.Fatal(err)
	}
	want := map[Mailbox]int{"done": done, "waiting": waiting, "snoozed": snoozed, "inbox": inbox}
	page, err := s.ForHuman("h", []WorkspaceID{"w"}).List(ctx, "all", "")
	if err != nil || !maps.Equal(page.Counts, want) {
		t.Fatalf("counts %v want %v: %v", page.Counts, want, err)
	}
	if n, err := s.In("w").Count(ctx, "a"); err != nil || n != unanswered {
		t.Fatalf("unanswered %d want %d: %v", n, unanswered, err)
	}
}

func TestMailboxCounts(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	a := s.In("w")
	h := s.ForHuman("h", []WorkspaceID{"w"})
	until := time.Now().Add(time.Hour)
	for _, test := range []struct {
		key    string
		events []Event
	}{
		{"ask", []Event{
			{Kind: "snooze", Until: until},
			{Kind: "reply", Body: "clarify"},
			{Kind: "relay", Actor: Agent{"a", "w"}, Body: "yes", Evidence: "chat"},
			{Kind: "witness", Actor: Agent{"b", "w"}},
			{Kind: "decide", Body: "no", RequestKey: "correct"},
			{Kind: "decide", Body: "no", RequestKey: "correct"},
			{Kind: "resolve"}, {Kind: "reopen"},
		}},
		{"withdraw", []Event{{Kind: "withdraw", Actor: Agent{"a", "w"}}, {Kind: "reopen"}, {Kind: "respond", Body: "yes"}}},
		{"tell", []Event{{Kind: "snooze", Until: until}}},
		{"later", []Event{{Kind: "snooze", Until: until.Add(time.Nanosecond)}}},
	} {
		var r Receipt
		for range 2 {
			var err error
			r, err = a.Create(ctx, "a", Ask{Key: test.key, Title: test.key}, test.key == "tell")
			if err != nil {
				t.Fatal(err)
			}
			checkCounts(t, s)
		}
		for _, e := range test.events {
			who := h
			if e.Actor != nil {
				who = a
			}
			if _, err := who.Apply(ctx, r.ID, e); err != nil {
				t.Fatal(e.Kind, err)
			}
			checkCounts(t, s)
		}
	}
	// Simulate a rollback writer mutating desk_threads without updating desk_counts;
	// Open / migrateCounts must rebuild exact counts every time.
	if _, err := s.db.Exec("UPDATE desk_counts SET n=999 WHERE workspace_id='w'"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.write(ctx, migrateCounts); err != nil {
			t.Fatal(err)
		}
		checkCounts(t, s)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i, want := range []int{2, 1, 0} {
		got := map[Mailbox]int{}
		if err := addCounts(ctx, tx, []WorkspaceID{"w"}, until.UnixNano()+int64(i)-1, got); err != nil || got["snoozed"] != want {
			t.Fatal(i, got, err)
		}
	}
}
