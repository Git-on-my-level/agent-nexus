// Backing threads for proposed operating rulings. A human who asks a
// clarifying question on ruling:<id> starts (or continues) an ordinary inbox
// thread whose subject_ref is ruling:<id>; the ruling row stays the record of
// the proposal. No schema change: the thread is found through
// idx_inbox_thread_state_subject.

package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// ReplyInboxRulingThread appends a message to the newest backing thread whose
// subject_ref is in.SubjectRef, that the caller can see, and that is not
// done: the same row the inbox lists. A resolved conversation stays
// resolved; the next question composes a new thread. A newer row the caller
// cannot see is not chosen. Lookup and write share one write transaction, so
// concurrent first replies cannot fork the conversation, and one request
// scope covers both branches for replay.
func (s *Store) ReplyInboxRulingThread(ctx context.Context, m InboxMutation, in InboxComposeInput) (string, bool, error) {
	if in.SubjectRef == "" {
		return "", false, inboxThreadInvalid("subject_ref is required")
	}
	return s.runInboxMutation(ctx, m, len(in.Body)+len(in.Subject), func(tx *accessTx, now string) (string, error) {
		visible, visibleArgs := inboxThreadVisibleWhere(m.ActorID)
		var existing string
		err := tx.QueryRowContext(ctx, `SELECT s.thread_id FROM inbox_thread_state s INDEXED BY idx_inbox_thread_state_subject`+inboxThreadVisibleJoin+`
			WHERE s.subject_ref=? AND s.mailbox<>'done' AND `+visible+` ORDER BY s.last_activity_at DESC, s.thread_id LIMIT 1`, append([]any{in.SubjectRef}, visibleArgs...)...).Scan(&existing)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return m.composeTx(ctx, tx, now, in)
		case err != nil:
			return "", err
		}
		return m.replyTx(ctx, tx, existing, InboxReplyInput{Body: in.Body, ToActorID: in.ToActorID})
	})
}

// InboxRulingThread is the newest reader-visible backing thread for one
// subject_ref. The extra columns let a list filter match the ruling's scope
// and body when the thread's own subject_ref and preview do not, without a
// second query.
type InboxRulingThread struct {
	ThreadID, Subject, SubjectRef, Mailbox, Turn, OwnerAgentActorID string
	LastPreview, LastActivityAt, LastActorID, OpenProposalEventID   string
	SnoozedUntil, Priority, DecideBy                                string
	Unread                                                          bool
	TurnCount                                                       int
}

// InboxRulingBackingThreads returns, per subject_ref in refs, the newest
// backing thread the reader can see. One statement: an indexed seek per
// requested ref (callers pass at most InboxThreadCountCap refs), filtered by
// the list visibility predicate before the newest row is picked.
func (s *Store) InboxRulingBackingThreads(ctx context.Context, reader string, refs []string) (map[string]InboxRulingThread, error) {
	out := map[string]InboxRulingThread{}
	if len(refs) == 0 {
		return out, nil
	}
	if len(refs) > InboxThreadCountCap {
		refs = refs[:InboxThreadCountCap]
	}
	raw, _ := json.Marshal(refs)
	visible, visibleArgs := inboxThreadVisibleWhere(reader)
	rows, err := s.db.QueryContext(ctx, `SELECT s.subject_ref,s.thread_id,s.subject,s.mailbox,s.turn,s.owner_agent_actor_id,s.last_preview,s.last_activity_at,s.last_actor_id,s.unread_for_human,s.open_proposal_event_id,s.turn_count,s.snoozed_until,s.priority,s.decide_by FROM json_each(?) req
		CROSS JOIN inbox_thread_state s INDEXED BY idx_inbox_thread_state_subject ON s.subject_ref=req.value`+inboxThreadVisibleJoin+`
		WHERE `+visible+` ORDER BY s.subject_ref, s.last_activity_at DESC, s.thread_id`, append([]any{string(raw)}, visibleArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		var t InboxRulingThread
		var unread int
		if err := rows.Scan(&ref, &t.ThreadID, &t.Subject, &t.Mailbox, &t.Turn, &t.OwnerAgentActorID, &t.LastPreview, &t.LastActivityAt, &t.LastActorID, &unread, &t.OpenProposalEventID, &t.TurnCount, &t.SnoozedUntil, &t.Priority, &t.DecideBy); err != nil {
			return nil, err
		}
		if _, seen := out[ref]; !seen {
			t.SubjectRef, t.Unread = ref, unread != 0
			out[ref] = t
		}
	}
	return out, rows.Err()
}
