package primitives

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"agent-nexus-core/internal/actors"
)

const askLapseReason = "expired"
const askExpiryPage = 50

type automaticAsk struct {
	id, inbox, thread, subject, requester, recipient string
	payload                                          map[string]any
	// threadResolved: the ask's inbox thread was already resolved while the
	// ask stayed open (a pre-fix resolve). The clock retires it quietly.
	threadResolved bool
}

// askThreadResolvedSQL is true when the ask's inbox thread is already done.
const askThreadResolvedSQL = `EXISTS(SELECT 1 FROM inbox_thread_entries en JOIN inbox_thread_state st ON st.thread_id=en.thread_id
	WHERE en.event_id=a.ask_id AND (st.resolved_at<>'' OR st.mailbox='done'))`

func askHasChoice(payload map[string]any, choice string) bool {
	options, err := normalizeStringSlice(payload["response_proposals"])
	return err == nil && slices.Contains(options, choice)
}

func askDefault(payload map[string]any) string {
	if asMapValue(payload["stakes"])["irreversible"] == true {
		return ""
	}
	choice, _ := payload["default"].(string)
	if choice != "" && askHasChoice(payload, choice) {
		return choice
	}
	return ""
}

// ExpireDueAsks runs on the existing Escalator. The deadline ledger drives
// the bounded page. A whole-second cutoff preserves the order of legacy
// timestamps with mixed precision. The transaction excludes access
// requests before any resolution can claim the ask.
func (s *Store) ExpireDueAsks(ctx context.Context, now time.Time) error {
	ctx = CanonicalMaintenanceContext(ctx)
	return s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		rows, err := tx.QueryContext(ctx, `SELECT a.ask_id,a.inbox_item_id,COALESCE(e.thread_id,''),a.subject_ref,a.requester,a.recipient,e.payload_json,`+askThreadResolvedSQL+`
			FROM brief_asks a INDEXED BY idx_brief_asks_expiry
			CROSS JOIN events e ON e.id=a.ask_id
			WHERE a.decide_by<? AND a.state='open' AND a.kind='ask'
			AND COALESCE(e.trashed_at,'')='' AND NOT EXISTS (SELECT 1 FROM access_requests ar WHERE ar.request_event_id=a.ask_id)
			ORDER BY a.decide_by,a.ask_id LIMIT ?`,
			now.UTC().Format("2006-01-02T15:04:05"), askExpiryPage)
		if err != nil {
			return err
		}
		asks := []automaticAsk{}
		for rows.Next() {
			var a automaticAsk
			var raw string
			if err = rows.Scan(&a.id, &a.inbox, &a.thread, &a.subject, &a.requester, &a.recipient, &raw, &a.threadResolved); err != nil {
				rows.Close()
				return err
			}
			var wrapper map[string]any
			if err = json.Unmarshal([]byte(raw), &wrapper); err != nil {
				rows.Close()
				return err
			}
			a.payload = asMapValue(wrapper["payload"])
			asks = append(asks, a)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		for _, a := range asks {
			choice := askDefault(a.payload)
			if a.threadResolved {
				choice = ""
			}
			if _, err = s.resolveAutomaticAskTx(ctx, tx, a, actors.SystemActorID, choice, "default"); err != nil {
				return err
			}
		}
		return pruneAskPolicyFacts(ctx, tx, now)
	})
}

// resolveAutomaticAskTx shares the human answer's unique resolution claim
// and durable requester wake. Its caller supplies verified authority.
func (s *Store) resolveAutomaticAskTx(ctx context.Context, tx *accessTx, ask automaticAsk, actor, answer, basis string) (map[string]any, error) {
	refs := []string{"event:" + ask.id}
	if ask.thread != "" {
		refs = append(refs, "thread:"+ask.thread)
	}
	if ask.subject != "" {
		refs = append(refs, ask.subject)
	}
	eventType, resolution, summary := "human_attention_withdrawn", "withdrawn", "Ask lapsed without an answer"
	requester := stripActor(ask.requester)
	payload := map[string]any{"request_event_id": ask.id, "request_event_ref": "event:" + ask.id, "requester_actor_id": requester}
	if answer == "" {
		payload["reason"], payload["withdrawn_by_actor_id"] = askLapseReason, actor
		if ask.threadResolved {
			// Never reopen or re-resolve a thread someone already settled:
			// detach the stale proposal so the resolution trigger leaves the
			// thread's state, resolver and mailbox untouched.
			payload["reason"], summary = "thread_resolved", "Ask retired: its thread was already resolved"
			if _, err := tx.ExecContext(ctx, `UPDATE inbox_thread_state SET open_proposal_event_id='',open_inbox_item_id='' WHERE open_proposal_event_id=?`, ask.id); err != nil {
				return nil, err
			}
		}
	} else {
		eventType, resolution, summary = "human_attention_responded", "answered", "Answer recorded: "+answer
		refs = append(refs, ask.inbox)
		payload["kind"], payload["outcome"], payload["response_text"] = "ask", "answered", answer
		payload["inbox_item_id"], payload["subject_ref"] = ask.inbox, ask.subject
		payload["responding_actor_id"], payload["basis"] = actor, basis
		if recipient := stripActor(ask.recipient); recipient != "" {
			payload["decided_for"] = recipient
		}
	}
	prepared, err := prepareEventForInsert(actor, map[string]any{"type": eventType, "thread_id": ask.thread, "refs": refs, "summary": summary, "payload": payload})
	if err != nil {
		return nil, err
	}
	if err = s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{dbBytes: int64(len(prepared.PayloadJSON) + len(prepared.RefsJSON) + 512)}, blobLedgerWritePlan{}); err != nil {
		return nil, err
	}
	if err = insertPreparedEvent(ctx, tx, prepared); err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO human_attention_request_resolutions(request_event_id,resolution_event_id,resolution_type,actor_id,created_at) VALUES(?,?,?,?,?)`,
		ask.id, prepared.Body["id"], resolution, actor, prepared.Body["ts"])
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return nil, err
		}
		return nil, ErrHumanAttentionAlreadyResponded
	}
	if answer != "" {
		if _, err = tx.ExecContext(ctx, `UPDATE brief_asks SET answer_basis=?,answer_for=? WHERE ask_id=?`, basis, stripActor(ask.recipient), ask.id); err != nil {
			return nil, err
		}
		// Like a human answer: close the thread at once when nobody will
		// wake or pick the answer up, instead of leaving it stuck waiting.
		if _, err = recordAnswerDispositionTx(ctx, tx, ask.id, anyStringValue(prepared.Body["id"]), actor, anyStringValue(prepared.Body["ts"]), time.Now().UTC()); err != nil {
			return nil, err
		}
	}

	if requester != "" && requester != actors.SystemActorID && !ask.threadResolved && (answer == "" || ask.payload["delivery"] != "none") {
		notify := map[string]any{"requested": true, "target_actor_id": requester, "thread_id": ask.thread, "subject_ref": ask.subject}
		if err = queueHumanAttentionAnswerWakeBatchTx(ctx, tx, ask.id, prepared.Body, notify); err != nil {
			return nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM derived_inbox_items WHERE id=?`, ask.inbox); err != nil {
		return nil, err
	}
	return prepared.Body, nil
}
