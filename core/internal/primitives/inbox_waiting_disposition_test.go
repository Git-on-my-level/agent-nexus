package primitives

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/storage"
)

// dispositionFixture files one ask from "requester" with the given delivery
// mode and returns the store, workspace and ask event.
func dispositionFixture(t *testing.T, delivery string) (*Store, *storage.Workspace, map[string]any) {
	t.Helper()
	s, ws, card, _ := askDeliveryFixture(t)
	payload := map[string]any{"subject_ref": card["ref"], "requester_actor_id": "requester", "requester_label": "requester", "kind": "ask", "title": "Ship it?", "response_proposals": []string{"Ship"}}
	if delivery != "" {
		payload["delivery"] = delivery
	}
	ask, err := s.AppendEvent(context.Background(), "requester", map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "refs": []string{anyStringValue(card["ref"])}, "payload": payload})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.DB().Exec(`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('requester-agent','requester','requester','now','now','{"principal_kind":"agent"}')`); err != nil {
		t.Fatal(err)
	}
	return s, ws, ask
}

func threadMailbox(t *testing.T, ws *storage.Workspace, askID string) (string, string, string) {
	t.Helper()
	var mailbox, turn, resolvedAt string
	if err := ws.DB().QueryRow(`SELECT s.mailbox,s.turn,s.resolved_at FROM inbox_thread_state s JOIN inbox_thread_entries en ON en.thread_id=s.thread_id WHERE en.event_id=?`, askID).Scan(&mailbox, &turn, &resolvedAt); err != nil {
		t.Fatal(err)
	}
	return mailbox, turn, resolvedAt
}

func answerDisposition(t *testing.T, ws *storage.Workspace, askID string) string {
	t.Helper()
	var d string
	if err := ws.DB().QueryRow(`SELECT answer_disposition FROM human_attention_request_resolutions WHERE request_event_id=?`, askID).Scan(&d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestAnswerWithoutWakeOrPickupIsDone(t *testing.T) {
	for _, delivery := range []string{"", "batch", "none"} {
		t.Run("delivery="+delivery, func(t *testing.T) {
			s, ws, ask := dispositionFixture(t, delivery)
			id := anyStringValue(ask["id"])
			if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
				t.Fatal(err)
			}
			if d := answerDisposition(t, ws, id); d != AnswerDispositionDone {
				t.Fatalf("disposition %q", d)
			}
			if mailbox, turn, resolved := threadMailbox(t, ws, id); mailbox != "done" || turn != "none" || resolved == "" {
				t.Fatalf("thread %s/%s resolved=%q", mailbox, turn, resolved)
			}
		})
	}
}

func TestAnswerToWakeOnlineRequesterWaits(t *testing.T) {
	t.Run("standing webhook", func(t *testing.T) {
		s, ws, ask := dispositionFixture(t, "batch")
		if _, err := ws.DB().Exec(`INSERT INTO ask_subscriptions(id,actor_id,ask_id,kind,label,endpoint,created_at) VALUES('sub-standing','requester','','webhook','wake','https://example.com/wake','now')`); err != nil {
			t.Fatal(err)
		}
		id := anyStringValue(ask["id"])
		if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
			t.Fatal(err)
		}
		if d := answerDisposition(t, ws, id); d != AnswerDispositionWaiting {
			t.Fatalf("disposition %q", d)
		}
		if mailbox, turn, _ := threadMailbox(t, ws, id); mailbox != "waiting" || turn != "waiting_on_agent" {
			t.Fatalf("thread %s/%s", mailbox, turn)
		}
	})
	t.Run("fresh bridge", func(t *testing.T) {
		s, ws, ask := dispositionFixture(t, "batch")
		expires := time.Now().Add(2 * time.Minute).UTC().Format(time.RFC3339Nano)
		for _, q := range []string{
			`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('host-1','host-1','Host','u','h','[]','now')`,
			`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('host-1','requester','requester-agent','persona')`,
			`INSERT INTO host_bridge_presence(host_id,instance_id,sequence,config_revision,version,signed_at,last_seen_at,expires_at) VALUES('host-1','i',1,1,'v','now','now','` + expires + `')`,
			`INSERT INTO host_bridge_jobs(host_id,actor_id,kind,enabled,ready) VALUES('host-1','requester','wake',1,1)`,
		} {
			if _, err := ws.DB().Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		id := anyStringValue(ask["id"])
		if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
			t.Fatal(err)
		}
		if d := answerDisposition(t, ws, id); d != AnswerDispositionWaiting {
			t.Fatalf("disposition %q", d)
		}
	})
	t.Run("legacy hostless registration", func(t *testing.T) {
		s, ws, ask := dispositionFixture(t, "batch")
		expires := time.Now().Add(2 * time.Minute).UTC().Format(time.RFC3339Nano)
		if _, err := ws.DB().Exec(`UPDATE agents SET metadata_json=json_set(metadata_json,'$.wake_registration.bridge_expires_at',?) WHERE actor_id='requester'`, expires); err != nil {
			t.Fatal(err)
		}
		id := anyStringValue(ask["id"])
		if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
			t.Fatal(err)
		}
		if d := answerDisposition(t, ws, id); d != AnswerDispositionWaiting {
			t.Fatalf("disposition %q", d)
		}
	})
	t.Run("stale bridge is offline", func(t *testing.T) {
		s, ws, ask := dispositionFixture(t, "batch")
		for _, q := range []string{
			`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('host-1','host-1','Host','u','h','[]','now')`,
			`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('host-1','requester','requester-agent','persona')`,
			`INSERT INTO host_bridge_presence(host_id,instance_id,sequence,config_revision,version,signed_at,last_seen_at,expires_at) VALUES('host-1','i',1,1,'v','now','now','2000-01-01T00:00:00Z')`,
			`INSERT INTO host_bridge_jobs(host_id,actor_id,kind,enabled,ready) VALUES('host-1','requester','wake',1,1)`,
		} {
			if _, err := ws.DB().Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		id := anyStringValue(ask["id"])
		if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
			t.Fatal(err)
		}
		if d := answerDisposition(t, ws, id); d != AnswerDispositionDone {
			t.Fatalf("disposition %q", d)
		}
	})
}

func TestAwaitAnswerWaitsForPickupThenCloses(t *testing.T) {
	for _, delivery := range []string{"await", "resume"} {
		t.Run(delivery, func(t *testing.T) {
			s, ws, ask := dispositionFixture(t, delivery)
			ctx := context.Background()
			id := anyStringValue(ask["id"])
			if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
				t.Fatal(err)
			}
			if d := answerDisposition(t, ws, id); d != AnswerDispositionWaitingPickup {
				t.Fatalf("disposition %q", d)
			}
			if mailbox, turn, _ := threadMailbox(t, ws, id); mailbox != "waiting" || turn != "waiting_on_agent" {
				t.Fatalf("thread %s/%s", mailbox, turn)
			}
			sub, err := s.CreateAskSubscription(ctx, "requester", "event:"+id, AskSubscriptionInput{Kind: "await", Label: "live await"})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.RecordAskDelivery(ctx, "requester", anyStringValue(sub["id"]), "event:"+id, "pending", "", 0); err != nil {
				t.Fatal(err)
			}
			if mailbox, _, _ := threadMailbox(t, ws, id); mailbox != "waiting" {
				t.Fatalf("pending receipt closed the thread: %s", mailbox)
			}
			if err := s.RecordAskDelivery(ctx, "requester", anyStringValue(sub["id"]), "event:"+id, "delivered", "", 1); err != nil {
				t.Fatal(err)
			}
			if mailbox, turn, resolved := threadMailbox(t, ws, id); mailbox != "done" || turn != "none" || resolved == "" {
				t.Fatalf("delivered thread %s/%s resolved=%q", mailbox, turn, resolved)
			}
		})
	}
}

func TestPerAskWebhookDeliveryClosesPickupThread(t *testing.T) {
	s, ws, ask := dispositionFixture(t, "batch")
	ctx := context.Background()
	id := anyStringValue(ask["id"])
	if _, err := s.CreateAskSubscription(ctx, "requester", "event:"+id, AskSubscriptionInput{Kind: "webhook", Label: "service", URL: "https://example.com/hook"}); err != nil {
		t.Fatal(err)
	}
	if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
		t.Fatal(err)
	}
	if d := answerDisposition(t, ws, id); d != AnswerDispositionWaitingPickup {
		t.Fatalf("disposition %q", d)
	}
	client := &http.Client{Transport: askRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})}
	if err := s.deliverAskWebhooks(ctx, func(context.Context, string) bool { return true }, client); err != nil {
		t.Fatal(err)
	}
	if mailbox, _, _ := threadMailbox(t, ws, id); mailbox != "done" {
		t.Fatalf("webhook delivery left thread %s", mailbox)
	}
}

func TestNewerHumanMessageKeepsPickupThreadWaiting(t *testing.T) {
	s, ws, ask := dispositionFixture(t, "await")
	ctx := context.Background()
	id := anyStringValue(ask["id"])
	if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if _, _, err := s.ReplyInboxThread(ctx, InboxMutation{ActorID: "human", ActorDisplay: "Human", ActorIsHuman: true, RequestScope: "test", RequestKey: "late-reply", RequestHash: "h"}, id, InboxReplyInput{Body: "Actually, wait for QA first."}); err != nil {
		t.Fatal(err)
	}
	sub, err := s.CreateAskSubscription(ctx, "requester", "event:"+id, AskSubscriptionInput{Kind: "await", Label: "live await"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAskDelivery(ctx, "requester", anyStringValue(sub["id"]), "event:"+id, "delivered", "", 1); err != nil {
		t.Fatal(err)
	}
	if mailbox, turn, _ := threadMailbox(t, ws, id); mailbox != "waiting" || turn != "waiting_on_agent" {
		t.Fatalf("pickup closed a thread with a newer human message: %s/%s", mailbox, turn)
	}
}

func TestWakeOnlineThreadIgnoresDeliveryReceipt(t *testing.T) {
	s, ws, ask := dispositionFixture(t, "await")
	ctx := context.Background()
	if _, err := ws.DB().Exec(`INSERT INTO ask_subscriptions(id,actor_id,ask_id,kind,label,endpoint,created_at) VALUES('sub-standing','requester','','webhook','wake','https://example.com/wake','now')`); err != nil {
		t.Fatal(err)
	}
	id := anyStringValue(ask["id"])
	if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
		t.Fatal(err)
	}
	sub, err := s.CreateAskSubscription(ctx, "requester", "event:"+id, AskSubscriptionInput{Kind: "await", Label: "live await"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAskDelivery(ctx, "requester", anyStringValue(sub["id"]), "event:"+id, "delivered", "", 1); err != nil {
		t.Fatal(err)
	}
	if d := answerDisposition(t, ws, id); d != AnswerDispositionWaiting {
		t.Fatalf("disposition %q", d)
	}
	if mailbox, _, _ := threadMailbox(t, ws, id); mailbox != "waiting" {
		t.Fatalf("wake-online thread closed by a receipt: %s", mailbox)
	}
}

func TestDeliveryAwareKillSwitch(t *testing.T) {
	t.Setenv("ANX_INBOX_DELIVERY_AWARE", "off")
	s, ws, ask := dispositionFixture(t, "batch")
	id := anyStringValue(ask["id"])
	if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
		t.Fatal(err)
	}
	if d := answerDisposition(t, ws, id); d != "" {
		t.Fatalf("disposition %q with the kill switch off", d)
	}
	if mailbox, turn, _ := threadMailbox(t, ws, id); mailbox != "waiting" || turn != "waiting_on_agent" {
		t.Fatalf("legacy thread %s/%s", mailbox, turn)
	}
}

func TestBatchAnswerRecordsDisposition(t *testing.T) {
	s, ws, ask := dispositionFixture(t, "batch")
	id := anyStringValue(ask["id"])
	member := HumanAttentionBatchResponseMember{SourceEventID: id, InboxItemID: "event:" + id, Event: map[string]any{"type": "human_attention_responded", "thread_id": ask["thread_id"], "refs": []string{"event:" + id}, "payload": map[string]any{"outcome": "answered", "response_text": "Go", "request_event_ref": "event:" + id}}}
	if _, _, err := s.AppendHumanAttentionBatchResponse(context.Background(), "human", "batch-1", "batch-item-1", "", "", []HumanAttentionBatchResponseMember{member}); err != nil {
		t.Fatal(err)
	}
	if d := answerDisposition(t, ws, id); d != AnswerDispositionDone {
		t.Fatalf("disposition %q", d)
	}
	if mailbox, _, _ := threadMailbox(t, ws, id); mailbox != "done" {
		t.Fatalf("batch-answered thread %s", mailbox)
	}
}

func TestStandingWebhookIsNotWakeWhenWebhooksOff(t *testing.T) {
	t.Setenv(WakeWebhooksEnv, "off")
	s, ws, ask := dispositionFixture(t, "batch")
	if _, err := ws.DB().Exec(`INSERT INTO ask_subscriptions(id,actor_id,ask_id,kind,label,endpoint,created_at) VALUES('sub-standing','requester','','webhook','wake','https://example.com/wake','now')`); err != nil {
		t.Fatal(err)
	}
	id := anyStringValue(ask["id"])
	if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
		t.Fatal(err)
	}
	if d := answerDisposition(t, ws, id); d != AnswerDispositionDone {
		t.Fatalf("disposition %q with wake webhooks off", d)
	}
}
