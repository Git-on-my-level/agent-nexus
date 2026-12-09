package primitives

import (
	"agent-nexus-core/internal/askpresentation"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/auth"
	"github.com/google/uuid"
)

var ErrInvalidAccessDecision = errors.New("access requests require approved or rejected")

// ErrAccessRequestExpired: a pending request past its expiry can no longer be decided.
var ErrAccessRequestExpired = errors.New("access_request_expired")

// AccessRequestTTL is how long a request waits for a person before it lapses.
const AccessRequestTTL = 14 * 24 * time.Hour

const accessRequestExpiryPage = 50

// accessRequestTime is fixed-width UTC seconds so expiry compares as text.
const accessRequestTime = "2006-01-02T15:04:05Z"

var accessGrantLabels = map[string]string{
	auth.GrantAccessAdmin:          "Manage agent access",
	auth.GrantAskTriage:            "Triage and revise asks",
	auth.GrantAskAnswerUnderRuling: "Answer asks under a ruling",
}

type AccessRequest struct {
	ID              string   `json:"id"`
	PrincipalID     string   `json:"principal_id"`
	ActorID         string   `json:"actor_id"`
	Username        string   `json:"username"`
	Grant           string   `json:"grant"`
	Grants          []string `json:"grants"`
	Reason          string   `json:"reason"`
	Status          string   `json:"status"`
	CreatedAt       string   `json:"created_at"`
	ExpiresAt       string   `json:"expires_at"`
	DecidedAt       string   `json:"decided_at,omitempty"`
	DecidedBy       string   `json:"decided_by,omitempty"`
	DecisionReason  string   `json:"decision_reason,omitempty"`
	HostID          string   `json:"host_id,omitempty"`
	HostSlug        string   `json:"host_slug,omitempty"`
	AgentName       string   `json:"agent_name,omitempty"`
	RequestEventRef string   `json:"request_event_ref"`
	InboxItemID     string   `json:"inbox_item_id"`
}

// accessRequestSelect reads a request with its host scope: two point lookups
// on the host_agents primary key and hosts primary key per row.
const accessRequestSelect = `SELECT ar.id,ar.principal_id,ar.actor_id,ar.username,ar.grants_json,ar.reason,ar.status,ar.created_at,ar.expires_at,ar.decided_at,ar.decided_by,ar.decision_reason,ar.request_event_id,ar.inbox_item_id,
	COALESCE(h.id,''),COALESCE(h.slug,''),COALESCE(ha.name,'')
	FROM access_requests ar LEFT JOIN host_agents ha ON ha.agent_id=ar.principal_id LEFT JOIN hosts h ON h.id=ha.host_id`

func scanAccessRequest(row interface{ Scan(...any) error }, now time.Time) (AccessRequest, error) {
	var out AccessRequest
	var eventID, grants string
	err := row.Scan(&out.ID, &out.PrincipalID, &out.ActorID, &out.Username, &grants, &out.Reason, &out.Status, &out.CreatedAt, &out.ExpiresAt, &out.DecidedAt, &out.DecidedBy, &out.DecisionReason, &eventID, &out.InboxItemID, &out.HostID, &out.HostSlug, &out.AgentName)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	_ = json.Unmarshal([]byte(grants), &out.Grants)
	if out.Grants == nil {
		out.Grants = []string{}
	}
	if len(out.Grants) > 0 {
		out.Grant = out.Grants[0]
		if len(out.Grants) == 1 && out.Grant == auth.GrantAccessAdmin {
			out.Grant = "auth-admin"
		}
	}
	if out.Status == "pending" && accessRequestOverdue(out.ExpiresAt, now) {
		out.Status = "expired"
	}
	out.RequestEventRef = "event:" + eventID
	return out, nil
}

func accessRequestOverdue(expiresAt string, now time.Time) bool {
	return expiresAt != "" && expiresAt <= now.UTC().Format(accessRequestTime)
}

func (s *Store) GetAccessRequest(ctx context.Context, id string) (AccessRequest, error) {
	return scanAccessRequest(s.db.QueryRowContext(ctx, accessRequestSelect+` WHERE ar.id=?`, id), time.Now())
}

// ResolveAwaitableAsk maps an await target onto its human-attention event.
// access-request:<id> is readable only by the requesting agent. Every other
// form — raw event id, event:<id>, public handle, event:<handle> — is resolved
// to the canonical event id before the access-request check. That event is
// readable by the requesting agent or a human; any other agent gets not found.
// Ordinary asks are unchanged.
// Lookups are point reads: events.handle (unique index) or events.id, then the
// access_requests primary key or the unique request_event_id index.
func (s *Store) ResolveAwaitableAsk(ctx context.Context, actorID, principalKind, ref string) (eventID, accessRequestRef string, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.Contains(ref, "/") {
		return "", "", ErrNotFound
	}
	if strings.HasPrefix(ref, "access-request:") {
		id := strings.TrimPrefix(ref, "access-request:")
		if id == "" || strings.Contains(id, ":") {
			return "", "", ErrNotFound
		}
		request, err := s.GetAccessRequest(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return "", "", ErrNotFound
			}
			return "", "", err
		}
		if principalKind != string(auth.PrincipalKindAgent) || actorID == "" || actorID != request.ActorID {
			return "", "", ErrNotFound
		}
		return strings.TrimPrefix(request.RequestEventRef, "event:"), "access-request:" + request.ID, nil
	}
	resolved, err := resolveResourceRef(ctx, s.db, ResourceRefInput{Type: "event", Ref: ref})
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidResourceRef) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	request, err := s.AccessRequestForEvent(ctx, resolved.ID)
	if errors.Is(err, ErrNotFound) {
		return resolved.ID, "", nil
	}
	if err != nil {
		return "", "", err
	}
	if principalKind == string(auth.PrincipalKindHuman) || (actorID != "" && actorID == request.ActorID) {
		return strings.TrimPrefix(request.RequestEventRef, "event:"), "access-request:" + request.ID, nil
	}
	return "", "", ErrNotFound
}

// ListPendingAccessRequests seeks access_requests_pending to the unexpired
// pending range; a request past its expiry is not listed even before the
// sweep closes it.
func (s *Store) ListPendingAccessRequests(ctx context.Context) ([]AccessRequest, error) {
	now := time.Now()
	rows, err := s.db.QueryContext(ctx, accessRequestSelect+` WHERE ar.status='pending' AND ar.expires_at>? ORDER BY ar.created_at,ar.id`, now.UTC().Format(accessRequestTime))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccessRequest{}
	for rows.Next() {
		item, err := scanAccessRequest(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// AccessSummary counts two index ranges: unexpired pending requests
// (access_requests_pending) and live enrollments (host_enrollments_pending_expiry).
func (s *Store) AccessSummary(ctx context.Context) (map[string]any, error) {
	var requests, enrollments int
	now := time.Now().UTC()
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM access_requests WHERE status='pending' AND expires_at>?),(SELECT COUNT(*) FROM host_enrollments WHERE status IN ('pending','approved') AND expires_at>?)`, now.Format(accessRequestTime), now.Format(time.RFC3339Nano)).Scan(&requests, &enrollments)
	return map[string]any{"pending_count": requests + enrollments, "pending_access_request_count": requests, "pending_host_enrollment_count": enrollments}, err
}

func accessGrantPhrase(grants []string) string {
	labels := make([]string, 0, len(grants))
	for _, grant := range grants {
		labels = append(labels, accessGrantLabels[grant])
	}
	switch len(labels) {
	case 0:
		return ""
	case 1:
		return labels[0]
	default:
		return strings.Join(labels[:len(labels)-1], ", ") + " and " + labels[len(labels)-1]
	}
}

// CreateAccessRequest commits the durable request, its shared thread, the
// canonical attention event and its audit row together. A retry while a
// pending request covers the same grants returns that request unchanged.
func (s *Store) CreateAccessRequest(ctx context.Context, actor auth.Principal, requested []string, reason string) (AccessRequest, error) {
	reason = strings.TrimSpace(reason)
	grants, err := auth.CanonicalGrants(requested, true)
	if err != nil || len(grants) == 0 || reason == "" || len([]rune(reason)) > 4000 {
		return AccessRequest{}, auth.ErrInvalidRequest
	}
	// Close the caller's own overdue requests first, in their own
	// transaction, so a lapsed request never answers for a new one.
	if err := s.expireAccessRequests(ctx, time.Now(), actor.AgentID); err != nil {
		return AccessRequest{}, err
	}
	if s.quota.enabled() && !replayOwnsQuota(ctx, s) {
		s.quotaMu.Lock()
		defer s.quotaMu.Unlock()
		// Quota reads use the database pool, so run them before opening a write
		// transaction. A retry of a pending request consumes no space.
		var pending int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM access_requests INDEXED BY access_requests_principal WHERE principal_id=? AND status='pending'`, actor.AgentID).Scan(&pending); err != nil {
			return AccessRequest{}, err
		}
		if pending == 0 {
			if err := s.checkWorkspaceWriteQuota(ctx, 0, quotaWriteDelta{dbBytes: int64(2*len(reason) + len(actor.Username) + 8192)}, blobLedgerWritePlan{}); err != nil {
				return AccessRequest{}, err
			}
		}
	}
	// A competing insert may invalidate a deferred SQLite snapshot. Start a
	// fresh transaction so the normal covering-request lookup sees the winner.
	for attempt := 0; ; attempt++ {
		request, err := s.createAccessRequest(ctx, actor, grants, reason)
		if !sqliteBusyOrLocked(err) || attempt == 2 || s.db.InWriteTransaction(ctx) {
			return request, err
		}
		select {
		case <-ctx.Done():
			return AccessRequest{}, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 10 * time.Millisecond):
		}
	}
}

func (s *Store) createAccessRequest(ctx context.Context, actor auth.Principal, grants []string, reason string) (AccessRequest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AccessRequest{}, err
	}
	defer tx.Rollback()
	if err := auth.RequireAgentTx(ctx, tx, actor); err != nil {
		return AccessRequest{}, err
	}
	missing, _, err := auth.RequestableGrantsTx(ctx, tx, actor.AgentID, grants)
	if err != nil {
		return AccessRequest{}, err
	}
	now := time.Now().UTC()
	rows, err := tx.QueryContext(ctx, accessRequestSelect+` WHERE ar.principal_id=? AND ar.status='pending' AND ar.expires_at>? ORDER BY ar.created_at,ar.id`, actor.AgentID, now.Format(accessRequestTime))
	if err != nil {
		return AccessRequest{}, err
	}
	var covering *AccessRequest
	for rows.Next() {
		item, err := scanAccessRequest(rows, now)
		if err != nil {
			rows.Close()
			return AccessRequest{}, err
		}
		if covering == nil && !slices.ContainsFunc(missing, func(grant string) bool { return !slices.Contains(item.Grants, grant) }) {
			covering = &item
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return AccessRequest{}, err
	}
	if covering != nil {
		return *covering, nil
	}
	id, threadID, eventID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	inboxID := fmt.Sprintf("inbox:review:%s:%s:%s", threadID, id, eventID)
	created := now.Format(time.RFC3339Nano)
	expires := now.Add(AccessRequestTTL).Format(accessRequestTime)
	phrase := accessGrantPhrase(missing)
	event := map[string]any{"id": eventID, "type": "human_attention_requested", "thread_id": threadID, "refs": []string{"thread:" + threadID}, "summary": "Access requested: " + strings.Join(missing, ", "), "payload": map[string]any{
		"kind": "review", "request_id": id, "title": actor.Username + " asks for " + phrase, "body": reason, "subject_ref": "thread:" + threadID, "related_refs": []string{"thread:" + threadID}, "requester_actor_id": actor.ActorID, "requester_agent_id": actor.AgentID, "requester_label": actor.Username, "response_proposals": []string{"Approve " + phrase, "Deny request"},
		"by": expires, "execution_mode": "core_action", "options": askpresentation.AccessOptions("Approve " + phrase),
		"situation": reason, "impact": actor.Username + " requests permission to " + phrase + ".",
		"if_no_answer": "The request expires without granting permissions.",
	}, "provenance": map[string]any{"sources": []string{"inferred"}}}
	prepared, err := prepareEventForInsert(actor.ActorID, event)
	if err != nil {
		return AccessRequest{}, err
	}
	handle, err := uniqueHandleTx(ctx, tx, "thread", "access-request-"+id, "access-request-"+id)
	if err != nil {
		return AccessRequest{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO threads(id,handle,kind,thread_id,updated_at,updated_by,body_json,provenance_json) VALUES(?,?,'thread',?,?,?,?,'{"sources":["inferred"]}')`, threadID, handle, threadID, created, actor.ActorID, `{"title":"Access request","type":"incident","status":"active"}`)
	if err != nil {
		return AccessRequest{}, err
	}
	if err := insertPreparedEvent(ctx, tx, prepared); err != nil {
		return AccessRequest{}, err
	}
	encoded, _ := json.Marshal(missing)
	_, err = tx.ExecContext(ctx, `INSERT INTO access_requests(id,principal_id,actor_id,username,grants_json,reason,created_at,expires_at,request_event_id,inbox_item_id) VALUES(?,?,?,?,?,?,?,?,?,?)`, id, actor.AgentID, actor.ActorID, actor.Username, string(encoded), reason, created, expires, eventID, inboxID)
	if err != nil {
		return AccessRequest{}, err
	}
	if err := auth.RecordAuthAuditEventTx(ctx, tx, auth.AuthAuditEventInput{EventType: "access_request_submitted", ActorAgentID: actor.AgentID, ActorActorID: actor.ActorID, SubjectAgentID: actor.AgentID, SubjectActorID: actor.ActorID, Metadata: map[string]any{"request_id": id, "grants": missing, "expires_at": expires}}); err != nil {
		return AccessRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return AccessRequest{}, err
	}
	return s.GetAccessRequest(ctx, id)
}

// accessDecisionReason is the reason recorded on a denial: the explicit
// decision_reason the Access route sends, otherwise the text a person typed
// when rejecting from Decide.
func accessDecisionReason(payload map[string]any) string {
	if reason, ok := payload["decision_reason"]; ok {
		return anyStringValue(reason)
	}
	if anyStringValue(payload["outcome"]) == "rejected" {
		return anyStringValue(payload["response_text"])
	}
	return ""
}

// applyAccessDecisionTx resolves by the server-owned source event, never by
// caller-supplied attention payload metadata. It participates in response
// commit. reason is recorded on a denial.
func (s *Store) applyAccessDecisionTx(ctx context.Context, tx *accessTx, sourceEventID, actorID, outcome, reason, at string) error {
	request, err := scanAccessRequest(tx.QueryRowContext(ctx, accessRequestSelect+` WHERE ar.request_event_id=?`, sourceEventID), time.Now())
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if outcome != "approved" && outcome != "rejected" {
		return ErrInvalidAccessDecision
	}
	if request.Status == "expired" {
		return ErrAccessRequestExpired
	}
	if request.Status != "pending" {
		return ErrHumanAttentionAlreadyResponded
	}
	var actor auth.Principal
	actor.ActorID = actorID
	actor.PrincipalKind = string(auth.PrincipalKindHuman)
	if err := tx.QueryRowContext(ctx, `SELECT id FROM agents WHERE actor_id=? AND revoked_at IS NULL ORDER BY id LIMIT 1`, actorID).Scan(&actor.AgentID); err != nil {
		return auth.ErrHumanRequired
	}
	if err := auth.RequireHumanTx(ctx, tx, actor); err != nil {
		return err
	}
	status, event := "denied", "access_request_denied"
	metadata := map[string]any{"request_id": request.ID, "grants": request.Grants}
	reason = strings.TrimSpace(reason)
	if outcome == "approved" {
		previous, next, err := auth.MergeGrantsTx(ctx, tx, request.PrincipalID, request.Grants, actor, map[string]any{"access_request_id": request.ID})
		if err != nil {
			return err
		}
		status, event, reason = "approved", "access_request_approved", ""
		metadata["previous_grants"], metadata["new_grants"] = previous, next
	} else if reason != "" {
		if len([]rune(reason)) > 4000 {
			return auth.ErrInvalidRequest
		}
		metadata["reason"] = reason
	}
	if _, err = tx.ExecContext(ctx, `UPDATE access_requests SET status=?,decided_at=?,decided_by=?,decision_reason=? WHERE id=? AND status='pending'`, status, at, actorID, reason, request.ID); err != nil {
		return err
	}
	if err = finishCoreAskTx(ctx, tx, sourceEventID, actorID, at); err != nil {
		return err
	}
	return auth.RecordAuthAuditEventTx(ctx, tx, auth.AuthAuditEventInput{EventType: event, ActorAgentID: actor.AgentID, ActorActorID: actor.ActorID, SubjectAgentID: request.PrincipalID, SubjectActorID: request.ActorID, Metadata: metadata})
}

// ExpireAccessRequests closes pending requests past their expiry: the
// Inbox item lapses like an unanswered ask (the requester's await ends as
// expired), the row reads expired and the auth audit log records it. It
// reads one bounded page of the access_requests_pending index per call.
func (s *Store) ExpireAccessRequests(ctx context.Context, now time.Time) error {
	return s.expireAccessRequests(ctx, now, "")
}

// ExpireDueAsksAndAccessRequests runs both deadline sweeps for the Escalator.
func (s *Store) ExpireDueAsksAndAccessRequests(ctx context.Context, now time.Time) error {
	if err := s.ExpireDueAsks(ctx, now); err != nil {
		return err
	}
	return s.ExpireAccessRequests(ctx, now)
}

func (s *Store) expireAccessRequests(ctx context.Context, now time.Time, principalID string) error {
	ctx = CanonicalMaintenanceContext(ctx)
	cutoff := now.UTC().Format(accessRequestTime)
	query, args := `SELECT id FROM access_requests WHERE status='pending' AND expires_at<=?`, []any{cutoff}
	if principalID != "" {
		query, args = `SELECT id FROM access_requests INDEXED BY access_requests_principal WHERE principal_id=? AND status='pending' AND expires_at<=?`, []any{principalID, cutoff}
	}
	var due []string
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY expires_at,id LIMIT ?`, append(args, accessRequestExpiryPage)...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		due = append(due, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(due) == 0 {
		return err
	}
	if s.quota.enabled() && !replayOwnsQuota(ctx, s) {
		s.quotaMu.Lock()
		defer s.quotaMu.Unlock()
	}
	return s.db.WriteTransaction(ctx, func(ctx context.Context, _ *accessTx) error {
		for _, id := range due {
			// Reload after acquiring the write transaction. The savepoint also
			// rolls back the withdrawal event if the resolution claim is lost.
			err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
				return s.expireAccessRequestTx(ctx, tx, id, now)
			})
			if err != nil && !errors.Is(err, ErrHumanAttentionAlreadyResponded) {
				return err
			}
		}
		return nil
	})
}

func (s *Store) expireAccessRequestTx(ctx context.Context, tx *accessTx, id string, now time.Time) error {
	var request AccessRequest
	var eventID, grants, status, expires, thread string
	var resolved, sourceExists bool
	err := tx.QueryRowContext(ctx, `SELECT ar.principal_id,ar.actor_id,ar.grants_json,ar.status,ar.expires_at,ar.request_event_id,ar.inbox_item_id,COALESCE(e.thread_id,''),e.id IS NOT NULL,
		EXISTS(SELECT 1 FROM human_attention_request_resolutions WHERE request_event_id=ar.request_event_id)
		FROM access_requests ar LEFT JOIN events e ON e.id=ar.request_event_id WHERE ar.id=?`, id).Scan(&request.PrincipalID, &request.ActorID, &grants, &status, &expires, &eventID, &request.InboxItemID, &thread, &sourceExists, &resolved)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != "pending" || !accessRequestOverdue(expires, now) {
		return nil // decided since the page was read
	}
	if sourceExists && !resolved {
		ask := automaticAsk{id: eventID, inbox: request.InboxItemID, thread: thread, requester: request.ActorID, payload: map[string]any{}}
		if _, err := s.resolveAutomaticAskTx(ctx, tx, ask, actors.SystemActorID, "", ""); err != nil {
			return err
		}
	}
	at := now.UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `UPDATE access_requests SET status='expired',decided_at=? WHERE id=? AND status='pending'`, at, id); err != nil {
		return err
	}
	_ = json.Unmarshal([]byte(grants), &request.Grants)
	return auth.RecordAuthAuditEventTx(ctx, tx, auth.AuthAuditEventInput{EventType: "access_request_expired", SubjectAgentID: request.PrincipalID, SubjectActorID: request.ActorID, Metadata: map[string]any{"request_id": id, "grants": request.Grants, "expires_at": expires}})
}

func (s *Store) AccessRequestForEvent(ctx context.Context, eventID string) (AccessRequest, error) {
	return scanAccessRequest(s.db.QueryRowContext(ctx, accessRequestSelect+` WHERE ar.request_event_id=?`, eventID), time.Now())
}

// AccessRequestsForEvents hydrates an inbox collection with one indexed query,
// preserving scoped visibility without one authorization statement per item.
func (s *Store) AccessRequestsForEvents(ctx context.Context, eventIDs []string) (map[string]AccessRequest, error) {
	out := map[string]AccessRequest{}
	if len(eventIDs) == 0 {
		return out, nil
	}
	encoded, err := json.Marshal(eventIDs)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	rows, err := s.db.QueryContext(ctx, accessRequestSelect+` WHERE ar.request_event_id IN (SELECT value FROM json_each(?))`, string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanAccessRequest(rows, now)
		if err != nil {
			return nil, err
		}
		out[item.RequestEventRef] = item
	}
	return out, rows.Err()
}
