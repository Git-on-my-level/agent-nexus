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
// subject_ref is in.SubjectRef, or composes one when none exists. Lookup and
// write share one write transaction, so concurrent first replies cannot fork
// the conversation, and one request scope covers both branches for replay.
func (s *Store) ReplyInboxRulingThread(ctx context.Context, m InboxMutation, in InboxComposeInput) (string, bool, error) {
	if in.SubjectRef == "" {
		return "", false, inboxThreadInvalid("subject_ref is required")
	}
	return s.runInboxMutation(ctx, m, len(in.Body)+len(in.Subject), func(tx *accessTx, now string) (string, error) {
		var existing string
		err := tx.QueryRowContext(ctx, `SELECT thread_id FROM inbox_thread_state INDEXED BY idx_inbox_thread_state_subject
			WHERE subject_ref=? ORDER BY last_activity_at DESC, thread_id LIMIT 1`, in.SubjectRef).Scan(&existing)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return m.composeTx(ctx, tx, now, in)
		case err != nil:
			return "", err
		}
		return m.replyTx(ctx, tx, existing, InboxReplyInput{Body: in.Body, ToActorID: in.ToActorID})
	})
}

// InboxRulingBackingThreads returns, per subject_ref in refs, the newest
// backing thread the reader can see. One statement: an indexed seek per
// requested ref (callers pass at most InboxThreadCountCap refs), filtered by
// the list visibility predicate before the newest row is picked.
func (s *Store) InboxRulingBackingThreads(ctx context.Context, reader string, refs []string) (map[string]InboxThreadLink, error) {
	out := map[string]InboxThreadLink{}
	if len(refs) == 0 {
		return out, nil
	}
	if len(refs) > InboxThreadCountCap {
		refs = refs[:InboxThreadCountCap]
	}
	raw, _ := json.Marshal(refs)
	visible, visibleArgs := inboxThreadVisibleWhere(reader)
	rows, err := s.db.QueryContext(ctx, `SELECT s.subject_ref,s.thread_id,s.subject,s.mailbox FROM json_each(?) req
		CROSS JOIN inbox_thread_state s INDEXED BY idx_inbox_thread_state_subject ON s.subject_ref=req.value`+inboxThreadVisibleJoin+`
		WHERE `+visible+` ORDER BY s.subject_ref, s.last_activity_at DESC, s.thread_id`, append([]any{string(raw)}, visibleArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		var l InboxThreadLink
		if err := rows.Scan(&ref, &l.ThreadID, &l.Subject, &l.Mailbox); err != nil {
			return nil, err
		}
		if _, seen := out[ref]; !seen {
			out[ref] = l
		}
	}
	return out, rows.Err()
}
