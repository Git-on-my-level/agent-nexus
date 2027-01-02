package desk

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func checkCounts(t *testing.T, s *SQLiteStore) {
	t.Helper()
	ctx := context.Background()
	var done, waiting, snoozed, inbox, fyi int
	var unanswered int
	err := s.db.QueryRow(`SELECT count(closed_at),count(*) FILTER(WHERE closed_at IS NULL AND tell=1),
		count(*) FILTER(WHERE closed_at IS NULL AND tell=0 AND turn='needs_agent' AND coalesce(snoozed_until,0)<=?1),
		count(*) FILTER(WHERE closed_at IS NULL AND tell=0 AND snoozed_until>?1),
		count(*) FILTER(WHERE closed_at IS NULL AND tell=0 AND turn='needs_human' AND coalesce(snoozed_until,0)<=?1),
		count(*) FILTER(WHERE closed_at IS NULL AND tell=0 AND t.agent_id='a' AND NOT EXISTS(
			SELECT 1 FROM desk_answers a WHERE a.workspace_id=t.workspace_id AND a.thread_id=t.thread_id AND a.seq>t.answer_floor))
		FROM desk_threads t JOIN desk_asks USING(workspace_id,thread_id) WHERE workspace_id='w'`,
		time.Now().UnixNano()).Scan(&done, &fyi, &waiting, &snoozed, &inbox, &unanswered)
	if err != nil {
		t.Fatal(err)
	}
	want := map[Mailbox]int{"fyi": fyi, "done": done, "waiting": waiting, "snoozed": snoozed, "inbox": inbox}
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
			{Kind: "reopen"}, {Kind: "resolve"}, {Kind: "reopen"},
		}},
		{"withdraw", []Event{{Kind: "withdraw", Actor: Agent{"a", "w"}}, {Kind: "reopen"}, {Kind: "respond", Body: "yes"}}},
		{"tell", []Event{{Kind: "snooze", Until: until}}},
		{"later", []Event{{Kind: "snooze", Until: until.Add(time.Nanosecond)}}},
	} {
		var r Receipt
		for range 2 {
			var err error
			r, err = a.Create(ctx, "a", Ask{Key: test.key, Title: test.key, Options: []Option{{Label: "One"}}}, test.key == "tell")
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
	for i, want := range []int{1, 1, 0} {
		got := map[Mailbox]int{}
		if err := addCounts(ctx, tx, []WorkspaceID{"w"}, until.UnixNano()+int64(i)-1, got); err != nil || got["snoozed"] != want {
			t.Fatal(i, got, err)
		}
	}
}

func TestMailboxBranchesIndexAndCounts(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	a := s.In("w")
	h := s.ForHuman("h", []WorkspaceID{"w"})

	// Create one older inbox thread first.
	oldInbox, err := a.Create(ctx, "a", Ask{Key: "old-inbox", Title: "Old inbox ask"}, false)
	if err != nil {
		t.Fatal(err)
	}
	// Seed 1,000 newer done threads in one fast batch + one snoozed thread.
	now := time.Now().UTC()
	oldAt := now.Add(-24 * time.Hour).UnixNano()
	if _, err := s.db.ExecContext(ctx, "UPDATE desk_threads SET last_activity_at=? WHERE workspace_id='w' AND thread_id=?", oldAt, oldInbox.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteTx(ctx, func(tx *sql.Tx) error {
		askBlob := pack(Ask{Key: "done", Title: "Done"})
		lastBlob := pack(Entry{Kind: "resolve", Body: "done", At: now})
		for i := range 1000 {
			tid := fmt.Sprintf("done-%04d", i)
			at := now.Add(time.Duration(i) * time.Microsecond).UnixNano()
			if _, err := tx.Exec(`INSERT INTO desk_asks VALUES('w',?,?,?,zeroblob(32),?,0)`, tid, "a", tid, askBlob); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO desk_threads(workspace_id,thread_id,agent_id,version,turn,closed_at,snoozed_until,last_activity_at,last) VALUES('w',?,'a',1,'needs_agent',?,NULL,?,?)`, tid, at, at, lastBlob); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	snoozed, err := a.Create(ctx, "a", Ask{Key: "snoozed-1", Title: "Snoozed"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(ctx, snoozed.ID, Event{Kind: "snooze", Until: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := s.rebuildCounts(ctx); err != nil {
		t.Fatal(err)
	}

	page, err := h.List(ctx, "inbox", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Threads) != 1 || page.Threads[0].ID != oldInbox.ID {
		t.Fatalf("expected old inbox thread %s, got %+v", oldInbox.ID, page.Threads)
	}

	// Verify EXPLAIN QUERY PLAN uses SEARCH and never SCAN desk_threads.
	rows, err := s.ReadDB().QueryContext(ctx, `EXPLAIN QUERY PLAN
		SELECT t.last_activity_at,t.thread_id FROM desk_threads t JOIN desk_asks q USING(workspace_id,thread_id)
		WHERE t.workspace_id=? AND t.closed_at IS NULL AND t.turn='needs_human' AND coalesce(t.snoozed_until,0)<=? AND q.tell=0
		ORDER BY t.last_activity_at DESC,t.thread_id LIMIT 51`, "w", now.UnixNano())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var details []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		details = append(details, detail)
	}
	plan := strings.Join(details, " | ")
	if !strings.Contains(plan, "SEARCH") || strings.Contains(plan, "SCAN desk_threads") || strings.Contains(plan, "SCAN t ") {
		t.Fatalf("expected indexed SEARCH without SCAN desk_threads, got: %s", plan)
	}

	perWS, err := s.MailboxCounts(ctx, []WorkspaceID{"w"})
	if err != nil {
		t.Fatal(err)
	}
	for _, box := range []Mailbox{"inbox", "waiting", "snoozed", "done", "fyi"} {
		if perWS["w"][box] != page.Counts[box] {
			t.Fatalf("MailboxCounts[%s]=%d want %d", box, perWS["w"][box], page.Counts[box])
		}
	}
	openPage, err := a.OpenAsks(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	wantOpen := page.Counts["inbox"] + page.Counts["waiting"] + page.Counts["snoozed"]
	if openPage.OpenCount != wantOpen {
		t.Fatalf("OpenAsks.OpenCount=%d want %d", openPage.OpenCount, wantOpen)
	}
}

func TestRebuildCountsMatchesCorruptRepairAndLetsWritesCommit(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	a := s.In("w")
	h := s.ForHuman("h", []WorkspaceID{"w"})
	var target ThreadID
	for i := range 200 {
		r, err := a.Create(ctx, "a", Ask{Key: fmt.Sprintf("rc-%d", i), Title: "Rebuild"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			target = r.ID
		}
	}
	if _, err := s.db.Exec("UPDATE desk_counts SET n=777 WHERE workspace_id='w'"); err != nil {
		t.Fatal(err)
	}
	if err := s.rebuildCounts(ctx); err != nil {
		t.Fatal(err)
	}
	checkCounts(t, s)

	var wg sync.WaitGroup
	wg.Add(2)
	errCh := make(chan error, 2)
	go func() {
		defer wg.Done()
		errCh <- s.rebuildCounts(ctx)
	}()
	go func() {
		defer wg.Done()
		_, err := h.Apply(ctx, target, Event{Kind: "snooze", Until: time.Now().Add(time.Hour)})
		errCh <- err
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	checkCounts(t, s)
}

func TestRebuildCountsDetectsCrossHandleCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	other, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()

	ctx := context.Background()
	if _, err := s.In("w").Create(ctx, "a", Ask{Key: "initial", Title: "Initial"}, false); err != nil {
		t.Fatal(err)
	}
	// Simulate another handle committing after s finishes its read scan and
	// before s acquires the writer lock to swap desk_counts.
	var commitErr error
	if err := s.rebuildCountsWithHook(ctx, func() {
		_, commitErr = other.In("w").Create(ctx, "a", Ask{Key: "foreign", Title: "Foreign"}, false)
	}); err != nil {
		t.Fatal(err)
	}
	if commitErr != nil {
		t.Fatal(commitErr)
	}
	checkCounts(t, s)
	page, err := s.ForHuman("h", []WorkspaceID{"w"}).List(ctx, "inbox", "")
	if err != nil || page.Counts["inbox"] != 2 {
		t.Fatalf("expected inbox=2 after cross-handle commit, got %+v err=%v", page.Counts, err)
	}
}
