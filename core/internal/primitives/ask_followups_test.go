package primitives

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func humanFollowup(t *testing.T, s *Store, askID, key, text string) {
	t.Helper()
	time.Sleep(2 * time.Millisecond)
	if _, _, err := s.ReplyInboxThread(context.Background(), InboxMutation{ActorID: "human", ActorDisplay: "Human", ActorIsHuman: true, RequestScope: "test", RequestKey: key, RequestHash: key}, askID, InboxReplyInput{Body: text}); err != nil {
		t.Fatal(err)
	}
}

func TestOpenAskOutcomeCarriesHumanFollowups(t *testing.T) {
	s, ws, ask := dispositionFixture(t, "await")
	ctx := context.Background()
	id := anyStringValue(ask["id"])
	if _, err := ws.DB().Exec(`INSERT INTO actors(id,display_name,created_at) VALUES('human','Dana','now')`); err != nil {
		t.Fatal(err)
	}
	out, err := s.AskOutcome(ctx, "event:"+id)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["human_replies"]; ok || out["latest_human_reply"] != nil {
		t.Fatalf("no follow-ups yet: %#v", out)
	}
	// The requester's own message is never a follow-up.
	time.Sleep(2 * time.Millisecond)
	if _, _, err := s.ReplyInboxThread(ctx, InboxMutation{ActorID: "requester", ActorDisplay: "Requester", RequestScope: "test", RequestKey: "own", RequestHash: "own"}, id, InboxReplyInput{Body: "Still need this.", Disposition: "ask"}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 7; i++ {
		humanFollowup(t, s, id, fmt.Sprintf("r%d", i), fmt.Sprintf("Reply %d", i))
	}
	out, err = s.AskOutcome(ctx, "event:"+id)
	if err != nil {
		t.Fatal(err)
	}
	replies, _ := out["human_replies"].([]map[string]any)
	if len(replies) != AskFollowupLimit || replies[0]["text"] != "Reply 3" || replies[4]["text"] != "Reply 7" {
		t.Fatalf("replies %#v", replies)
	}
	latest := asMapValue(out["latest_human_reply"])
	if latest["text"] != "Reply 7" || latest["actor_id"] != "human" || latest["actor_display"] != "Dana" || latest["event_id"] == "" || latest["at"] == "" {
		t.Fatalf("latest %#v", latest)
	}
	if out["inbox_thread_ref"] != "thread:"+id {
		t.Fatalf("thread ref %#v", out["inbox_thread_ref"])
	}

	page, err := s.ListHumanAttentionInboxAsksPage(ctx, "requester", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	var found map[string]any
	for _, item := range page.Items {
		if item["ask_id"] == "event:"+id {
			found = item
		}
	}
	if found == nil || asMapValue(found["latest_human_reply"])["text"] != "Reply 7" || len(found["human_replies"].([]map[string]any)) != AskFollowupLimit {
		t.Fatalf("inbox page item %#v", found)
	}

	brief, err := s.Brief(ctx, BriefReader{ActorID: "requester", Kind: "agent"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var mine map[string]any
	for _, item := range brief["your_asks"].([]map[string]any) {
		if item["event_ref"] == "event:"+id {
			mine = item
		}
	}
	if mine == nil || asMapValue(mine["latest_human_reply"])["text"] != "Reply 7" || mine["human_replies_count"] != 7 {
		t.Fatalf("brief your_asks %#v", mine)
	}

	// Answered asks no longer carry follow-ups.
	if _, err := answerDeliveryFixture(s, ask, "answered"); err != nil {
		t.Fatal(err)
	}
	out, err = s.AskOutcome(ctx, "event:"+id)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["human_replies"]; ok {
		t.Fatalf("answered ask kept follow-ups: %#v", out)
	}
}

func TestAskFollowupsRespectAccessScope(t *testing.T) {
	s, ws, ask := dispositionFixture(t, "await")
	ctx := context.Background()
	id := anyStringValue(ask["id"])
	humanFollowup(t, s, id, "public", "Visible reply")
	// A reply citing a thread private to the human stays private to them.
	if _, err := ws.DB().Exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES('human-private','human-private','now','human','{"pm_actor_id":"human"}')`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	private, err := s.AppendEvent(ctx, "human", map[string]any{"type": "message_posted", "thread_id": ask["thread_id"], "refs": []string{"thread:human-private"}, "summary": "private", "payload": map[string]any{"text": "Private reply", "inbox_thread_id": id}, "provenance": map[string]any{"sources": []string{"inferred"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.DB().Exec(`INSERT INTO inbox_thread_entries(event_id,thread_id,ts,kind) VALUES(?,?,?,'message')`, private["id"], id, private["ts"]); err != nil {
		t.Fatal(err)
	}
	requester := WithAccessScope(ctx, AccessScope{ActorID: "requester"})
	out, err := s.AskOutcome(requester, "event:"+id)
	if err != nil {
		t.Fatal(err)
	}
	replies, _ := out["human_replies"].([]map[string]any)
	if len(replies) != 1 || replies[0]["text"] != "Visible reply" {
		t.Fatalf("requester saw %#v", replies)
	}
	owner := WithAccessScope(ctx, AccessScope{ActorID: "human"})
	out, err = s.AskOutcome(owner, "event:"+id)
	if err != nil {
		t.Fatal(err)
	}
	if replies, _ := out["human_replies"].([]map[string]any); len(replies) != 2 || replies[1]["text"] != "Private reply" {
		t.Fatalf("owner saw %#v", replies)
	}
}
