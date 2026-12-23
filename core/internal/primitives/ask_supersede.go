package primitives

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// legacySupersededReason is how withdrawals recorded a replacement before
// payload.superseded_by existed. The reason keeps this text for old readers.
const legacySupersededReason = "Superseded by event:"

// AskSupersededBy returns the event ref of the ask that replaced a withdrawn
// one, or "" when the withdrawal was not a replacement.
func AskSupersededBy(withdrawal map[string]any) string {
	if ref := strings.TrimSpace(anyStringValue(withdrawal["superseded_by"])); ref != "" {
		return ref
	}
	if id, found := strings.CutPrefix(anyStringValue(withdrawal["reason"]), legacySupersededReason); found {
		return "event:" + id
	}
	return ""
}

// supersedableAsk is an earlier ask that a new filing may close.
type supersedableAsk struct{ id, requester string }

// supersedableAskTx resolves payload.supersedes to an ask this filing may
// close, and stores the ref by event id. A requester may close its own ask. It
// may close another requester's only by naming it explicitly while asking about
// the same subject_key on the same card: that is the same decision, not merely
// a neighbour. Any other ref, including one the caller cannot see, yields the
// zero value and the filing continues without closing anything.
func supersedableAskTx(ctx context.Context, tx *accessTx, actor, subject, subjectKey string, payload map[string]any, explicit bool) (supersedableAsk, error) {
	none := supersedableAsk{}
	ref := strings.TrimSpace(anyStringValue(payload["supersedes"]))
	if !strings.HasPrefix(ref, "event:") {
		return none, nil
	}
	resolved, err := resolveResourceRef(ctx, tx, ResourceRefInput{Type: "event", Ref: ref})
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidResourceRef) {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	payload["supersedes"] = "event:" + resolved.ID
	var requester, oldSubject, oldKey string
	var access bool
	err = tx.QueryRowContext(ctx, `SELECT trim(COALESCE(json_extract(e.payload_json,'$.payload.requester_actor_id'),'')),
		COALESCE(json_extract(e.payload_json,'$.payload.subject_ref'),''),COALESCE(json_extract(e.payload_json,'$.payload.subject_key'),''),
		EXISTS(SELECT 1 FROM access_requests r WHERE r.request_event_id=e.id)
		FROM events e WHERE e.id=? AND e.type='human_attention_requested'`, resolved.ID).Scan(&requester, &oldSubject, &oldKey, &access)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (access || requester == "") {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	own := requester == firstNonEmpty(strings.TrimSpace(anyStringValue(payload["requester_actor_id"])), actor)
	sameDecision := explicit && subjectKey != "" && subjectKey == oldKey && subject != "" && subject == oldSubject
	if !own && !sameDecision {
		return none, nil
	}
	return supersedableAsk{id: resolved.ID, requester: requester}, nil
}

// supersedeAskTx closes old in the transaction that stored its replacement, so
// the human never sees both or neither. An ask that already has an answer or
// any other resolution keeps it. It returns the closed ask's thread.
func (s *Store) supersedeAskTx(ctx context.Context, tx *accessTx, actor string, old supersedableAsk, replacement map[string]any) (string, error) {
	newRef := "event:" + anyStringValue(replacement["id"])
	if old.id == "" || newRef == "event:"+old.id {
		return "", nil
	}
	// The replacement is already written, so this transaction holds the write
	// lock and no answer can land between this read and the withdrawal.
	var resolved bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=?)`, old.id).Scan(&resolved); err != nil || resolved {
		return "", err
	}
	by := firstNonEmpty(strings.TrimSpace(anyStringValue(asMapValue(replacement["payload"])["requester_actor_id"])), actor)
	stored, err := s.withdrawHumanAttentionTx(ctx, tx, old.requester, by, old.id, map[string]any{
		"provenance": replacement["provenance"],
		"payload":    map[string]any{"reason": "Superseded by " + newRef},
	}, false, askWithdrawalCause{supersededBy: newRef})
	if err != nil {
		return "", err
	}
	return anyStringValue(stored["thread_id"]), nil
}
