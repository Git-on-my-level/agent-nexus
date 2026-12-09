package primitives

import (
	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/secrets"
	"agent-nexus-core/internal/storage"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func wakeWebhookFixture(t *testing.T) (*Store, *storage.Workspace, map[string]any) {
	t.Helper()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	enc, _ := secrets.NewEncryptor(strings.Repeat("cd", 32), "v1")
	s := NewStore(ws.DB(), blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir, WithAskWebhookEncryption(enc))
	sub, err := s.CreateAskSubscription(ctx, "target", "", AskSubscriptionInput{Kind: "webhook", Label: "wake webhook", URL: "https://hooks.example.com/anx/T0KEN?sig=query-secret"})
	if err != nil {
		t.Fatal(err)
	}
	return s, ws, sub
}

func seedWake(t *testing.T, s *Store, id, actor string, refs ...string) {
	t.Helper()
	if _, err := s.UpsertAgentWakeup(context.Background(), AgentWakeup{WakeupID: id, TargetHandle: "target", TargetActorID: actor, ThreadID: "thread-" + id, ThreadTitle: "Title " + id, TriggerEventID: "event-" + id, TriggerText: "Wake " + id, Refs: refs}); err != nil {
		t.Fatal(err)
	}
}

func wakeDeliveryRows(t *testing.T, ws *storage.Workspace) map[string][2]string {
	t.Helper()
	rows, err := ws.DB().Query(`SELECT wakeup_id,state,reason FROM agent_wakeup_webhook_deliveries`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][2]string{}
	for rows.Next() {
		var id, state, reason string
		if err := rows.Scan(&id, &state, &reason); err != nil {
			t.Fatal(err)
		}
		out[id] = [2]string{state, reason}
	}
	return out
}

func dueNow(t *testing.T, ws *storage.Workspace) {
	t.Helper()
	if _, err := ws.DB().Exec(`UPDATE agent_wakeup_webhook_deliveries SET next_at='2000-01-01T00:00:00.000000000Z' WHERE state='pending'`); err != nil {
		t.Fatal(err)
	}
}

func TestWakeWebhookEnqueueSkipsAskDeliveriesAndOtherActors(t *testing.T) {
	t.Parallel()
	s, ws, _ := wakeWebhookFixture(t)
	seedWake(t, s, "wake-1", "target")
	seedWake(t, s, "wake-1", "target") // replay: no second row
	seedWake(t, s, "ask-delivery-sub.ask", "target")
	seedWake(t, s, "wake-other", "someone-else")
	got := wakeDeliveryRows(t, ws)
	if len(got) != 1 || got["wake-1"][0] != "pending" {
		t.Fatalf("enqueued %#v", got)
	}
}

func TestWakeWebhookDeliversSignedBoundedPayload(t *testing.T) {
	t.Parallel()
	s, ws, sub := wakeWebhookFixture(t)
	ctx := context.Background()
	seedWake(t, s, "wake-sign", "target", "thread:thread-wake-sign")
	calls := 0
	client := &http.Client{Transport: askRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(anyStringValue(sub["secret"])))
		mac.Write([]byte(r.Header.Get("X-ANX-Timestamp") + "."))
		mac.Write(body)
		if got := r.Header.Get("X-ANX-Signature"); got != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
			t.Errorf("signature %s", got)
		}
		if r.Header.Get("X-ANX-Replay-Window") != "300" || !strings.HasPrefix(r.Header.Get("Idempotency-Key"), "wwd_") {
			t.Errorf("headers %v", r.Header)
		}
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatal(err)
		}
		if payload["event"] != "agent_wakeup" || payload["wakeup_id"] != "wake-sign" || payload["delivery_id"] != r.Header.Get("Idempotency-Key") || payload["trigger_text"] != "Wake wake-sign" || payload["thread_title"] != "Title wake-sign" {
			t.Errorf("payload %s", body)
		}
		if strings.Contains(string(body), anyStringValue(sub["secret"])) || strings.Contains(string(body), "T0KEN") {
			t.Errorf("secret leaked: %s", body)
		}
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}
	for i := 0; i < 2; i++ {
		if err := s.deliverAgentWakeWebhooks(ctx, func(context.Context, string) (bool, error) { return true, nil }, client); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 || wakeDeliveryRows(t, ws)["wake-sign"][0] != "delivered" {
		t.Fatalf("calls=%d rows=%#v", calls, wakeDeliveryRows(t, ws))
	}
}

func TestWakeWebhookRetryDeadLetterAndRedirect(t *testing.T) {
	t.Parallel()
	s, ws, _ := wakeWebhookFixture(t)
	ctx := context.Background()
	seedWake(t, s, "wake-retry", "target")
	attempts, key := 0, ""
	client := &http.Client{Transport: askRoundTrip(func(r *http.Request) (*http.Response, error) {
		attempts++
		if key != "" && key != r.Header.Get("Idempotency-Key") {
			t.Error("retry changed idempotency key")
		}
		key = r.Header.Get("Idempotency-Key")
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("upstream detail")), Header: http.Header{}}, nil
	})}
	for i := 0; i < 8; i++ {
		dueNow(t, ws)
		if err := s.deliverAgentWakeWebhooks(ctx, func(context.Context, string) (bool, error) { return true, nil }, client); err != nil {
			t.Fatal(err)
		}
	}
	if got := wakeDeliveryRows(t, ws)["wake-retry"]; attempts != wakeWebhookMaxAttempts || got[0] != "failed" || got[1] != "dead_letter: http_failure" {
		t.Fatalf("attempts=%d row=%v", attempts, got)
	}
	seedWake(t, s, "wake-redirect", "target")
	redirect := &http.Client{Transport: askRoundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 302, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{"Location": {"https://127.0.0.1/"}}}, nil
	}), CheckRedirect: webhookHTTPClient().CheckRedirect}
	if err := s.deliverAgentWakeWebhooks(ctx, func(context.Context, string) (bool, error) { return true, nil }, redirect); err != nil {
		t.Fatal(err)
	}
	if got := wakeDeliveryRows(t, ws)["wake-redirect"]; got[0] != "failed" || got[1] != "redirect_blocked" {
		t.Fatalf("redirect row %v", got)
	}
}

func TestWakeWebhookCASPreventsDuplicateSend(t *testing.T) {
	t.Parallel()
	s, ws, _ := wakeWebhookFixture(t)
	ctx := context.Background()
	seedWake(t, s, "wake-cas", "target")
	calls := 0
	var client *http.Client
	client = &http.Client{Transport: askRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			// A concurrent worker observing the leased row must not resend.
			if err := s.deliverAgentWakeWebhooks(ctx, func(context.Context, string) (bool, error) { return true, nil }, client); err != nil {
				t.Error(err)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}
	if err := s.deliverAgentWakeWebhooks(ctx, func(context.Context, string) (bool, error) { return true, nil }, client); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("duplicate sends: %d", calls)
	}
	_ = ws
}

func TestWakeWebhookFailsClosed(t *testing.T) {
	ctx := context.Background()
	s, ws, sub := wakeWebhookFixture(t)
	private, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": "Private wake sentinel"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchThread(ctx, "owner", anyStringValue(private["thread_id"]), map[string]any{"pm_actor_id": "owner"}, nil); err != nil {
		t.Fatal(err)
	}
	seedWake(t, s, "wake-private", "target", anyStringValue(private["ref"]))
	seedWake(t, s, "wake-inactive", "target")
	sent := 0
	client := &http.Client{Transport: askRoundTrip(func(r *http.Request) (*http.Response, error) {
		sent++
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "Private wake sentinel") || strings.Contains(string(body), anyStringValue(private["ref"])) {
			t.Errorf("private content sent: %s", body)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}
	active := func(_ context.Context, actor string) (bool, error) { return actor == "target", nil }
	inactive := func(context.Context, string) (bool, error) { return false, nil }
	// The private wakeup is withheld; then the remaining one finds the
	// recipient inactive.
	if _, err = ws.DB().Exec(`UPDATE agent_wakeup_webhook_deliveries SET next_at='2999-01-01T00:00:00.000000000Z' WHERE wakeup_id='wake-inactive'`); err != nil {
		t.Fatal(err)
	}
	if err = s.deliverAgentWakeWebhooks(ctx, active, client); err != nil {
		t.Fatal(err)
	}
	dueNow(t, ws)
	if err = s.deliverAgentWakeWebhooks(ctx, inactive, client); err != nil {
		t.Fatal(err)
	}
	rows := wakeDeliveryRows(t, ws)
	if sent != 0 || rows["wake-private"] != [2]string{"failed", "wakeup_not_accessible"} || rows["wake-inactive"] != [2]string{"failed", "recipient_inactive"} {
		t.Fatalf("sent=%d rows=%#v", sent, rows)
	}
	// A disabled subscription stops pending deliveries.
	seedWake(t, s, "wake-disabled", "target")
	if err = s.DisableStandingSubscription(ctx, "target", anyStringValue(sub["id"])); err != nil {
		t.Fatal(err)
	}
	if err = s.deliverAgentWakeWebhooks(ctx, active, client); err != nil {
		t.Fatal(err)
	}
	if got := wakeDeliveryRows(t, ws)["wake-disabled"]; sent != 0 || got != [2]string{"failed", "subscription_disabled"} {
		t.Fatalf("disabled sent=%d row=%v", sent, got)
	}
	// An endpoint that now fails SSRF validation is never contacted.
	if _, err = ws.DB().Exec(`UPDATE ask_subscriptions SET enabled=1,endpoint='https://127.0.0.1/hook' WHERE id=?`, anyStringValue(sub["id"])); err != nil {
		t.Fatal(err)
	}
	seedWake(t, s, "wake-ssrf", "target")
	if err = s.deliverAgentWakeWebhooks(ctx, active, client); err != nil {
		t.Fatal(err)
	}
	if got := wakeDeliveryRows(t, ws)["wake-ssrf"]; sent != 0 || got != [2]string{"failed", "endpoint_blocked"} {
		t.Fatalf("ssrf sent=%d row=%v", sent, got)
	}
}

func TestWakeWebhookKillSwitch(t *testing.T) {
	t.Setenv(WakeWebhooksEnv, "off")
	s, ws, _ := wakeWebhookFixture(t)
	seedWake(t, s, "wake-off", "target")
	client := &http.Client{Transport: askRoundTrip(func(r *http.Request) (*http.Response, error) {
		t.Error("delivery attempted while disabled")
		return nil, errors.New("disabled")
	})}
	if err := s.deliverAgentWakeWebhooks(context.Background(), func(context.Context, string) (bool, error) { return true, nil }, client); err != nil {
		t.Fatal(err)
	}
	if err := s.DeliverAgentWakeWebhooks(context.Background(), func(context.Context, string) (bool, error) { return true, nil }); err != nil {
		t.Fatal(err)
	}
	if got := wakeDeliveryRows(t, ws)["wake-off"]; got[0] != "pending" {
		t.Fatalf("row %v", got)
	}
	if WakeWebhooksEnabled() {
		t.Fatal("kill switch ignored")
	}
}

func TestStandingSubscriptionsListAndDisableAreActorScoped(t *testing.T) {
	t.Parallel()
	s, ws, sub := wakeWebhookFixture(t)
	ctx := context.Background()
	list, err := s.ListStandingSubscriptions(ctx, "target")
	if err != nil || len(list) != 1 || list[0].ID != anyStringValue(sub["id"]) || list[0].EndpointHost != "hooks.example.com" || !list[0].Enabled || list[0].Kind != "webhook" {
		t.Fatalf("list %#v %v", list, err)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), "T0KEN") || strings.Contains(string(raw), "query-secret") || strings.Contains(string(raw), anyStringValue(sub["secret"])) {
		t.Fatalf("list leaks endpoint or secret: %s", raw)
	}
	if other, _ := s.ListStandingSubscriptions(ctx, "intruder"); len(other) != 0 {
		t.Fatalf("other actor sees %#v", other)
	}
	if err = s.DisableStandingSubscription(ctx, "intruder", anyStringValue(sub["id"])); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign disable: %v", err)
	}
	if err = s.DisableStandingSubscription(ctx, "target", anyStringValue(sub["id"])); err != nil {
		t.Fatal(err)
	}
	if err = s.DisableStandingSubscription(ctx, "target", anyStringValue(sub["id"])); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second disable: %v", err)
	}
	var enabled int
	if err = ws.DB().QueryRow(`SELECT enabled FROM ask_subscriptions WHERE id=?`, anyStringValue(sub["id"])).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("soft disable kept row: enabled=%d %v", enabled, err)
	}
	if list, _ = s.ListStandingSubscriptions(ctx, "target"); len(list) != 0 {
		t.Fatalf("disabled still listed: %#v", list)
	}
	seedWake(t, s, "wake-after-disable", "target")
	if got := wakeDeliveryRows(t, ws); len(got) != 0 {
		t.Fatalf("disabled subscription enqueued %#v", got)
	}
}

func TestWakeWebhookTransientRecipientErrorRetriesAndHandoffEnqueuesAtomically(t *testing.T) {
	t.Parallel()
	s, ws, _ := wakeWebhookFixture(t)
	ctx := context.Background()
	handoffID := AgentHandoffID("ws-1", "sender", "target", "2099-01-01T00:00:00Z", []string{"card:c1"})
	if _, err := s.CreateAgentHandoff(ctx, AgentHandoff{
		ID: handoffID, SenderActorID: "sender", RecipientActorID: "target",
		WorkspaceID: "ws-1", Refs: []string{"card:c1"}, ExpiresAt: "2099-01-01T00:00:00Z",
	}, "target"); err != nil {
		t.Fatal(err)
	}
	if got := wakeDeliveryRows(t, ws)[handoffID]; got[0] != "pending" {
		t.Fatalf("handoff delivery not enqueued: %v", got)
	}
	lookupErr := func(context.Context, string) (bool, error) { return false, errors.New("db busy") }
	sent := 0
	client := &http.Client{Transport: askRoundTrip(func(r *http.Request) (*http.Response, error) {
		sent++
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}
	if err := s.deliverAgentWakeWebhooks(ctx, lookupErr, client); err != nil {
		t.Fatal(err)
	}
	if got := wakeDeliveryRows(t, ws)[handoffID]; sent != 0 || got != [2]string{"pending", "recipient_unavailable"} {
		t.Fatalf("transient error must stay pending: sent=%d row=%v", sent, got)
	}
	dueNow(t, ws)
	if err := s.deliverAgentWakeWebhooks(ctx, func(context.Context, string) (bool, error) { return true, nil }, client); err != nil {
		t.Fatal(err)
	}
	if got := wakeDeliveryRows(t, ws)[handoffID]; sent != 1 || got[0] != "delivered" {
		t.Fatalf("retry after transient error failed: sent=%d row=%v", sent, got)
	}
}
