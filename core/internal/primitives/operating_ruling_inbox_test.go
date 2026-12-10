package primitives

import (
	"context"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/askmatcher"
	"agent-nexus-core/internal/blob"
)

// Withdrawing a proposal archives OperatingRuling.JSON(), including the matcher
// that lives in ruling_matchers. Reading that archive back must keep the
// fields the inbox shows, and a corrupt archive is a read failure.
func TestGetWithdrawnOperatingRulingKeepsApplicability(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, _, now := newRulingTopicStore(t)
	proposal := OperatingRulingProposal{
		RulingID: "R-20261209-08", Scope: "workspace", Topic: "deploy", Title: "Match deploys",
		Body: "Body", SourceQuote: "quoted source", Source: "memo:deploy", Aliases: []string{"Deploy rule"},
		Matcher: &askmatcher.Spec{Predicates: []askmatcher.Predicate{{Field: "topic", Op: "eq", Value: "deploy"}}},
	}
	if _, err := s.ProposeOperatingRuling(ctx, "actor:author", proposal, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WithdrawOperatingRulings(ctx, "actor:human", true, []string{proposal.RulingID}, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var record string
	if err := s.db.QueryRowContext(ctx, `SELECT record_json FROM standing_ruling_withdrawals WHERE ruling_id=?`, proposal.RulingID).Scan(&record); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(record, `"matcher"`) || !strings.Contains(record, `"source_quote"`) || !strings.Contains(record, `"aliases"`) || !strings.Contains(record, `"memo:deploy"`) {
		t.Fatalf("archive dropped applicability: %s", record)
	}
	got, err := s.GetWithdrawnOperatingRuling(ctx, proposal.RulingID, "actor:human")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "withdrawn" || got.Title != proposal.Title || got.SourceQuote != proposal.SourceQuote || got.Source != proposal.Source ||
		len(got.Aliases) != 1 || got.Aliases[0] != "Deploy rule" || got.Matcher == nil || len(got.Matcher.Predicates) != 1 ||
		got.Matcher.Predicates[0].Field != "topic" || got.Matcher.Predicates[0].Value != "deploy" {
		t.Fatalf("withdrawn ruling = %+v matcher=%+v", got.OperatingRulingProposal, got.Matcher)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE standing_ruling_withdrawals SET record_json=? WHERE ruling_id=?`, `{`, proposal.RulingID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetWithdrawnOperatingRuling(ctx, proposal.RulingID, "actor:human"); err == nil {
		t.Fatal("corrupt archive returned a ruling")
	}
}

// The unprioritized inbox segment uses the same rtrim key as proposed rulings,
// including across a cursor, so an exact second does not sort above a later
// fraction in that second.
func TestInboxFinalSegmentOrdersFractionalTimestamps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	workspace, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()
	db := workspace.DB()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	const sec = "2026-12-09T12:00:00"
	exec(`INSERT INTO threads(id,updated_at,updated_by,body_json) VALUES('anchor',?,'owner','{}')`, sec+"Z")
	exec(`INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('ev-anchor','message_posted',?,'owner','[]','{}')`, sec+"Z")
	for _, row := range []struct{ id, at string }{
		{"thread:exact", sec + "Z"},
		{"thread:half", sec + ".5Z"},
		{"thread:later", sec + ".51Z"},
	} {
		exec(`INSERT INTO inbox_thread_state(thread_id,mailbox,turn,subject,last_activity_at,last_actor_id,created_at,anchor_event_id,anchor_thread_id)
			VALUES(?,'inbox','needs_human','Same second',?,'human',?,'ev-anchor','anchor')`, row.id, row.at, row.at)
	}
	store := NewStore(db, blob.NewFilesystemBackend(workspace.Layout().ArtifactContentDir), workspace.Layout().ArtifactContentDir)
	list := func(cursor string, limit int) ([]string, string) {
		t.Helper()
		threads, next, err := store.ListInboxThreads(ctx, InboxThreadListFilter{Mailbox: "inbox", Limit: limit, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(threads))
		for _, thread := range threads {
			if strings.HasPrefix(thread.ThreadID, "thread:") {
				ids = append(ids, thread.ThreadID)
			}
		}
		return ids, next
	}
	full, _ := list("", 10)
	want := []string{"thread:later", "thread:half", "thread:exact"}
	if strings.Join(full, ",") != strings.Join(want, ",") {
		t.Fatalf("full order = %v, want %v", full, want)
	}
	var got []string
	cursor := ""
	for pages := 0; pages < 6; pages++ {
		page, next := list(cursor, 1)
		got = append(got, page...)
		cursor = next
		if cursor == "" {
			break
		}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("paged order = %v, want %v", got, want)
	}
	rows, err := db.QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT s.thread_id FROM inbox_thread_state s INDEXED BY idx_inbox_thread_state_mailbox_chrono
		WHERE s.mailbox='inbox' AND s.decide_by='' AND s.priority='' ORDER BY `+inboxFinalRecencyOrder+` LIMIT 2`)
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
	if strings.Contains(joined, "USE TEMP B-TREE") || !strings.Contains(joined, "idx_inbox_thread_state_mailbox_chrono") {
		t.Fatalf("final segment must seek the chrono index:\n%s", joined)
	}
}
