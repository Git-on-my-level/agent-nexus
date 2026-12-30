package desk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"time"

	"agent-nexus-desk/internal/validate"
)

type AgentWebhook struct {
	URL        string     `json:"url"`
	Failures   int        `json:"failures"`
	DisabledAt *time.Time `json:"disabled_at"`
	LastError  string     `json:"last_error"`
}

func (s *SQLiteStore) SetAgentLenient(ctx context.Context, a Agent, lenient bool) error {
	return checked(s.db.ExecContext(ctx, "UPDATE desk_agents SET lenient_intake=? WHERE workspace_id=? AND agent_id=?", lenient, a.Workspace, a.ID))
}

func (s *SQLiteStore) GetAgentWebhook(ctx context.Context, a Agent) (w AgentWebhook, err error) {
	var disabled *int64
	err = s.db.QueryRowContext(ctx, "SELECT webhook_url,webhook_failures,webhook_disabled_at,webhook_last_error FROM desk_agents WHERE workspace_id=? AND agent_id=?", a.Workspace, a.ID).Scan(&w.URL, &w.Failures, &disabled, &w.LastError)
	if disabled != nil {
		v := time.Unix(0, *disabled).UTC()
		w.DisabledAt = &v
	}
	return
}

func (s *SQLiteStore) SetAgentWebhook(ctx context.Context, a Agent, url string) error {
	if !validate.Webhook(url) {
		return Invalid
	}
	return checked(s.db.ExecContext(ctx, "UPDATE desk_agents SET webhook_url=?,webhook_failures=0,webhook_disabled_at=NULL,webhook_last_error='' WHERE workspace_id=? AND agent_id=?", url, a.Workspace, a.ID))
}

// UpdateAgentWebhookHealth ignores stale results for a replaced destination.
// Pass an empty failure on success. The caller supplies a safe diagnostic.
func (s *SQLiteStore) UpdateAgentWebhookHealth(ctx context.Context, a Agent, url, failure string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE desk_agents SET
 webhook_failures=CASE WHEN ?='' THEN 0 ELSE webhook_failures+1 END,
 webhook_disabled_at=CASE WHEN ?!='' AND webhook_failures>=49 THEN ? END,
 webhook_last_error=? WHERE workspace_id=? AND agent_id=? AND webhook_url=? AND webhook_url!='' AND webhook_disabled_at IS NULL`,
		failure, failure, time.Now().UnixNano(), failure, a.Workspace, a.ID, url)
	return err
}

// ReopenDeliveryFailed uses the original decision version so a delayed
// failure cannot reopen a subsequent successful decision.
func (s *SQLiteStore) ReopenDeliveryFailed(ctx context.Context, a Agent, id ThreadID, version int64) error {
	if version < 1 {
		return Invalid
	}
	_, err := s.In(a.Workspace).Apply(ctx, id, Event{Kind: "delivery_failed", Actor: a, Version: version, Body: "Answer delivery failed.", system: true})
	return err
}

// WebhookWake returns only the signed metadata for actionable human events.
// Transport, destination checks at dial time and retry scheduling belong to the sender.
func (o OutboxEvent) WebhookWake(secret []byte, now time.Time) ([]byte, http.Header, error) {
	if o.Entry.Actor.Kind != "human" || !slices.Contains(actionable, o.Kind) || len(secret) == 0 {
		return nil, nil, Invalid
	}
	state := o.RequestState
	if len(state) == 0 {
		state = []byte("{}")
	}
	body := pack(obj{"schema": "anx.desk.wake.v2", "delivery_id": o.DeliveryID, "seq": o.Seq, "workspace_id": o.Workspace, "thread_id": o.ID, "ask_id": o.AskID, "kind": o.Kind, "version": o.Version, "proposal_revision": o.ProposalRevision, "request_state": state, "occurred_at": o.CreatedAt})
	stamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	headers := http.Header{}
	headers.Set("Content-Type", "application/json")
	headers.Set("X-ANX-Delivery", o.DeliveryID)
	headers.Set("X-ANX-Timestamp", stamp)
	headers.Set("X-ANX-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	return body, headers, nil
}

func (s *scope) GetAgentWebhook(ctx context.Context, a Agent) (AgentWebhook, error) {
	if !s.agent() || s.w != a.Workspace {
		return AgentWebhook{}, Forbidden
	}
	return s.SQLiteStore.GetAgentWebhook(ctx, a)
}
func (s *scope) SetAgentWebhook(ctx context.Context, a Agent, url string) error {
	if !s.agent() || s.w != a.Workspace {
		return Forbidden
	}
	return s.SQLiteStore.SetAgentWebhook(ctx, a, url)
}

// RecordWebhookResult classifies HTTP outcomes for a sender. Status zero
// denotes a transport error. Never store the remote response or request URL
// in a diagnostic. A permanent failure ends retries for this delivery.
func (s *SQLiteStore) RecordWebhookResult(ctx context.Context, a Agent, url string, event OutboxEvent, status int) (permanent bool, err error) {
	if event.Workspace != a.Workspace || event.Entry.Actor.Kind != "human" || !slices.Contains(actionable, event.Kind) {
		return false, Invalid
	}
	failure := ""
	if status < 200 || status >= 300 {
		failure = "transport error"
		if status != 0 {
			failure = "HTTP " + strconv.Itoa(status)
		}
	}
	permanent = status == http.StatusNotFound || status == http.StatusGone
	// Webhooks are wake hints; the cursor feed and /asks poll remain the source
	// of truth. Record health and stop retrying on 404/410 without reopening a
	// decision the agent may already have pulled.
	return permanent, s.UpdateAgentWebhookHealth(ctx, a, url, failure)
}
