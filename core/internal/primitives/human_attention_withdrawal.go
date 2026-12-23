package primitives

import (
	"agent-nexus-core/internal/workprojection"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// AppendHumanAttentionWithdrawal records a requester's withdrawal atomically
// with the request's unique resolution claim. A concurrent human response and
// withdrawal can therefore never both resolve the same ask.
func (s *Store) AppendHumanAttentionWithdrawal(ctx context.Context, actorID, sourceEventID string, event map[string]any) (map[string]any, error) {
	return s.appendHumanAttentionWithdrawal(ctx, actorID, sourceEventID, event, false)
}
func (s *Store) appendHumanAttentionWithdrawal(ctx context.Context, actorID, sourceEventID string, event map[string]any, onlyIfClosed bool) (map[string]any, error) {
	return s.withdrawHumanAttention(ctx, actorID, actorID, sourceEventID, event, onlyIfClosed, askWithdrawalCause{})
}

// appendHumanAttentionWithdrawalAs records a withdrawal by someone other than
// the requester: an agent reviewing a moot curation suggestion. actorID must still be
// the ask's requester; withdrawnBy is who decided.
func (s *Store) appendHumanAttentionWithdrawalAs(ctx context.Context, actorID, withdrawnBy, sourceEventID string, event map[string]any) (map[string]any, error) {
	return s.withdrawHumanAttention(ctx, actorID, strings.TrimSpace(withdrawnBy), sourceEventID, event, false, askWithdrawalCause{curationReview: true})
}

// askWithdrawalCause is server-derived context for a withdrawal. It is never
// read from a caller's event, so a client cannot forge a replacement pointer.
type askWithdrawalCause struct {
	curationReview bool
	// supersededBy is the event ref of the ask that replaced this one.
	supersededBy string
}

func (s *Store) withdrawHumanAttention(ctx context.Context, actorID, withdrawnBy, sourceEventID string, event map[string]any, onlyIfClosed bool, cause askWithdrawalCause) (map[string]any, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("primitives store database is not initialized")
	}
	actorID = strings.TrimSpace(actorID)
	sourceEventID = strings.TrimSpace(sourceEventID)
	if actorID == "" || sourceEventID == "" || withdrawnBy == "" {
		return nil, fmt.Errorf("request actor and source event id are required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	stored, err := s.withdrawHumanAttentionTx(ctx, tx, actorID, withdrawnBy, sourceEventID, event, onlyIfClosed, cause)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return stored, nil
}

// withdrawHumanAttentionTx records the withdrawal inside the caller's
// transaction. An error leaves partial writes behind, so the caller must roll
// back. A nil event without an error means onlyIfClosed found the subject open.
func (s *Store) withdrawHumanAttentionTx(ctx context.Context, tx *accessTx, actorID, withdrawnBy, sourceEventID string, event map[string]any, onlyIfClosed bool, cause askWithdrawalCause) (map[string]any, error) {
	var sourceType, threadID, requesterActorID, refsJSON, payloadJSON string
	err := tx.QueryRowContext(ctx, `SELECT type,COALESCE(thread_id,''),
		trim(COALESCE(json_extract(payload_json,'$.payload.requester_actor_id'),'')),refs_json,payload_json
		FROM events WHERE id=?`, sourceEventID).Scan(&sourceType, &threadID, &requesterActorID, &refsJSON, &payloadJSON)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load human attention request for withdrawal: %w", err)
	}
	if sourceType != "human_attention_requested" {
		return nil, ErrNotFound
	}
	if requesterActorID != actorID {
		return nil, ErrForbidden
	}
	var accessRequestCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM access_requests WHERE request_event_id=?`, sourceEventID).Scan(&accessRequestCount); err != nil {
		return nil, err
	}
	if accessRequestCount > 0 {
		return nil, ErrForbidden
	}

	var sourceWrapper map[string]any
	if err := json.Unmarshal([]byte(payloadJSON), &sourceWrapper); err != nil {
		return nil, fmt.Errorf("decode human attention request: %w", err)
	}
	sourcePayload, _ := sourceWrapper["payload"].(map[string]any)
	var sourceRefs []string
	if err := json.Unmarshal([]byte(refsJSON), &sourceRefs); err != nil {
		return nil, fmt.Errorf("decode human attention request refs: %w", err)
	}
	requestPayload, _ := event["payload"].(map[string]any)
	reason := strings.TrimSpace(anyStringValue(requestPayload["reason"]))
	if reason == "" {
		return nil, fmt.Errorf("withdrawal reason is required")
	}

	if onlyIfClosed {
		resolved, e := resolveResourceRef(ctx, tx, ResourceRefInput{Type: "card", Ref: anyStringValue(sourcePayload["subject_ref"])})
		if e != nil {
			return nil, e
		}
		var closed bool
		e = tx.QueryRowContext(ctx, `SELECT `+workprojection.ClosedSQL()+` FROM cards c LEFT JOIN work_metadata m ON m.card_id=c.id LEFT JOIN work_observations o ON o.id=m.latest_observation_id WHERE c.id=?`, resolved.ID).Scan(&closed)
		if e == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		if e != nil {
			return nil, e
		}
		if !closed {
			// An imported/backfilled due row may also predate a reopening.
			if _, e = tx.ExecContext(ctx, `UPDATE ask_subjects SET due_at=COALESCE(julianday(?),1e20),close_reason='expired' WHERE ask_id=?`, anyStringValue(sourcePayload["expires_at"]), sourceEventID); e != nil {
				return nil, e
			}
			return nil, nil
		}
	}
	refs := []string{"event:" + sourceEventID}
	if threadID != "" {
		refs = append(refs, "thread:"+threadID)
	}
	if subjectRef := strings.TrimSpace(anyStringValue(sourcePayload["subject_ref"])); subjectRef != "" {
		refs = append(refs, subjectRef)
	}
	event["type"] = "human_attention_withdrawn"
	event["thread_id"] = threadID
	event["summary"] = "Ask withdrawn by requester"
	if cause.curationReview {
		event["summary"] = "Ask withdrawn after agent curation review"
	}
	if cause.supersededBy != "" {
		event["summary"] = "Ask superseded by a newer ask"
	}
	for _, ref := range sourceRefs {
		refs = appendUnique(refs, ref)
	}
	event["refs"] = refs
	event["payload"] = map[string]any{
		"request_event_id":      sourceEventID,
		"request_event_ref":     "event:" + sourceEventID,
		"requester_actor_id":    actorID,
		"withdrawn_by_actor_id": withdrawnBy,
		"reason":                reason,
	}
	if cause.supersededBy != "" {
		event["payload"].(map[string]any)["status"] = "superseded"
		event["payload"].(map[string]any)["superseded_by"] = cause.supersededBy
	}
	if sources := anyStringSlice(asMapValue(event["provenance"])["sources"]); cause.supersededBy == "" && withdrawnBy != actorID && len(sources) > 0 {
		event["payload"].(map[string]any)["proposal_event_ref"] = sources[0]
	}
	prepared, err := prepareEventForInsert(withdrawnBy, event)
	if err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{dbBytes: int64(len(prepared.PayloadJSON) + len(prepared.RefsJSON) + 512)}, blobLedgerWritePlan{}); err != nil {
		return nil, err
	}
	if err := insertPreparedEvent(ctx, tx, prepared); err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO human_attention_request_resolutions(request_event_id,resolution_event_id,resolution_type,actor_id,created_at) VALUES(?,?,'withdrawn',?,?)`, sourceEventID, prepared.Body["id"], withdrawnBy, prepared.Body["ts"])
	if err != nil {
		return nil, err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if inserted == 0 {
		return nil, ErrHumanAttentionAlreadyResponded
	}
	return prepared.Body, nil
}
