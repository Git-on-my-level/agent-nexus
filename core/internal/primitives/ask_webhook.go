package primitives

import (
	"agent-nexus-core/internal/loopstats"
	"agent-nexus-safehttp"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"time"
)

func ValidateAskWebhookURL(raw string, allow []string) error {
	if err := safehttp.ValidateWebhookURL(raw, allow); err != nil {
		return workInvalid("%s", err)
	}
	return nil
}

func publicWebhookIP(ip netip.Addr) bool {
	return safehttp.IsPublicIP(ip)
}

func webhookHTTPClient() *http.Client {
	return safehttp.NewWebhookClient()
}

func WithAskWebhookAllowHosts(hosts []string) Option {
	return func(s *Store) { s.askWebhookAllowHosts = append([]string(nil), hosts...) }
}

type askWebhookJob struct {
	ID, Subscription, Ask, Actor, URL string
	Secret, Nonce                     []byte
	Attempts                          int
}

// DeliverAskWebhooks handles a fixed-size due window. It never scans the event
// ledger or recomputes Inbox. Lease timestamps also recover interrupted sends.
func (s *Store) DeliverAskWebhooks(ctx context.Context, active func(context.Context, string) bool) error {
	ctx, finish := loopstats.Start(ctx, "ask_webhooks")
	defer finish()
	client := webhookHTTPClient()
	defer client.CloseIdleConnections()
	return s.deliverAskWebhooks(ctx, active, client)
}
func (s *Store) deliverAskWebhooks(ctx context.Context, active func(context.Context, string) bool, client *http.Client) error {
	if s.askWebhookEncryption == nil {
		return nil
	}
	now := time.Now().UTC()
	rows, err := s.db.QueryContext(ctx, `SELECT d.id,d.subscription_id,d.ask_id,s.actor_id,s.endpoint,s.secret,s.nonce,d.attempts FROM ask_deliveries d JOIN ask_subscriptions s ON s.id=d.subscription_id WHERE d.kind='webhook' AND d.state='pending' AND d.next_at<=? AND s.enabled=1 ORDER BY d.next_at,d.id LIMIT 20`, now.Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	jobs := []askWebhookJob{}
	for rows.Next() {
		var j askWebhookJob
		if err = rows.Scan(&j.ID, &j.Subscription, &j.Ask, &j.Actor, &j.URL, &j.Secret, &j.Nonce, &j.Attempts); err != nil {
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
		if j.Attempts >= 5 {
			if _, err = s.db.ExecContext(ctx, `UPDATE ask_deliveries SET state='failed',reason='dead_letter: retry_limit' WHERE id=? AND state='pending' AND attempts>=5`, j.ID); err != nil {
				return err
			}
			continue
		}
		result, e := s.db.ExecContext(ctx, `UPDATE ask_deliveries SET attempts=attempts+1,next_at=? WHERE id=? AND state='pending' AND next_at<=? AND attempts=?`, time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano), j.ID, now.Format(time.RFC3339Nano), j.Attempts)
		if e != nil {
			return e
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			continue
		}
		j.Attempts++
		state, reason, code, latency := s.sendAskWebhook(ctx, j, active, client)
		if state == "pending" && j.Attempts >= 5 {
			state = "failed"
			reason = "dead_letter: " + reason
		}
		if _, e = s.db.ExecContext(ctx, `INSERT OR REPLACE INTO ask_delivery_attempts(delivery_id,attempt,status_code,latency_ms,at) VALUES(?,?,?,?,?)`, j.ID, j.Attempts, code, latency, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
			return e
		}
		if e = s.recordAskWebhookResult(ctx, j, state, reason, code, latency); e != nil {
			return e
		}
	}
	return nil
}

// recordAskWebhookResult stores one attempt's outcome. A 2xx on a per-ask
// webhook is a confirmed pickup and closes a waiting_pickup thread in the
// same commit; standing webhooks are a wake transport, never a pickup.
func (s *Store) recordAskWebhookResult(ctx context.Context, j askWebhookJob, state, reason string, code int, latency int64) error {
	at := time.Now().UTC().Format(time.RFC3339Nano)
	next := time.Now().Add(time.Duration(1<<uint(j.Attempts)) * time.Second).UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE ask_deliveries SET state=?,reason=?,status_code=?,latency_ms=?,last_at=?,next_at=? WHERE id=? AND attempts=?`, state, reason, code, latency, at, next, j.ID, j.Attempts)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 1 && state == "delivered" {
		var perAsk bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ask_subscriptions WHERE id=? AND ask_id=?)`, j.Subscription, j.Ask).Scan(&perAsk); err != nil {
			return err
		}
		if perAsk {
			if err := finalizeDeliveredAskThreadTx(ctx, tx, j.Ask, at); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
func (s *Store) sendAskWebhook(ctx context.Context, j askWebhookJob, active func(context.Context, string) bool, client *http.Client) (string, string, int, int64) {
	if active == nil || !active(ctx, j.Actor) {
		return "failed", "recipient_inactive", 0, 0
	}
	scoped := WithReadTickSnapshot(WithAccessScope(ctx, AccessScope{ActorID: j.Actor}))
	out, err := s.AskOutcome(scoped, j.Ask)
	if err != nil {
		return "failed", "response_not_accessible", 0, 0
	}
	response := asMapValue(out["response"])
	payload := map[string]any{"ask_id": out["ask_id"], "card_ref": out["subject_ref"], "status": out["status"], "outcome": response["outcome"], "response_event_id": response["response_event_id"], "response_text": response["response_text"]}
	body, err := json.Marshal(payload)
	if err != nil || len(body) > 64<<10 {
		return "failed", "payload_too_large", 0, 0
	}
	if err = ValidateAskWebhookURL(j.URL, s.askWebhookAllowHosts); err != nil {
		return "failed", "endpoint_blocked", 0, 0
	}
	key, err := s.askWebhookEncryption.Decrypt(j.Secret, j.Nonce)
	if err != nil {
		return "failed", "secret_unavailable", 0, 0
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.URL, bytes.NewReader(body))
	if err != nil {
		return "failed", "invalid_endpoint", 0, 0
	}
	req.Header.Set("Content-Type", "application/json")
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
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return "delivered", "", resp.StatusCode, latency
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return "failed", "redirect_blocked", resp.StatusCode, latency
	}
	return "pending", "http_failure", resp.StatusCode, latency
}
func (s *Store) RunAskWebhooks(ctx context.Context, active func(context.Context, string) bool) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.DeliverAskWebhooks(ctx, active)
		}
	}
}
