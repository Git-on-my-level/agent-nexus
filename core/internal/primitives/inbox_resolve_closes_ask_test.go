package primitives

import (
	"context"
	"testing"
	"time"
)

func briefAskState(t *testing.T, s *Store, id string) string {
	t.Helper()
	var state string
	if err := s.db.QueryRowContext(context.Background(), `SELECT state FROM brief_asks WHERE ask_id=?`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func askInboxCount(t *testing.T, s *Store) int {
	t.Helper()
	_, count, err := s.ReadInbox(context.Background(), InboxReadOptions{AsksOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// P1: a thread resolved by a human transition or an agent's resolving reply
// must stop counting as an open ask in orient (brief_asks) and inbox summary.
func TestResolvingInboxThreadClosesItsOpenAsk(t *testing.T) {
	for _, tc := range []struct {
		name    string
		resolve func(*Store, string) error
	}{
		{"human transition", func(s *Store, id string) error {
			_, _, err := s.TransitionInboxThread(context.Background(), InboxMutation{ActorID: "human", ActorDisplay: "Human", ActorIsHuman: true, RequestScope: "test", RequestKey: "resolve", RequestHash: "h"}, id, InboxTransitionInput{Op: "resolve", Reason: "Handled elsewhere"})
			return err
		}},
		{"agent reply", func(s *Store, id string) error {
			_, _, err := s.ReplyInboxThread(context.Background(), InboxMutation{ActorID: "requester", ActorDisplay: "Requester", RequestScope: "test", RequestKey: "reply", RequestHash: "h"}, id, InboxReplyInput{Body: "Done, no longer needed.", Disposition: "resolve"})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, _, ask := askDeliveryFixture(t)
			id := anyStringValue(ask["id"])
			// The projection worker builds this row in production.
			st, err := s.GetInboxThread(context.Background(), id, "")
			if err != nil {
				t.Fatal(err)
			}
			if err = s.ReplaceDerivedInboxItems(context.Background(), anyStringValue(ask["thread_id"]), []DerivedInboxItem{{ID: st.OpenInboxItemID, ThreadID: anyStringValue(ask["thread_id"]), Category: "ask", SourceEventID: id, TriggerAt: time.Now().UTC().Format(time.RFC3339Nano), Data: map[string]any{"subject_ref": "thread:" + anyStringValue(ask["thread_id"]), "kind": "ask"}}}); err != nil {
				t.Fatal(err)
			}
			if state := briefAskState(t, s, id); state != "open" {
				t.Fatalf("fixture ask state = %q", state)
			}
			before := askInboxCount(t, s)
			if before == 0 {
				t.Fatal("fixture ask is not counted in the inbox")
			}
			if err := tc.resolve(s, id); err != nil {
				t.Fatal(err)
			}
			if state := briefAskState(t, s, id); state != "withdrawn" {
				t.Fatalf("orient still counts the resolved thread's ask: state=%q", state)
			}
			if after := askInboxCount(t, s); after != before-1 {
				t.Fatalf("inbox summary open asks %d -> %d, want a drop of one", before, after)
			}
			st, err = s.GetInboxThread(context.Background(), id, "")
			if err != nil {
				t.Fatal(err)
			}
			if st.Mailbox != "done" || st.OpenProposalEventID != "" || st.ResolvedAt == "" {
				t.Fatalf("thread not settled: %+v", st)
			}
		})
	}
}

// P4: the default-ruling clock must never reopen or re-resolve a thread that
// was already resolved while its ask stayed open.
func TestAskClockLeavesResolvedThreadDone(t *testing.T) {
	s, ws, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	ask, err := s.AppendTaskAttentionEvent(ctx, "requester", map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])},
		"payload": map[string]any{"kind": "ask", "title": "Ship it?", "subject_ref": card["ref"], "requester_actor_id": "requester", "response_proposals": []string{"Yes", "No"}, "default": "Yes"}})
	if err != nil {
		t.Fatal(err)
	}
	id := anyStringValue(ask["id"])
	// The pre-fix state: resolved by a human, proposal still open.
	if _, err = ws.DB().Exec(`UPDATE inbox_thread_state SET mailbox='done',turn='none',resolved_at='2001-01-01T00:00:00Z',resolved_by='human' WHERE open_proposal_event_id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err = ws.DB().Exec(`UPDATE brief_asks SET decide_by='2000-01-01T00:00:00Z' WHERE ask_id=?`, id); err != nil {
		t.Fatal(err)
	}
	if err = s.ExpireDueAsks(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if state := briefAskState(t, s, id); state != "withdrawn" {
		t.Fatalf("stale ask on a resolved thread was %q, want withdrawn without a default answer", state)
	}
	var mailbox, resolvedBy, resolvedAt string
	if err = ws.DB().QueryRow(`SELECT st.mailbox,st.resolved_by,st.resolved_at FROM inbox_thread_state st JOIN inbox_thread_entries en ON en.thread_id=st.thread_id WHERE en.event_id=?`, id).Scan(&mailbox, &resolvedBy, &resolvedAt); err != nil {
		t.Fatal(err)
	}
	if mailbox != "done" || resolvedBy != "human" || resolvedAt != "2001-01-01T00:00:00Z" {
		t.Fatalf("default ruling overwrote the earlier resolution: mailbox=%s by=%s at=%s", mailbox, resolvedBy, resolvedAt)
	}
}

// P4: a default answer nobody will wake on closes the thread like a human
// answer does instead of leaving it stuck in waiting.
func TestAskClockDefaultAnswerClosesNonWakeableThread(t *testing.T) {
	s, ws, card, _ := askDeliveryFixture(t)
	ctx := context.Background()
	ask, err := s.AppendTaskAttentionEvent(ctx, "requester", map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])},
		"payload": map[string]any{"kind": "ask", "title": "Merge?", "subject_ref": card["ref"], "requester_actor_id": "requester", "response_proposals": []string{"Yes", "No"}, "default": "Yes"}})
	if err != nil {
		t.Fatal(err)
	}
	id := anyStringValue(ask["id"])
	if _, err = ws.DB().Exec(`UPDATE brief_asks SET decide_by='2000-01-01T00:00:00Z' WHERE ask_id=?`, id); err != nil {
		t.Fatal(err)
	}
	if err = s.ExpireDueAsks(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if state := briefAskState(t, s, id); state != "answered" {
		t.Fatalf("state = %q", state)
	}
	var mailbox string
	if err = ws.DB().QueryRow(`SELECT st.mailbox FROM inbox_thread_state st JOIN inbox_thread_entries en ON en.thread_id=st.thread_id WHERE en.event_id=?`, id).Scan(&mailbox); err != nil {
		t.Fatal(err)
	}
	if mailbox != "done" {
		t.Fatalf("offline requester's defaulted thread mailbox = %s, want done", mailbox)
	}
}
