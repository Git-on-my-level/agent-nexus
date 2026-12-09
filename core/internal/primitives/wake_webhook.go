package primitives

import (
	"agent-nexus-core/internal/loopstats"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Standing wake webhooks notify an agent's own HTTPS endpoint of each wakeup
// addressed to it. The ledger is agent_wakeup_webhook_deliveries; ask answers
// keep their separate ask_deliveries ledger, so ask-delivery-* wakeups (the
// bridge copies of an answer) are never enqueued here.
const (
	wakeWebhookBatch       = 20
	wakeWebhookMaxAttempts = 5
	wakeWebhookLease       = time.Minute
	wakeWebhookAskPrefix   = "ask-delivery-"
	// WakeWebhooksEnv is the kill switch; "off" stops all wake deliveries.
	WakeWebhooksEnv = "ANX_WAKE_WEBHOOKS"
)

// WakeWebhooksEnabled reports whether wake webhook delivery is on. It is on
// by default; ANX_WAKE_WEBHOOKS=off disables delivery without losing rows.
func WakeWebhooksEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv(WakeWebhooksEnv)), "off")
}

// wakeWebhookTime is fixed width, so text comparison is time order.
func wakeWebhookTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000000Z")
}

// enqueueWakeWebhookDeliveriesTx fans a newly inserted wakeup out to its
// target's enabled standing webhooks inside the wakeup's own transaction.
func enqueueWakeWebhookDeliveriesTx(ctx context.Context, tx eventExec, wakeup AgentWakeup) error {
	if strings.HasPrefix(wakeup.WakeupID, wakeWebhookAskPrefix) {
		return nil
	}
	at := wakeWebhookTime(time.Now())
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO agent_wakeup_webhook_deliveries(id,wakeup_id,subscription_id,target_actor_id,next_at,created_at)
		SELECT 'wwd_'||lower(hex(randomblob(16))),?,s.id,s.actor_id,?,? FROM ask_subscriptions s
		WHERE s.actor_id=? AND s.ask_id='' AND s.enabled=1 AND s.kind='webhook' ORDER BY s.id LIMIT ?`,
		wakeup.WakeupID, at, at, wakeup.TargetActorID, standingWebhookLimit)
	if err != nil {
		return fmt.Errorf("enqueue wake webhooks: %w", err)
	}
	return nil
}

type wakeWebhookJob struct {
	ID, Wakeup, Subscription, Actor string
	Attempts                        int
}

// DeliverAgentWakeWebhooks handles one bounded due window (LIMIT 20). It
// never scans wakeups or the event ledger; a lease timestamp recovers
// interrupted sends and a compare-and-swap on attempts prevents duplicates.
func (s *Store) DeliverAgentWakeWebhooks(ctx context.Context, active func(context.Context, string) (bool, error)) error {
	if !WakeWebhooksEnabled() {
		return nil
	}
	ctx, finish := loopstats.Start(ctx, "wake_webhooks")
	defer finish()
	client := webhookHTTPClient()
	defer client.CloseIdleConnections()
	return s.deliverAgentWakeWebhooks(ctx, active, client)
}

func (s *Store) deliverAgentWakeWebhooks(ctx context.Context, active func(context.Context, string) (bool, error), client *http.Client) error {
	if s.askWebhookEncryption == nil || !WakeWebhooksEnabled() {
		return nil
	}
	now := wakeWebhookTime(time.Now())
	rows, err := s.db.QueryContext(ctx, `SELECT id,wakeup_id,subscription_id,target_actor_id,attempts FROM agent_wakeup_webhook_deliveries WHERE state='pending' AND next_at<=? ORDER BY next_at,id LIMIT ?`, now, wakeWebhookBatch)
	if err != nil {
		return err
	}
	jobs := []wakeWebhookJob{}
	for rows.Next() {
		var j wakeWebhookJob
		if err = rows.Scan(&j.ID, &j.Wakeup, &j.Subscription, &j.Actor, &j.Attempts); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, j)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	loopstats.Rows(ctx, len(jobs))
	for _, j := range jobs {
		if j.Attempts >= wakeWebhookMaxAttempts {
			if _, err = s.db.ExecContext(ctx, `UPDATE agent_wakeup_webhook_deliveries SET state='failed',reason='dead_letter: retry_limit',last_at=? WHERE id=? AND state='pending' AND attempts>=?`, wakeWebhookTime(time.Now()), j.ID, wakeWebhookMaxAttempts); err != nil {
				return err
			}
			continue
		}
		result, e := s.db.ExecContext(ctx, `UPDATE agent_wakeup_webhook_deliveries SET attempts=attempts+1,next_at=? WHERE id=? AND state='pending' AND next_at<=? AND attempts=?`, wakeWebhookTime(time.Now().Add(wakeWebhookLease)), j.ID, now, j.Attempts)
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n == 0 {
			continue
		}
		j.Attempts++
		state, reason, code, latency := s.sendWakeWebhook(ctx, j, active, client)
		if state == "pending" && j.Attempts >= wakeWebhookMaxAttempts {
			state, reason = "failed", "dead_letter: "+reason
		}
		finished := time.Now()
		next := wakeWebhookTime(finished.Add(time.Duration(1<<uint(j.Attempts)) * time.Second))
		if _, e = s.db.ExecContext(ctx, `UPDATE agent_wakeup_webhook_deliveries SET state=?,reason=?,status_code=?,latency_ms=?,last_at=?,next_at=? WHERE id=? AND attempts=?`, state, reason, code, latency, wakeWebhookTime(finished), next, j.ID, j.Attempts); e != nil {
			return e
		}
	}
	return nil
}

func (s *Store) sendWakeWebhook(ctx context.Context, j wakeWebhookJob, active func(context.Context, string) (bool, error), client *http.Client) (string, string, int, int64) {
	if active == nil {
		return "failed", "recipient_inactive", 0, 0
	}
	isActive, err := active(ctx, j.Actor)
	if err != nil {
		return "pending", "recipient_unavailable", 0, 0
	}
	if !isActive {
		return "failed", "recipient_inactive", 0, 0
	}
	var owner, endpoint string
	var secret, nonce []byte
	var enabled int
	err = s.db.QueryRowContext(ctx, `SELECT actor_id,endpoint,secret,nonce,enabled FROM ask_subscriptions WHERE id=? AND ask_id='' AND kind='webhook'`, j.Subscription).Scan(&owner, &endpoint, &secret, &nonce, &enabled)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (enabled != 1 || owner != j.Actor)) {
		return "failed", "subscription_disabled", 0, 0
	}
	if err != nil {
		return "pending", "subscription_unavailable", 0, 0
	}
	// Read the wakeup as its recipient. A wakeup that now references a
	// resource the recipient cannot see is withheld entirely.
	scoped := WithReadTickSnapshot(WithAccessScope(ctx, AccessScope{ActorID: j.Actor}))
	wakeup, err := s.GetAgentWakeup(scoped, j.Wakeup)
	if err != nil || wakeup.TargetActorID != j.Actor {
		return "failed", "wakeup_not_accessible", 0, 0
	}
	body, err := json.Marshal(wakeWebhookPayload(j.ID, wakeup))
	if err != nil || len(body) > 64<<10 {
		return "failed", "payload_too_large", 0, 0
	}
	if err = ValidateAskWebhookURL(endpoint, s.askWebhookAllowHosts); err != nil {
		return "failed", "endpoint_blocked", 0, 0
	}
	key, err := s.askWebhookEncryption.Decrypt(secret, nonce)
	if err != nil {
		return "failed", "secret_unavailable", 0, 0
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "failed", "invalid_endpoint", 0, 0
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-ANX-Event", "agent_wakeup")
	req.Header.Set("X-ANX-Timestamp", timestamp)
	req.Header.Set("X-ANX-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("X-ANX-Replay-Window", "300")
	req.Header.Set("Idempotency-Key", j.ID)
	started := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(started).Milliseconds()
	if err != nil {
		return "pending", "transport_failed", 0, latency
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return "delivered", "", resp.StatusCode, latency
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return "failed", "redirect_blocked", resp.StatusCode, latency
	default:
		return "pending", "http_failure", resp.StatusCode, latency
	}
}

// wakeWebhookPayload is the bounded agent_wakeup body. It carries only the
// wakeup as its recipient may read it, never bridge or handoff internals.
func wakeWebhookPayload(deliveryID string, w AgentWakeup) map[string]any {
	refs := w.Refs
	if refs == nil {
		refs = []string{}
	}
	return map[string]any{
		"event":            "agent_wakeup",
		"delivery_id":      deliveryID,
		"wakeup_id":        w.WakeupID,
		"thread_id":        w.ThreadID,
		"thread_title":     w.ThreadTitle,
		"trigger_event_id": w.TriggerEventID,
		"trigger_text":     w.TriggerText,
		"refs":             refs,
		"created_at":       w.CreatedAt,
	}
}

// RunAgentWakeWebhooks drains due wake deliveries once a second until ctx
// ends. The kill switch is read on every tick.
func (s *Store) RunAgentWakeWebhooks(ctx context.Context, active func(context.Context, string) (bool, error)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.DeliverAgentWakeWebhooks(ctx, active)
		}
	}
}
