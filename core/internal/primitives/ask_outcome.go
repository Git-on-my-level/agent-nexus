package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// WithAskDeliveryPolicy configures generic routing. Empty order uses owner,
// requester, board role. Unknown entries are ignored.
func WithAskDeliveryPolicy(order []string) Option {
	return func(s *Store) {
		for _, entry := range order {
			if entry = strings.TrimSpace(entry); entry == "owner" || entry == "requester" || entry == "board_role" {
				s.askNextActorOrder = append(s.askNextActorOrder, entry)
			}
		}
	}
}

// AskOutcome performs indexed point lookups only. No projection is refreshed,
// no history is materialized, and each statement retains current authorization.
func (s *Store) AskOutcome(ctx context.Context, ref string) (map[string]any, error) {
	resolved, err := resolveResourceRef(ctx, s.db, ResourceRefInput{Type: "event", Ref: ref})
	if err != nil {
		return nil, err
	}
	var id, raw string
	err = s.db.QueryRowContext(ctx, `SELECT id,payload_json FROM events WHERE id=? AND type='human_attention_requested' AND COALESCE(trashed_at,'')=''`, resolved.ID).Scan(&id, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var wrapper map[string]any
	if err = json.Unmarshal([]byte(raw), &wrapper); err != nil {
		return nil, err
	}
	ask := asMapValue(wrapper["payload"])
	out := map[string]any{"ask_id": "event:" + id, "subject_ref": ask["subject_ref"], "status": "open", "response": nil, "delivery": []any{}}
	var resolutionID, resolutionType string
	err = s.db.QueryRowContext(ctx, `SELECT resolution_event_id,resolution_type FROM human_attention_request_resolutions WHERE request_event_id=?`, id).Scan(&resolutionID, &resolutionType)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		var responseRaw, at, eventType string
		if err = s.db.QueryRowContext(ctx, `SELECT payload_json,ts,type FROM events WHERE id=? AND COALESCE(trashed_at,'')=''`, resolutionID).Scan(&responseRaw, &at, &eventType); errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		} else if err != nil {
			return nil, err
		}
		var responseWrapper map[string]any
		if err = json.Unmarshal([]byte(responseRaw), &responseWrapper); err != nil {
			return nil, err
		}
		response := asMapValue(responseWrapper["payload"])
		response["response_event_id"] = resolutionID
		response["at"] = at
		out["response"] = response
		out["status"] = resolutionType
		if eventType == AskRetiredEventType {
			out["status"] = "withdrawn_as_stale"
			out["retirement_event_ref"] = "event:" + resolutionID
		} else if response["outcome"] == "needs_context" {
			out["status"] = "needs_context"
		}
		if eventType == "human_attention_withdrawn" {
			// status stays withdrawn: released clients treat an unknown status
			// as an error, and the pointer says the rest.
			if ref := AskSupersededBy(response); ref != "" {
				out["superseded_by"] = ref
			}
		}
		// Expiry comes from the request's structured deadline at the time of
		// withdrawal, never from a caller's free-text reason.
		if eventType == "human_attention_withdrawn" && resolutionType == "withdrawn" {
			expires, expiryErr := time.Parse(time.RFC3339Nano, anyStringValue(ask["expires_at"]))
			resolvedAt, timeErr := time.Parse(time.RFC3339Nano, at)
			if response["reason"] == askLapseReason && response["withdrawn_by_actor_id"] == "system" {
				out["status"] = "expired"
				out["retirement_event_ref"] = "event:" + resolutionID
			} else if expiryErr == nil && timeErr == nil && !resolvedAt.Before(expires) {
				out["status"] = "expired"
			}
		}
		var resultRaw string
		if e := s.db.QueryRowContext(ctx, `SELECT response_json FROM human_attention_response_claims WHERE request_event_id=?`, id).Scan(&resultRaw); e == nil {
			var result map[string]any
			if e = json.Unmarshal([]byte(resultRaw), &result); e != nil {
				return nil, e
			}
			if result["task_outcome"] != nil {
				out["task_outcome"] = result["task_outcome"]
			}
		} else if !errors.Is(e, sql.ErrNoRows) {
			return nil, e
		}
	}
	deliveries, err := s.askDeliveries(ctx, id)
	if err != nil {
		return nil, err
	}
	out["delivery"] = deliveries
	// Human follow-ups on a still-open ask: the requester sees them while it
	// waits instead of the replies vanishing until the ask is answered.
	if out["status"] == "open" {
		followups, err := s.LoadAskFollowups(ctx, []string{id})
		if err != nil {
			return nil, err
		}
		followups[id].Attach(out)
	}
	return out, nil
}
