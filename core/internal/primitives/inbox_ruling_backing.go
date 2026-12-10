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
	"fmt"
	"strings"
	"time"
)

const inboxRulingSubjectPrefix = "ruling:"

func requireProposedRulingTx(ctx context.Context, tx *accessTx, subjectRef string) error {
	rulingID, ok := strings.CutPrefix(subjectRef, inboxRulingSubjectPrefix)
	if !ok || strings.TrimSpace(rulingID) == "" {
		return inboxThreadInvalid("subject_ref must be ruling:<id>")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE standing_ruling_revision SET version=version WHERE singleton=1`); err != nil {
		return err
	}
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM standing_rulings WHERE ruling_id=?`, rulingID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != "proposed") {
		return fmt.Errorf("%w: the ruling proposal is already decided", ErrConflict)
	}
	return err
}

// ReplyInboxRulingThread appends a message to the newest backing thread whose
// subject_ref is in.SubjectRef, or composes one when none exists. Ruling status
// verification, lookup and write share one write transaction serialized with
// ruling confirmations and withdrawals, so a concurrent decision can never
// leave an orphan open conversation behind.
func (s *Store) ReplyInboxRulingThread(ctx context.Context, m InboxMutation, in InboxComposeInput) (string, bool, error) {
	rulingID, ok := strings.CutPrefix(in.SubjectRef, inboxRulingSubjectPrefix)
	if !ok || strings.TrimSpace(rulingID) == "" {
		return "", false, inboxThreadInvalid("subject_ref must be ruling:<id>")
	}
	return s.runInboxMutation(ctx, m, len(in.Body)+len(in.Subject), func(tx *accessTx, now string) (string, error) {
		if err := requireProposedRulingTx(ctx, tx, in.SubjectRef); err != nil {
			return "", err
		}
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

// resolveInboxRulingBackingTx closes any open backing conversation for each
// ruling id inside the ruling decision's own write transaction, so no
// confirmation, supersession, or withdrawal path can leave an orphan thread in
// inbox or waiting.
func resolveInboxRulingBackingTx(ctx context.Context, tx *accessTx, actor string, now time.Time, rulingIDs []string, reason string) error {
	if len(rulingIDs) == 0 {
		return nil
	}
	resolvedAt := now.UTC().Format(time.RFC3339Nano)
	for _, rulingID := range rulingIDs {
		rows, err := tx.QueryContext(ctx, `SELECT thread_id FROM inbox_thread_state INDEXED BY idx_inbox_thread_state_subject
			WHERE subject_ref=? AND mailbox!='done' ORDER BY last_activity_at DESC, thread_id`, inboxRulingSubjectPrefix+rulingID)
		if err != nil {
			return err
		}
		var threadIDs []string
		for rows.Next() {
			var tid string
			if err := rows.Scan(&tid); err != nil {
				rows.Close()
				return err
			}
			threadIDs = append(threadIDs, tid)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, tid := range threadIDs {
			st, err := loadInboxStateTx(ctx, tx, tid)
			if err != nil {
				return err
			}
			st.Mailbox, st.Turn, st.Unread, st.SnoozedUntil, st.ResolvedAt, st.ResolvedBy = "done", "none", false, "", resolvedAt, actor
			event, err := insertInboxEventTx(ctx, tx, actor, "inbox_thread_resolved", st.AnchorThreadID, st.ThreadID, "system", "Resolved: "+st.Subject, nil, map[string]any{"reason": reason})
			if err != nil {
				return err
			}
			st.TurnCount++
			st.LastActivityAt, st.LastActorID = anyStringValue(event["ts"]), actor
			if err := saveInboxStateTx(ctx, tx, st); err != nil {
				return err
			}
		}
	}
	return nil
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
