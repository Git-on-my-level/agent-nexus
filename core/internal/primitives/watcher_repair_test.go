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

func TestWatcherRepairRoutingEligibility(t *testing.T) {
	for _, mode := range []string{"managed", "excluded", "revoked", "wrong workspace", "second", "host"} {
		t.Run(mode, func(t *testing.T) {
			s, ctx := attentionFixture(t)
			now := time.Now().UTC()
			id := watcherLoopFixture(t, s, ctx, now)
			watcherReceipt(t, s, ctx, id, now, "measured", false)
			exec := func(q string, args ...any) {
				t.Helper()
				if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
					t.Fatal(err)
				}
			}
			exec(`UPDATE agents SET metadata_json='{"principal_kind":"agent","auth_method":"managed_grant"}' WHERE actor_id='placer'`)
			want := "human"
			switch mode {
			case "host", "excluded", "revoked":
				exec(`UPDATE agents SET username='placer.mini' WHERE actor_id='placer'`)
				exec(`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('host','mini','Host','user','machine','[]','now')`)
				exec(`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('host','placer','placer-id','derived')`)
				if mode == "excluded" {
					exec(`INSERT INTO host_exclusions(host_id,name) VALUES('host','placer')`)
				} else if mode == "revoked" {
					exec(`UPDATE hosts SET revoked_at='now'`)
				} else {
					want = "placer"
				}
			case "wrong workspace":
				exec(`UPDATE agents SET metadata_json='{"wake_registration":{"actor_id":"placer","workspace_bindings":[{"workspace_id":"other","enabled":true}]}}' WHERE actor_id='placer'`)
			case "second":
				s.SetTrackingLead(func() string { return "preferred" })
				if _, err := s.AppendEvent(ctx, "preferred", map[string]any{"type": "message_posted", "refs": []string{}, "payload": map[string]any{"text": "active"}}); err != nil {
					t.Fatal(err)
				}
				want = "preferred"
			}
			watcherStep(t, s, ctx, now.Add(7*time.Minute))
			got := watcherNotices(t, s, ctx, want, false)
			if len(got) != 1 || (want == "human") != strings.Contains(got[0].Title, "No reply needed.") || watcherCount(t, s, "human_attention_requested") != 0 {
				t.Fatal(want, got)
			}
		})
	}
}

func TestWatcherRepairMissingWakeAfterMention(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	watcherReceipt(t, s, ctx, id, now, "measured", false)
	cfg := DefaultWatcherHealthConfig()
	cfg.RepeatInitial = time.Minute
	step := func(m int) {
		t.Helper()
		if err := s.MaintainLoopHealth(ctx, now.Add(time.Duration(m)*time.Minute), cfg); err != nil {
			t.Fatal(err)
		}
	}
	step(7)
	if got := watcherNotices(t, s, ctx, "placer", false); len(got) != 1 {
		t.Fatal(got)
	}
	// routeMention failed after the durable message and never queued a wake.
	step(8)
	step(9)
	if got := watcherNotices(t, s, ctx, "human", false); len(got) != 1 || !strings.Contains(got[0].Title, "No reply needed.") {
		t.Fatal(got)
	}
	step(10)
	if got := watcherNotices(t, s, ctx, "placer", false); len(got) != 2 {
		t.Fatal(got)
	}
}

func TestWatcherCurrentFYIBeforeLimit(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	if _, err := s.db.ExecContext(ctx, `UPDATE cards SET assignee='actor:human' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	watcherStep(t, s, ctx, now.Add(7*time.Minute))
	var thread string
	if err := s.db.QueryRowContext(ctx, `SELECT thread_id FROM cards WHERE id=?`, id).Scan(&thread); err != nil {
		t.Fatal(err)
	}
	for range 45 {
		if _, err := s.AppendEvent(ctx, "system", map[string]any{"type": "message_posted", "thread_id": thread, "refs": []string{"card:" + id}, "payload": map[string]any{"kind": "fyi", "source": "watcher_health", "request_key": "stale", "title": "Old", "text": "Old"}}); err != nil {
			t.Fatal(err)
		}
	}
	b := briefBuild{s: s, ctx: WithRequestAccessScope(ctx, AccessScope{ActorID: "human"}), reader: BriefReader{Kind: "human", ActorID: "human"}, now: now.Add(8 * time.Minute)}
	got, truncated, err := b.fyi()
	if err != nil || truncated || len(got) != 1 || !strings.Contains(workString(got[0]["title"]), "No reply needed.") {
		t.Fatal(got, truncated, err)
	}
	// Past the candidate cap the read stops and says so.
	for range briefFYICandidates {
		if _, err := s.AppendEvent(ctx, "system", map[string]any{"type": "message_posted", "thread_id": thread, "refs": []string{"card:" + id}, "payload": map[string]any{"kind": "fyi", "source": "watcher_health", "request_key": "stale", "title": "Old", "text": "Old"}}); err != nil {
			t.Fatal(err)
		}
	}
	if got, truncated, err = b.fyi(); err != nil || !truncated || len(got) != 0 {
		t.Fatal(got, truncated, err)
	}
}

func TestWatcherRepairQueuedWakeKeepsAgent(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	id := watcherLoopFixture(t, s, ctx, now)
	watcherReceipt(t, s, ctx, id, now, "measured", false)
	cfg := DefaultWatcherHealthConfig()
	cfg.RepeatInitial = time.Minute
	if err := s.MaintainLoopHealth(ctx, now.Add(7*time.Minute), cfg); err != nil {
		t.Fatal(err)
	}
	var thread, event string
	if err := s.db.QueryRowContext(ctx, `SELECT thread_id,id FROM events WHERE actor_id='system' AND json_extract(payload_json,'$.payload.source')='watcher_health'`).Scan(&thread, &event); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertAgentWakeup(ctx, AgentWakeup{WakeupID: "watcher-wake", TargetActorID: "placer", TargetHandle: "placer", ThreadID: thread, TriggerEventID: event, Status: AgentWakeupStatusRequested}); err != nil {
		t.Fatal(err)
	}
	// A newer wake for someone else on the thread does not hide this one.
	if _, err := s.UpsertAgentWakeup(ctx, AgentWakeup{WakeupID: "other-wake", TargetActorID: "preferred", TargetHandle: "preferred", ThreadID: thread, TriggerEventID: "other", Status: AgentWakeupStatusRequested, CreatedAt: now.Add(time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if err := s.MaintainLoopHealth(ctx, now.Add(8*time.Minute), cfg); err != nil {
		t.Fatal(err)
	}
	if got := watcherNotices(t, s, ctx, "placer", false); len(got) != 2 {
		t.Fatal(got)
	}
}
