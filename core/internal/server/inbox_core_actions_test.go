package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/askpolicy"
	"agent-nexus-core/internal/askpresentation"
	"agent-nexus-core/internal/primitives"
)

// Run the baseline on the actual producer projection without the normal
// system-requester exemption.
func checkCoreProposal(t *testing.T, p map[string]any) {
	t.Helper()
	options := p["options"].([]any)
	// Core presents its own choices without recommending one, and is exempt.
	rules := askpolicy.Default()
	rules.Ask.Require = []string{"situation", "options"}
	result := asklint.Lint(rules, asklint.Ask{Title: anyString(p["title"]), Situation: anyString(p["situation"]), ReaderText: anyString(p["situation"]), OptionCount: len(options)}, asklint.Facts{}, asklint.Options{Now: time.Now()})
	if result.Mode == askpolicy.Off || len(result.Findings) != 0 {
		t.Fatal(result)
	}
	for _, raw := range options {
		opt := raw.(map[string]any)
		if anyString(opt["label"]) == "" || anyString(opt["action"]) == "" || anyString(opt["outcome"]) == "" || opt["recommended"] == nil {
			t.Fatal(opt)
		}
	}
}
func TestInboxCoreAccessOptions(t *testing.T) {
	env, human := accessTestEnv(t)
	for index, want := range []string{"approved", "denied"} {
		agent := seedAccessTestAgent(t, env, "choice."+want)
		status, p := hostHTTP(t, "POST", env.server.URL+"/auth/access-requests", agent.AccessToken, map[string]any{"grant": "auth-admin", "reason": "Register a build host"})
		hostStatus(t, status, 200, p)
		request := p["request"].(map[string]any)
		path := env.server.URL + "/inbox/threads/" + strings.TrimPrefix(anyString(request["request_event_ref"]), "event:")
		status, p = hostHTTP(t, "GET", path, human, nil)
		hostStatus(t, status, 200, p)
		proposal := p["entries"].([]any)[0].(map[string]any)
		checkCoreProposal(t, proposal)
		option := proposal["options"].([]any)[index].(map[string]any)
		if proposal["execution_mode"] != "core_action" || proposal["decide_by"] != request["expires_at"] || option["outcome"] != want {
			t.Fatal(proposal)
		}
		if index == 1 {
			status, p = hostHTTP(t, "POST", path+"/decide", human, map[string]any{"proposal_index": 1, "outcome": "approved"})
			hostStatus(t, status, 400, p)
		}
		// Shipped Inbox UI sends generic outcome="answered" with proposal_index and label.
		status, p = hostHTTP(t, "POST", path+"/decide", human, map[string]any{
			"proposal_index": index,
			"outcome":        "answered",
			"response_text":  option["label"],
		})
		hostStatus(t, status, 200, p)
		if inboxDetailThread(t, p)["mailbox"] != "done" || anyString(p["resolved_at"]) == "" {
			t.Fatal(p)
		}
		// Access Core decisions preserve the requester wake (matching /auth/access-requests/{id}/approve|deny).
		var wakeCount int
		if err := env.workspace.DB().QueryRow("SELECT count(*) FROM human_attention_answer_wake_batches WHERE target_actor_id=?", agent.ActorID).Scan(&wakeCount); err != nil || wakeCount != 1 {
			t.Fatalf("expected 1 requester wake batch for %s, got %d (err %v)", agent.ActorID, wakeCount, err)
		}
		status, p = hostHTTP(t, "GET", env.server.URL+"/auth/admins", agent.AccessToken, nil)
		if index == 0 {
			hostStatus(t, status, 200, p)
		} else {
			hostStatus(t, status, 403, p)
		}
		var got string
		if err := env.workspace.DB().QueryRow("SELECT status FROM access_requests WHERE id=?", request["id"]).Scan(&got); err != nil || got != want {
			t.Fatalf("status %q err %v", got, err)
		}
	}
}

func TestInboxCoreWatcherOptions(t *testing.T) {
	for _, action := range []string{"retire_loop", "snooze_loop", "handoff_loop", "resolve"} {
		t.Run(action, func(t *testing.T) {
			f := newRespondManyFixture(t, "loop", authIntegrationOptions{})
			env := f.env
			ctx := context.Background()
			store := env.primitiveStore.(*primitives.Store)
			agent := seedNotificationTestAgent(t, env, "loop.successor")
			card, err := store.CreateWork(ctx, f.human.ActorID, "", map[string]any{"title": "Check queue health", "assignee": "actor:" + f.human.ActorID, "cadence": map[string]any{"every_seconds": 60, "stop_rule": "Stop on failed receipt"}})
			if err != nil {
				t.Fatal(err)
			}
			ref := "card:" + anyString(card["id"])
			now := time.Now().UTC()
			_, err = store.AppendEvent(ctx, agent.ActorID, map[string]any{"type": "run_recorded", "summary": "Run failed", "refs": []string{ref}, "payload": map[string]any{"run_id": "check", "outcome": "infra_error", "stop_rule_triggered": true}})
			if err != nil {
				t.Fatal(err)
			}
			tick := func(at time.Time) {
				t.Helper()
				if err := store.MaintainLoopHealth(ctx, at, primitives.DefaultWatcherHealthConfig()); err != nil {
					t.Fatal(err)
				}
			}
			tick(now.Add(10 * time.Minute))
			db := env.workspace.DB()
			var ask string
			if err = db.QueryRow("SELECT ask_id FROM watcher_health WHERE card_id=?", card["id"]).Scan(&ask); err != nil || ask == "" {
				t.Fatalf("missing watcher ask: %v", err)
			}
			path := env.server.URL + "/inbox/threads/" + ask
			status, p := hostHTTP(t, "GET", path, f.human.AccessToken, nil)
			hostStatus(t, status, 200, p)
			proposal := p["entries"].([]any)[0].(map[string]any)
			if proposal["execution_mode"] != "core_action" || len(proposal["options"].([]any)) != 3 || proposal["recommendation"].(map[string]any)["why"] == "" {
				t.Fatal(proposal)
			}
			checkCoreProposal(t, proposal)
			facts := proposal["loop_facts"].([]any)[0].(map[string]any)
			if facts["card_ref"] != ref || facts["stop_rule"] == "" || facts["last_run_age"] == "" || facts["assignee"] == nil {
				t.Fatal(facts)
			}
			if facts["last_run_at"] == nil || facts["last_runner"] == nil {
				t.Fatal(facts)
			}
			owner := inboxDetailThread(t, p)["owner_agent"].(map[string]any)
			if owner["actor_kind"] != "system" || owner["lifecycle"] != "active" {
				t.Fatal(owner)
			}
			body := map[string]any{"action": action}
			verb := "decide"
			if action == "retire_loop" {
				// Shipped Inbox UI posts proposal_index with generic outcome="answered".
				body = map[string]any{"proposal_index": 0, "outcome": "answered"}
			}
			if action == "resolve" {
				verb = "resolve"
				body = map[string]any{"reason": "Inspection complete"}
			}
			if action == "handoff_loop" {
				status, p = hostHTTP(t, "POST", path+"/decide", f.human.AccessToken, body)
				hostStatus(t, status, 400, p)
				body["handoff_actor_id"] = agent.ActorID
				// A default To: recipient alongside an explicit handoff_actor_id must not conflict.
				body["to_actor_id"] = "actor:" + f.human.ActorID
			}
			status, p = hostHTTP(t, "POST", path+"/"+verb, f.human.AccessToken, body)
			hostStatus(t, status, 200, p)
			if inboxDetailThread(t, p)["mailbox"] != "done" || anyString(p["resolved_at"]) == "" || inboxDetailThread(t, p)["has_open_proposal"] != false {
				t.Fatal(p)
			}
			var next, copy string
			if err = db.QueryRow(`SELECT COALESCE(json_extract(metadata_json,'$.next_actor'),''),COALESCE(json_extract(metadata_json,'$.next_action'),'') FROM work_metadata WHERE card_id=?`, card["id"]).Scan(&next, &copy); err != nil || next == "system" || copy != "" {
				t.Fatalf("next %q %q: %v", next, copy, err)
			}
			switch action {
			case "handoff_loop":
				var assigned string
				var n int
				if err = db.QueryRow("SELECT assignee FROM cards WHERE id=?", card["id"]).Scan(&assigned); err != nil || assigned != "actor:"+agent.ActorID {
					t.Fatal(assigned, err)
				}
				if err = db.QueryRow("SELECT count(*) FROM human_attention_answer_wake_batches WHERE target_actor_id=?", agent.ActorID).Scan(&n); err != nil || n != 1 {
					t.Fatal(n, err)
				}
			case "resolve":
				withdrawn := p["entries"].([]any)[0].(map[string]any)
				if withdrawn["status"] != "withdrawn" || withdrawn["meta"].(map[string]any)["reason"] != "Inspection complete" {
					t.Fatal(withdrawn)
				}
				var resolution string
				if err = db.QueryRow("SELECT resolution_type FROM human_attention_request_resolutions WHERE request_event_id=?", ask).Scan(&resolution); err != nil || resolution != "withdrawn" {
					t.Fatal(resolution, err)
				}
			default:
				tick(now.Add(6 * 24 * time.Hour))
				count := func() int {
					var n int
					if err := db.QueryRow("SELECT count(*) FROM events WHERE type='human_attention_requested'").Scan(&n); err != nil {
						t.Fatal(err)
					}
					return n
				}
				if count() != 1 {
					t.Fatal("reopened before day 7")
				}
				tick(now.Add(8 * 24 * time.Hour))
				if (count() > 1) != (action == "snooze_loop") {
					t.Fatal("incorrect watcher state after day 7", count())
				}
			}
		})
	}
}

// A client can answer an old grouped ask before the first upgraded sweep.
func TestLegacyGroupedWatcherDecisionRollsBackTogether(t *testing.T) {
	f := newRespondManyFixture(t, "group", authIntegrationOptions{})
	ctx := context.Background()
	db := f.env.workspace.DB()
	store := f.env.primitiveStore.(*primitives.Store)
	var members []map[string]any
	var refs []string
	for _, name := range []string{"First loop", "Second loop"} {
		card, err := store.CreateWork(ctx, f.human.ActorID, "", map[string]any{"title": name, "assignee": "actor:" + f.human.ActorID, "cadence": map[string]any{"every_seconds": 60}})
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, map[string]any{"card_id": card["id"], "thread_id": card["thread_id"]})
		refs = append(refs, "card:"+anyString(card["id"]), "thread:"+anyString(card["thread_id"]))
	}
	options := askpresentation.WatcherOptions()
	event, err := store.AppendEvent(ctx, "system", map[string]any{
		"type": "human_attention_requested", "thread_id": members[0]["thread_id"], "summary": "Legacy recovery", "refs": refs,
		"payload": map[string]any{"kind": "ask", "title": "Legacy recovery", "subject_ref": refs[0],
			"requester_actor_id": "system", "recipient_actor_id": f.human.ActorID, "response_proposals": askpresentation.Labels(options),
			"options": options, "execution_mode": "core_action", "watcher_health_kind": "recover", "watcher_recovery_members": members},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if _, err = db.Exec(`INSERT INTO watcher_health(alarm_key,card_id,recipient,ask_id,level) VALUES(?,?,?,?,'decide')`, "loop:"+anyString(m["card_id"]), m["card_id"], f.human.ActorID, event["id"]); err != nil {
			t.Fatal(err)
		}
	}
	var ask, item string
	if err := db.QueryRow(`SELECT s.open_proposal_event_id,s.open_inbox_item_id FROM inbox_thread_state s JOIN events e ON e.id=s.open_proposal_event_id WHERE json_array_length(e.payload_json,'$.payload.watcher_recovery_members')=2`).Scan(&ask, &item); err != nil {
		t.Fatal(err)
	}
	// Invalidate one membership between viewing the proposal and answering it.
	var stale string
	if err := db.QueryRow("SELECT max(card_id) FROM watcher_health WHERE ask_id=?", ask).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE watcher_health SET ask_id='' WHERE card_id=?", stale); err != nil {
		t.Fatal(err)
	}
	path := f.env.server.URL + "/inbox/" + item + "/respond"
	body := map[string]any{"action": "retire_loop", "idempotency_key": "group-retire"}
	status, result := hostHTTP(t, "POST", path, f.human.AccessToken, body)
	hostStatus(t, status, 409, result)
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM work_metadata WHERE json_type(metadata_json,'$.cadence')='object'`).Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	if _, err := db.Exec("UPDATE watcher_health SET ask_id=? WHERE card_id=?", ask, stale); err != nil {
		t.Fatal(err)
	}
	status, result = hostHTTP(t, "POST", path, f.human.AccessToken, body)
	hostStatus(t, status, 201, result)
	if err := db.QueryRow(`SELECT count(*) FROM work_metadata WHERE json_type(metadata_json,'$.cadence')='object'`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	status, result = hostHTTP(t, "POST", path, f.human.AccessToken, body)
	hostStatus(t, status, 201, result)
}

func TestInboxOwnerLifecycle(t *testing.T) {
	f := newRespondManyFixture(t, "lifecycle", authIntegrationOptions{})
	id := f.fileAsk("Choose follow-up", nil)
	db := f.env.workspace.DB()
	var ask, owner string
	if err := db.QueryRow("SELECT open_proposal_event_id,owner_agent_actor_id FROM inbox_thread_state WHERE open_inbox_item_id=?", id).Scan(&ask, &owner); err != nil {
		t.Fatal(err)
	}
	path := f.env.server.URL + "/inbox/threads/" + ask
	for _, state := range []string{"active", "archived", "revoked"} {
		switch state {
		case "archived":
			if _, err := db.Exec("UPDATE host_agents SET archived_at='2026-01-01' WHERE agent_id=(SELECT id FROM agents WHERE actor_id=?)", owner); err != nil {
				t.Fatal(err)
			}
		case "revoked":
			if _, err := db.Exec("UPDATE agents SET revoked_at='2026-01-02' WHERE actor_id=?", owner); err != nil {
				t.Fatal(err)
			}
		}
		status, p := hostHTTP(t, "GET", path, f.human.AccessToken, nil)
		hostStatus(t, status, 200, p)
		agent := inboxDetailThread(t, p)["owner_agent"].(map[string]any)
		if agent["actor_kind"] != "agent" || agent["lifecycle"] != state {
			t.Fatalf("want %s: %v", state, agent)
		}
	}
}
