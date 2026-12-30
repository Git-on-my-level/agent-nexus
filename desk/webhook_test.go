package desk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestWebhookRegistrationAndHealth(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	const route = "/v2/w/webhook"
	const url = "https://example.org/wake"
	ctx := context.Background()
	a := Agent{"a", "w"}
	call("a", "PUT", route, `{"url":"http://127.0.0.1/"}`, 400)
	contains(t, call("a", "PUT", route, `{"url":"`+url+`"}`, 200), url)
	contains(t, call("b", "GET", route, "", 200), `"url":""`)
	r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"q","title":"Ready?","supports_replies":true}`, 200))
	thread := "/v2/w/asks/" + string(r.ID)
	contains(t, call("a", "GET", thread, "", 200), `"wake_state":"online_webhook"`)
	health := func(failure string) {
		t.Helper()
		if err := s.UpdateAgentWebhookHealth(ctx, a, url, failure); err != nil {
			t.Fatal(err)
		}
	}
	health("410 Gone")
	contains(t, call("a", "GET", thread, "", 200), `"wake_state":"offline"`)
	health("")
	contains(t, call("a", "GET", route, "", 200), `"failures":0`, `"last_error":""`)
	for range 50 {
		health("failed")
	}
	w, err := s.GetAgentWebhook(ctx, a)
	if err != nil || w.DisabledAt == nil || w.Failures != 50 || w.LastError != "failed" {
		t.Fatal(w, err)
	}
	contains(t, call("a", "DELETE", route, "", 200), `"disabled_at":null`, `"url":""`)
}

func TestSignedWake(t *testing.T) {
	o := OutboxEvent{DeliveryID: "delivery", CreatedAt: time.Unix(100, 0).UTC(), Version: 2, Seq: 5, ProposalRevision: 1, Receipt: Receipt{"w", "t", "t"}, Effect: Effect{Kind: "decide", Entry: Entry{Actor: PrincipalInfo{Kind: "human"}, Body: "sensitive"}, Answer: &Answer{Text: "sensitive"}}}
	key := []byte("test")
	raw, h, err := o.WebhookWake(key, time.Unix(101, 0))
	if err != nil || strings.Contains(string(raw), "sensitive") {
		t.Fatal(err, string(raw))
	}
	contains(t, string(raw), `"schema":"anx.desk.wake.v2"`, `"request_state":{}`, `"seq":5`, `"ask_id":"t"`)
	mac := hmac.New(sha256.New, key)
	mac.Write(append([]byte("101."), raw...))
	if h.Get("X-ANX-Delivery") != "delivery" || h.Get("X-ANX-Timestamp") != "101" || h.Get("X-ANX-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
		t.Fatal(h)
	}
	for _, kind := range []string{"note", "create", "snooze", "reply"} {
		o.Kind = kind
		if kind == "reply" {
			o.Entry.Actor.Kind = "agent"
		}
		if _, _, err = o.WebhookWake(key, time.Now()); err != Invalid {
			t.Fatalf("accepted %s", kind)
		}
	}
}

func TestPermanentWebhookFailure(t *testing.T) {
	for _, status := range []int{404, 410} {
		s := setup(t)
		ctx := context.Background()
		a := Agent{"a", "w"}
		const url = "https://example.org/webhook"
		if err := s.Register(ctx, a, "a"); err != nil {
			t.Fatal(err)
		}
		if err := s.SetAgentWebhook(ctx, a, url); err != nil {
			t.Fatal(err)
		}
		r, err := s.In("w").Create(ctx, "a", Ask{Key: "q", Title: "Ship?"}, false)
		if err != nil {
			t.Fatal(err)
		}
		h := s.ForHuman("h", []WorkspaceID{"w"})
		if _, err = h.Apply(ctx, r.ID, Event{Kind: "decide", Body: "yes"}); err != nil {
			t.Fatal(err)
		}
		if _, err = h.Apply(ctx, r.ID, Event{Kind: "note", Body: "Later"}); err != nil {
			t.Fatal(err)
		}
		var data []byte
		if err = s.db.QueryRow("SELECT data FROM desk_outbox WHERE kind='decide'").Scan(&data); err != nil {
			t.Fatal(err)
		}
		event := parseJSON[OutboxEvent](t, string(data))
		if stop, err := s.RecordWebhookResult(ctx, a, url, event, 503); err != nil || stop {
			t.Fatal(stop, err)
		}
		if stop, err := s.RecordWebhookResult(ctx, a, url, event, status); err != nil || !stop {
			t.Fatal(stop, err)
		}
		th, err := h.Get(ctx, "w", r.ID)
		if err != nil || th.Mailbox(time.Now()) != "done" {
			t.Fatal(th, err)
		}
		// Explicit ReopenDeliveryFailed still reopens on demand.
		if err := s.ReopenDeliveryFailed(ctx, a, r.ID, event.Version); err != nil {
			t.Fatal(err)
		}
		th, err = h.Get(ctx, "w", r.ID)
		if err != nil || th.Mailbox(time.Now()) != "inbox" || th.Last.Actor.Kind != "system" {
			t.Fatal(th, err)
		}
		health, err := s.GetAgentWebhook(ctx, a)
		if err != nil || health.Failures != 2 || health.LastError == "" {
			t.Fatal(health, err)
		}
	}
}
