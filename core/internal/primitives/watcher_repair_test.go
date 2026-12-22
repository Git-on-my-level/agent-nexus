package primitives

import (
	"strings"
	"testing"
	"time"
)

func TestWatcherRepairOrderAndEscalation(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	watcherReceipt(t, s, ctx, id, now, "measured", false)
	if _, err := s.db.ExecContext(ctx, `UPDATE cards SET assignee='actor:preferred',title='@other run this' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendEvent(ctx, "preferred", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": "active"}}); err != nil {
		t.Fatal(err)
	}
	for _, minute := range []int{4, 5, 6, 7, 8} {
		watcherStep(t, s, ctx, now.Add(time.Duration(minute)*time.Minute))
	}
	for _, actor := range []string{"preferred", "placer"} {
		got := watcherNotices(t, s, ctx, actor, false)
		if len(got) != 1 || got[0].Title != "@"+actor+" "+missingReceiptReason+" "+repairInstructions {
			t.Fatal(actor, got)
		}
	}
	var recipient string
	if err := s.db.QueryRowContext(ctx, `SELECT recipient FROM watcher_health WHERE card_id=?`, id).Scan(&recipient); err != nil || recipient != "placer" {
		t.Fatal(recipient, err)
	}
	if watcherCount(t, s, "human_attention_requested") != 0 {
		t.Fatal("recovery ask")
	}
}

func TestWatcherRepairFallbacks(t *testing.T) {
	for _, role := range []string{"reporter", "parent", "lead"} {
		t.Run(role, func(t *testing.T) {
			s, ctx := attentionFixture(t)
			now := time.Now().UTC()
			id := watcherLoopFixture(t, s, ctx, now)
			if _, err := s.db.ExecContext(ctx, `UPDATE cards SET assignee='actor:human' WHERE id=?`, id); err != nil {
				t.Fatal(err)
			}
			s.SetTrackingLead(func() string { return "preferred" })
			if _, err := s.AppendEvent(ctx, "preferred", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": "active"}}); err != nil {
				t.Fatal(err)
			}
			want := "placer"
			switch role {
			case "reporter":
				watcherReceipt(t, s, ctx, id, now, "measured", false)
			case "parent":
				parent, err := s.CreateWork(ctx, "placer", "", map[string]any{"title": "Parent", "assignee": "actor:placer"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err = s.db.ExecContext(ctx, `UPDATE cards SET parent_card_id=? WHERE id=?`, parent["id"], id); err != nil {
					t.Fatal(err)
				}
			case "lead":
				want = "preferred"
			}
			watcherStep(t, s, ctx, now.Add(7*time.Minute))
			if got := watcherNotices(t, s, ctx, want, false); len(got) != 1 || !strings.HasPrefix(got[0].Title, "@"+want+" ") {
				t.Fatal(want, got)
			}
		})
	}
}

func TestWatcherWithdrawsLegacyRecovery(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	var thread string
	if err := s.db.QueryRowContext(ctx, `SELECT thread_id FROM cards WHERE id=?`, id).Scan(&thread); err != nil {
		t.Fatal(err)
	}
	ask, err := s.AppendEvent(ctx, "system", map[string]any{"type": "human_attention_requested", "thread_id": thread, "refs": []string{"card:" + id, "thread:" + thread}, "summary": "Legacy recovery", "payload": map[string]any{"kind": "ask", "title": "Legacy recovery", "subject_ref": "card:" + id, "recipient_actor_id": "human", "requester_actor_id": "system", "watcher_health_kind": "recover", "response_proposals": []string{"Retire", "Snooze"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `INSERT INTO watcher_health(alarm_key,card_id,recipient,ask_id,level) VALUES(?,?,'human',?,'decide')`, "loop:"+id, id, ask["id"]); err != nil {
		t.Fatal(err)
	}
	watcherStep(t, s, ctx, now.Add(2*time.Hour))
	watcherStep(t, s, ctx, now.Add(2*time.Hour))
	if watcherCount(t, s, "human_attention_withdrawn") != 1 || watcherCount(t, s, "human_attention_requested") != 1 || len(watcherNotices(t, s, ctx, "human", true)) != 0 {
		t.Fatal("legacy recovery still open or replaced")
	}
}
