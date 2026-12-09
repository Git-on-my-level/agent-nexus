package primitives

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"
)

// Answer dispositions (migration 172) say how an answer reaches its
// requester, and so whether its inbox thread keeps waiting on the agent.
const (
	// AnswerDispositionWaiting: the requester is wake-online and replies on
	// the thread (or resolves it with anx reply --resolve).
	AnswerDispositionWaiting = "waiting"
	// AnswerDispositionWaitingPickup: a delivery subscriber has yet to pick
	// the answer up; confirmed delivery closes the thread.
	AnswerDispositionWaitingPickup = "waiting_pickup"
	// AnswerDispositionDone: nothing will wake or pick the requester up, so
	// the thread is done as soon as the human answers.
	AnswerDispositionDone = "done"
)

// answerWakeFreshness mirrors commandcenter.BridgeFreshness: a presence
// snapshot further in the future than this is not trusted as online.
const answerWakeFreshness = 5 * time.Minute

// InboxDeliveryAwareEnabled reports the ANX_INBOX_DELIVERY_AWARE kill switch.
// It is on by default; "off" restores the legacy answered -> waiting rule.
func InboxDeliveryAwareEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("ANX_INBOX_DELIVERY_AWARE")), "off")
}

// requesterBridgeExpirySQL lists the presence expiries of the requester's
// enabled, ready wake jobs on unrevoked hosts, for an unrevoked agent whose
// persona is neither archived nor excluded, plus a hostless agent's legacy
// wake registration expiry. One agent has few rows.
const requesterBridgeExpirySQL = `SELECT expires_at FROM (
 SELECT p.expires_at AS expires_at FROM agents a
 JOIN host_agents ha ON ha.agent_id=a.id
 JOIN hosts h ON h.id=ha.host_id
 JOIN host_bridge_jobs j ON j.host_id=ha.host_id AND j.actor_id=a.actor_id AND j.kind='wake' AND j.enabled=1 AND j.ready=1
 JOIN host_bridge_presence p ON p.host_id=ha.host_id
 WHERE a.actor_id=? AND COALESCE(a.revoked_at,'')='' AND COALESCE(ha.archived_at,'')='' AND COALESCE(h.revoked_at,'')=''
 AND NOT EXISTS(SELECT 1 FROM host_exclusions hx WHERE hx.host_id=ha.host_id AND hx.name=ha.name)
 UNION ALL SELECT COALESCE(json_extract(a.metadata_json,'$.wake_registration.bridge_expires_at'),'') AS expires_at FROM agents a
 WHERE a.actor_id=? AND COALESCE(a.revoked_at,'')='' AND NOT EXISTS(SELECT 1 FROM host_agents ha WHERE ha.agent_id=a.id)
) ORDER BY expires_at DESC LIMIT 32`

// requesterWebhookOnlineSQL matches commandcenter's webhookOnlineSQL: an
// enabled standing webhook of an unrevoked, unarchived, non-excluded agent.
// Like the roster, it counts only while ANX_WAKE_WEBHOOKS is not off.
const requesterWebhookOnlineSQL = `SELECT EXISTS(SELECT 1 FROM agents a
 LEFT JOIN host_agents ha ON ha.agent_id=a.id
 LEFT JOIN hosts h ON h.id=ha.host_id
 WHERE a.actor_id=? AND COALESCE(a.revoked_at,'')='' AND COALESCE(ha.archived_at,'')='' AND COALESCE(h.revoked_at,'')=''
 AND NOT EXISTS(SELECT 1 FROM host_exclusions hx WHERE hx.host_id=ha.host_id AND hx.name=ha.name)
 AND EXISTS(SELECT 1 FROM ask_subscriptions s WHERE s.actor_id=a.actor_id AND s.ask_id='' AND s.enabled=1 AND s.kind='webhook'))`

// requesterWakeOnlineTx is the unified wake check of the dual wake transport:
// a fresh host bridge wake job, or an enabled standing webhook.
func requesterWakeOnlineTx(ctx context.Context, tx *accessTx, actorID string, now time.Time) (bool, error) {
	if strings.TrimSpace(actorID) == "" {
		return false, nil
	}
	rows, err := tx.QueryContext(ctx, requesterBridgeExpirySQL, actorID, actorID)
	if err != nil {
		return false, err
	}
	online := false
	for rows.Next() {
		var expires string
		if err := rows.Scan(&expires); err != nil {
			rows.Close()
			return false, err
		}
		if at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(expires)); err == nil && at.After(now) && at.Sub(now) <= answerWakeFreshness {
			online = true
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil || online || !WakeWebhooksEnabled() {
		return online, err
	}
	err = tx.QueryRowContext(ctx, requesterWebhookOnlineSQL, actorID).Scan(&online)
	return online, err
}

// askPickupPendingSQL: an enabled per-ask subscriber, or an ask filed for
// await/resume delivery, still has to pick the answer up.
const askPickupPendingSQL = `SELECT EXISTS(SELECT 1 FROM ask_subscriptions s
 WHERE s.ask_id=? AND s.enabled=1 AND s.kind IN ('await','bridge','webhook'))`

// recordAnswerDispositionTx runs inside every Go ask-answer transaction,
// after the resolution row (and its inbox trigger) is written. It records the
// disposition and closes the thread at once when nobody will wake or pick
// up the answer. The trigger's waiting state stays the default otherwise.
func recordAnswerDispositionTx(ctx context.Context, tx *accessTx, requestEventID, resolutionEventID, actorID, answerTS string, now time.Time) (string, error) {
	if !InboxDeliveryAwareEnabled() || strings.TrimSpace(requestEventID) == "" {
		return "", nil
	}
	var requester, delivery string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(trim(json_extract(payload_json,'$.payload.requester_actor_id')),''),actor_id,''),
		lower(trim(COALESCE(json_extract(payload_json,'$.payload.delivery'),''))) FROM events WHERE id=?`, requestEventID).Scan(&requester, &delivery)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	disposition := AnswerDispositionDone
	online, err := requesterWakeOnlineTx(ctx, tx, requester, now)
	if err != nil {
		return "", err
	}
	if online {
		disposition = AnswerDispositionWaiting
	} else if delivery == "await" || delivery == "resume" {
		disposition = AnswerDispositionWaitingPickup
	} else {
		var pending bool
		if err := tx.QueryRowContext(ctx, askPickupPendingSQL, requestEventID).Scan(&pending); err != nil {
			return "", err
		}
		if pending {
			disposition = AnswerDispositionWaitingPickup
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE human_attention_request_resolutions SET answer_disposition=? WHERE request_event_id=? AND resolution_event_id=?`, disposition, requestEventID, resolutionEventID); err != nil {
		return "", err
	}
	if disposition != AnswerDispositionDone {
		return disposition, nil
	}
	// The resolution trigger has just moved the thread to waiting and set its
	// last activity to this answer. Close it only while that still holds.
	_, err = tx.ExecContext(ctx, `UPDATE inbox_thread_state SET mailbox='done',turn='none',resolved_at=?,resolved_by=?
		WHERE thread_id=(SELECT en.thread_id FROM inbox_thread_entries en WHERE en.event_id=?)
		AND mailbox='waiting' AND open_proposal_event_id='' AND last_activity_at=?`,
		answerTS, actorID, requestEventID, answerTS)
	return disposition, err
}

// finalizeDeliveredAskThreadTx closes a waiting_pickup thread once its answer
// is confirmed delivered (await/bridge receipt or a per-ask webhook 2xx). It
// never closes a wake-online (waiting) thread, a thread with an open
// proposal, or one where anyone wrote after the answer: the answer must still
// be the thread's last activity (the resolution trigger set it), and no
// message entry may follow it.
func finalizeDeliveredAskThreadTx(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, askID, deliveredAt string) error {
	if !InboxDeliveryAwareEnabled() || strings.TrimSpace(askID) == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE inbox_thread_state SET mailbox='done',turn='none',resolved_at=?,
		resolved_by=COALESCE((SELECT r.actor_id FROM human_attention_request_resolutions r WHERE r.request_event_id=?),'')
		WHERE thread_id=(SELECT en.thread_id FROM inbox_thread_entries en WHERE en.event_id=?)
		AND mailbox='waiting' AND open_proposal_event_id=''
		AND EXISTS(SELECT 1 FROM human_attention_request_resolutions r WHERE r.request_event_id=? AND r.answer_disposition='waiting_pickup'
			AND inbox_thread_state.last_activity_at=r.created_at
			AND NOT EXISTS(SELECT 1 FROM inbox_thread_entries m INDEXED BY idx_inbox_thread_entries_thread
				WHERE m.thread_id=inbox_thread_state.thread_id AND m.kind='message' AND m.ts>r.created_at))`,
		deliveredAt, askID, askID, askID)
	return err
}
