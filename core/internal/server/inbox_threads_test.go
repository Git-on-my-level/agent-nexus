package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func inboxThreadList(t *testing.T, f respondManyFixture, token, mailbox string) map[string]any {
	t.Helper()
	status, p := hostHTTP(t, "GET", f.env.server.URL+"/inbox/threads?mailbox="+url.QueryEscape(mailbox), token, nil)
	hostStatus(t, status, 200, p)
	return p
}

func inboxThreadIDs(p map[string]any) []string {
	var out []string
	threads, _ := p["threads"].([]any)
	for _, raw := range threads {
		thread, _ := raw.(map[string]any)
		out = append(out, anyString(thread["thread_id"]))
	}
	return out
}

func inboxDetailThread(t *testing.T, p map[string]any) map[string]any {
	t.Helper()
	thread, ok := p["thread"].(map[string]any)
	if !ok {
		t.Fatalf("missing thread: %#v", p)
	}
	return thread
}

func inboxContains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func inboxAskEventID(t *testing.T, f respondManyFixture, inboxItemID string) string {
	t.Helper()
	var id string
	if err := f.env.workspace.DB().QueryRowContext(context.Background(), `SELECT ask_id FROM brief_asks WHERE inbox_item_id=?`, inboxItemID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestInboxAgentReplyDisposition(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "reply-disposition", authIntegrationOptions{})
	id := inboxAskEventID(t, f, f.fileAsk("Ship?", nil))
	path := f.env.server.URL + "/inbox/threads/" + id + "/reply"
	for _, bad := range []map[string]any{
		{"body": "Progress"},
		{"body": "Progress", "resolve": true},
		{"body": "Progress", "disposition": "later"},
	} {
		status, result := hostHTTP(t, "POST", path, f.requester, bad)
		hostStatus(t, status, 400, result)
	}
	status, result := hostHTTP(t, "POST", path, f.human.AccessToken, map[string]any{"body": "OK", "disposition": "update"})
	hostStatus(t, status, 400, result)

	// Identical prose must never determine the turn. A rejected request or a
	// replay must not append a message.
	body := map[string]any{"body": "Ready?", "disposition": "update", "request_key": "progress"}
	for i := 0; i < 2; i++ {
		status, detail := hostHTTP(t, "POST", path, f.requester, body)
		hostStatus(t, status, 200, detail)
		th := inboxDetailThread(t, detail)
		if th["mailbox"] != "waiting" || th["turn"] != "waiting_on_agent" || th["unread"] != false || th["last_preview"] != "Ready?" || len(detail["entries"].([]any)) != 2 {
			t.Fatalf("update: %#v", detail)
		}
	}
	if !inboxContains(inboxThreadIDs(inboxThreadList(t, f, f.human.AccessToken, "waiting")), id) {
		t.Fatal("human cannot see update in Waiting")
	}
	body["disposition"] = "ask"
	status, result = hostHTTP(t, "POST", path, f.requester, body)
	hostStatus(t, status, 409, result)
	body["request_key"] = "question"
	status, result = hostHTTP(t, "POST", path, f.requester, body)
	hostStatus(t, status, 200, result)
	if th := inboxDetailThread(t, result); th["mailbox"] != "inbox" || th["turn"] != "needs_human" || th["unread"] != true {
		t.Fatalf("ask: %#v", th)
	}
	body["disposition"], body["request_key"] = "resolve", "complete"
	status, result = hostHTTP(t, "POST", path, f.requester, body)
	hostStatus(t, status, 200, result)
	th := inboxDetailThread(t, result)
	entries := result["entries"].([]any)
	if th["mailbox"] != "done" || th["turn"] != "none" || th["unread"] != true || entries[len(entries)-2].(map[string]any)["settled"] != true || entries[len(entries)-1].(map[string]any)["subtype"] != "resolved" {
		t.Fatalf("resolve: %#v", result)
	}
}

func TestInboxThreadsAskDecideReplyResolveLifecycle(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "threads", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	// An await ask keeps its answered thread waiting for pickup, so the
	// lifecycle below can continue with the agent on the same thread.
	item := f.fileAsk("Ship the migration?", map[string]any{"delivery": "await"})
	threadID := inboxAskEventID(t, f, item)

	list := inboxThreadList(t, f, human, "inbox")
	if !inboxContains(inboxThreadIDs(list), threadID) {
		t.Fatalf("ask thread missing from inbox: %#v", list)
	}
	counts, _ := list["counts"].(map[string]any)
	if counts["inbox"].(float64) < 1 {
		t.Fatalf("counts: %#v", counts)
	}

	status, detail := hostHTTP(t, "GET", base+"/inbox/threads/thread:"+threadID, human, nil)
	hostStatus(t, status, 200, detail)
	// Legacy inbox item id and ask event id also resolve cleanly (for /decide/{id} redirects).
	status, byItem := hostHTTP(t, "GET", base+"/inbox/threads/"+url.PathEscape(item), human, nil)
	hostStatus(t, status, 200, byItem)
	if inboxDetailThread(t, byItem)["thread_id"] != threadID {
		t.Fatalf("legacy item lookup resolved wrong thread: %#v", byItem)
	}
	status, byEvent := hostHTTP(t, "GET", base+"/inbox/threads/event:"+threadID, human, nil)
	hostStatus(t, status, 200, byEvent)
	if inboxDetailThread(t, byEvent)["thread_id"] != threadID {
		t.Fatalf("event lookup resolved wrong thread: %#v", byEvent)
	}
	// Text search (?q=) filters threads cleanly by subject/preview.
	status, searched := hostHTTP(t, "GET", base+"/inbox/threads?mailbox=inbox&q=migration", human, nil)
	hostStatus(t, status, 200, searched)
	if !inboxContains(inboxThreadIDs(searched), threadID) {
		t.Fatalf("search ?q=migration missed thread: %#v", searched)
	}
	status, emptySearch := hostHTTP(t, "GET", base+"/inbox/threads?mailbox=inbox&q=nonexistent-needle", human, nil)
	hostStatus(t, status, 200, emptySearch)
	if len(inboxThreadIDs(emptySearch)) != 0 {
		t.Fatalf("search ?q=nonexistent-needle should be empty: %#v", emptySearch)
	}
	thread := inboxDetailThread(t, detail)
	if thread["has_open_proposal"] != true || thread["open_inbox_item_id"] != item || thread["mailbox"] != "inbox" {
		t.Fatalf("thread: %#v", thread)
	}
	entries, _ := detail["entries"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["kind"] != "proposal" {
		t.Fatalf("entries: %#v", entries)
	}

	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/decide", human, map[string]any{"proposal_index": 0, "note": "Go ahead.", "request_key": "decide-1"})
	hostStatus(t, status, 200, detail)
	thread = inboxDetailThread(t, detail)
	if thread["mailbox"] != "waiting" || thread["turn"] != "waiting_on_agent" || thread["has_open_proposal"] != false {
		t.Fatalf("decide must move to waiting without resolving: %#v", thread)
	}
	entries, _ = detail["entries"].([]any)
	last := entries[len(entries)-1].(map[string]any)
	if last["kind"] != "decision" || last["chosen_text"] != "Yes\n\nGo ahead." || last["proposal_event_id"] != threadID {
		t.Fatalf("decision entry: %#v", last)
	}
	// The same request_key replays through the respond rules.
	status, replay := hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/decide", human, map[string]any{"inbox_item_id": item, "proposal_index": 0, "note": "Go ahead.", "request_key": "decide-1"})
	hostStatus(t, status, 200, replay)

	// The agent answers back: the thread needs the human again.
	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/reply", f.requester, map[string]any{"body": "Migration shipped.", "disposition": "ask", "request_key": "agent-reply-1"})
	hostStatus(t, status, 200, detail)
	thread = inboxDetailThread(t, detail)
	if thread["mailbox"] != "inbox" || thread["turn"] != "needs_human" || thread["unread"] != true || thread["last_preview"] != "Migration shipped." {
		t.Fatalf("agent reply: %#v", thread)
	}

	// A human reply wakes the owner agent and waits.
	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/reply", human, map[string]any{"body": "Please also post the run link.", "request_key": "human-reply-1"})
	hostStatus(t, status, 200, detail)
	if th := inboxDetailThread(t, detail); th["mailbox"] != "waiting" || th["turn"] != "waiting_on_agent" || th["unread"] != false {
		t.Fatalf("human reply: %#v", detail)
	}
	_ = f.env.primitiveStore.(*primitives.Store)
	var wakes int
	if err := f.env.workspace.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM agent_wakeups WHERE trigger_text LIKE '%anx reply thread:'||?||'%'`, threadID).Scan(&wakes); err != nil || wakes != 1 {
		t.Fatalf("wakes=%d err=%v", wakes, err)
	}
	// A browser may still have the pre-upgrade request in its durable outbox.
	// Verify the persisted fingerprint against that exact receipt format.
	oldBody := `{"body":"Please also post the run link.","to_actor_id":"","mention_actor_ids":null,"notify_mode":"","resolve":false,"request_key":"human-reply-1"}`
	oldHash := fmt.Sprintf("%x", sha256.Sum256([]byte(`{"body":`+oldBody+`,"op":"reply","thread_id":"`+threadID+`"}`)))
	var storedHash string
	if err := f.env.workspace.DB().QueryRowContext(context.Background(), `SELECT request_hash FROM idempotency_replays WHERE scope='inbox.threads.reply' AND request_key='human-reply-1'`).Scan(&storedHash); err != nil || storedHash != oldHash {
		t.Fatalf("human reply fingerprint %q, want %q: %v", storedHash, oldHash, err)
	}
	// Replaying the human reply adds no second message or wake.
	status, _ = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/reply", human, map[string]any{"body": "Please also post the run link.", "resolve": false, "request_key": "human-reply-1"})
	hostStatus(t, status, 200, nil)
	status, conflict := hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/reply", human, map[string]any{"body": "Different", "request_key": "human-reply-1"})
	hostStatus(t, status, 409, conflict)

	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/resolve", f.requester, map[string]any{"reason": "done", "request_key": "resolve-1"})
	hostStatus(t, status, 200, detail)
	thread = inboxDetailThread(t, detail)
	if thread["mailbox"] != "done" || detail["resolved_at"] == "" {
		t.Fatalf("resolve: %#v", detail)
	}
	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/reopen", human, map[string]any{})
	hostStatus(t, status, 200, detail)
	if inboxDetailThread(t, detail)["mailbox"] != "inbox" {
		t.Fatalf("reopen: %#v", detail)
	}
	until := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/snooze", human, map[string]any{"until": until})
	hostStatus(t, status, 200, detail)
	if th := inboxDetailThread(t, detail); th["mailbox"] != "snoozed" || th["snoozed_until"] != until {
		t.Fatalf("snooze: %#v", th)
	}
	// An expired snooze returns to the inbox on the next list read.
	if _, err := f.env.workspace.DB().ExecContext(context.Background(), `UPDATE inbox_thread_state SET snoozed_until='2000-01-01T00:00:00Z' WHERE thread_id=?`, threadID); err != nil {
		t.Fatal(err)
	}
	if !inboxContains(inboxThreadIDs(inboxThreadList(t, f, human, "inbox")), threadID) {
		t.Fatal("expired snooze did not return to the inbox")
	}
	status, read := hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/read", human, map[string]any{"unread": false})
	hostStatus(t, status, 200, read)
	if read["unread"] != false {
		t.Fatalf("read: %#v", read)
	}

	status, detail = hostHTTP(t, "POST", base+"/inbox/threads/"+threadID+"/fork", human, map[string]any{"subject": "Follow-up: rollback plan", "body": "Write the rollback plan.", "request_key": "fork-1"})
	hostStatus(t, status, 201, detail)
	child := inboxDetailThread(t, detail)
	spawned, _ := child["spawned_from"].(map[string]any)
	if spawned["thread_id"] != threadID || child["mailbox"] != "waiting" {
		t.Fatalf("fork child: %#v", child)
	}
	status, parent := hostHTTP(t, "GET", base+"/inbox/threads/"+threadID, human, nil)
	hostStatus(t, status, 200, parent)
	children, _ := parent["child_threads"].([]any)
	if len(children) != 1 {
		t.Fatalf("children: %#v", parent["child_threads"])
	}
}

func TestInboxThreadsComposeSettingsAndAskContinuation(t *testing.T) {
	requireIntegrationTest(t)
	f := newRespondManyFixture(t, "compose", authIntegrationOptions{})
	base, human := f.env.server.URL, f.human.AccessToken
	status, p := hostHTTP(t, "POST", base+"/inbox/threads", human, map[string]any{"subject": "Hi", "body": "Hello"})
	hostStatus(t, status, 400, p)

	store := f.env.primitiveStore.(*primitives.Store)
	var agentActor string
	if err := f.env.workspace.DB().QueryRowContext(context.Background(), `SELECT requester FROM brief_asks LIMIT 1`).Scan(&agentActor); err != nil {
		f.fileAsk("Seed?", nil)
		if err := f.env.workspace.DB().QueryRowContext(context.Background(), `SELECT requester FROM brief_asks LIMIT 1`).Scan(&agentActor); err != nil {
			t.Fatal(err)
		}
	}
	status, settings := hostHTTP(t, "PUT", base+"/inbox/settings", human, map[string]any{"default_recipient_actor_id": agentActor})
	hostStatus(t, status, 200, settings)
	if settings["default_recipient_actor_id"] != agentActor {
		t.Fatalf("settings: %#v", settings)
	}
	status, p = hostHTTP(t, "PUT", base+"/inbox/settings", f.requester, map[string]any{"default_recipient_actor_id": nil})
	hostStatus(t, status, 403, p)

	status, detail := hostHTTP(t, "POST", base+"/inbox/threads", human, map[string]any{"subject": "Status of the release?", "body": "Where are we?", "request_key": "compose-1"})
	hostStatus(t, status, 201, detail)
	thread := inboxDetailThread(t, detail)
	composed := anyString(thread["thread_id"])
	if thread["mailbox"] != "waiting" || anyString(thread["owner_agent"].(map[string]any)["id"]) != agentActor {
		t.Fatalf("compose: %#v", thread)
	}
	var composeWakes int
	if err := f.env.workspace.DB().QueryRowContext(context.Background(), `SELECT COUNT(*) FROM agent_wakeups WHERE thread_id=? AND target_actor_id=?`, composed, agentActor).Scan(&composeWakes); err != nil || composeWakes != 1 {
		t.Fatalf("compose must wake target agent once: wakes=%d err=%v", composeWakes, err)
	}
	status, replay := hostHTTP(t, "POST", base+"/inbox/threads", human, map[string]any{"subject": "Status of the release?", "body": "Where are we?", "request_key": "compose-1"})
	hostStatus(t, status, 201, replay)
	if anyString(inboxDetailThread(t, replay)["thread_id"]) != composed {
		t.Fatal("compose replay created a second thread")
	}
	// agents names only the page's agents (here the owner and default
	// recipient); agents=all is the picker roster. Waiting is grouped by owner.
	for _, query := range []string{"?mailbox=waiting", "?mailbox=done&agents=all"} {
		status, page := hostHTTP(t, "GET", base+"/inbox/threads"+query, human, nil)
		hostStatus(t, status, 200, page)
		agents, _ := page["agents"].([]any)
		found := false
		for _, a := range agents {
			found = found || anyString(a.(map[string]any)["id"]) == agentActor
		}
		counts := page["counts"].(map[string]any)
		if !found || counts["waiting"].(float64) < 1 || counts["waiting_active"] == nil {
			t.Fatalf("%s: agents=%#v counts=%#v", query, agents, counts)
		}
	}
	// The picker roster carries an exact eligible total; agent_q narrows both.
	status, picker := hostHTTP(t, "GET", base+"/inbox/threads?mailbox=done&agents=all", human, nil)
	hostStatus(t, status, 200, picker)
	if total, _ := picker["agents_total"].(float64); total < 1 || picker["agents_truncated"] != false {
		t.Fatalf("picker total: %#v %#v", picker["agents_total"], picker["agents_truncated"])
	}
	status, picker = hostHTTP(t, "GET", base+"/inbox/threads?mailbox=done&agents=all&agent_q=no-such-agent", human, nil)
	hostStatus(t, status, 200, picker)
	if agents, _ := picker["agents"].([]any); len(agents) != 0 || picker["agents_total"] != float64(0) {
		t.Fatalf("agent_q must narrow the picker roster: %#v total=%#v", agents, picker["agents_total"])
	}
	status, picker = hostHTTP(t, "GET", base+"/inbox/threads?agents=all&agent_q="+strings.Repeat("x", 101), human, nil)
	hostStatus(t, status, 400, picker)
	status, bad := hostHTTP(t, "GET", base+"/inbox/threads?mailbox=done", human, nil)
	hostStatus(t, status, 200, bad)
	if _, ok := bad["agents_total"]; ok {
		t.Fatal("agents_total belongs only to the agents=all picker roster")
	}
	if agents, _ := bad["agents"].([]any); len(agents) != 1 {
		t.Fatalf("empty done page should name only the default recipient: %#v", agents)
	}

	// The agent files a proposal on the composed thread with thread_id; it
	// joins that thread instead of opening a new one.
	_, err := store.AppendTaskAttentionEvent(context.Background(), agentActor, map[string]any{"type": "human_attention_requested", "thread_id": composed, "refs": []string{"thread:" + composed}, "summary": "Cut the release now?",
		"payload": map[string]any{"kind": "ask", "title": "Cut the release now?", "requester_actor_id": agentActor, "response_proposals": []any{"Cut now", "Wait"}}})
	if err != nil {
		t.Fatal(err)
	}
	status, detail = hostHTTP(t, "GET", base+"/inbox/threads/"+composed, human, nil)
	hostStatus(t, status, 200, detail)
	thread = inboxDetailThread(t, detail)
	if thread["mailbox"] != "inbox" || thread["has_open_proposal"] != true || thread["turn_count"].(float64) < 2 {
		t.Fatalf("continued ask: %#v", thread)
	}
	entries, _ := detail["entries"].([]any)
	if len(entries) != 2 || entries[1].(map[string]any)["kind"] != "proposal" {
		t.Fatalf("entries: %#v", entries)
	}

	// Private recipient asks never reach another reader's list or counts.
	other := seedHumanPrincipalForLockoutTest(t, context.Background(), f.env.workspace.DB(), "compose-other", "compose-other-actor", "compose-other", "compose-other-token")
	f.fileAsk("Private for the first human?", map[string]any{"recipient_actor_id": f.human.ActorID})
	mine := inboxThreadList(t, f, human, "inbox")
	theirs := inboxThreadList(t, f, other.AccessToken, "inbox")
	if len(inboxThreadIDs(theirs)) >= len(inboxThreadIDs(mine)) {
		t.Fatalf("recipient-private thread leaked: mine=%v theirs=%v", inboxThreadIDs(mine), inboxThreadIDs(theirs))
	}

	// A private-owner thread is invisible to everyone but its owner: list,
	// counts and detail.
	before := inboxThreadList(t, f, other.AccessToken, "inbox")["counts"].(map[string]any)["inbox"].(float64)
	if _, err := f.env.workspace.DB().ExecContext(context.Background(), `UPDATE threads SET body_json=json_set(body_json,'$.pm_actor_id',?) WHERE id=?`, f.human.ActorID, composed); err != nil {
		t.Fatal(err)
	}
	theirs = inboxThreadList(t, f, other.AccessToken, "inbox")
	if inboxContains(inboxThreadIDs(theirs), composed) || theirs["counts"].(map[string]any)["inbox"].(float64) != before-1 {
		t.Fatalf("private thread leaked to another reader: %#v", theirs)
	}
	status, p = hostHTTP(t, "GET", base+"/inbox/threads/"+composed, other.AccessToken, nil)
	hostStatus(t, status, 404, p)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+composed+"/reply", other.AccessToken, map[string]any{"body": "hi"})
	hostStatus(t, status, 404, p)
	if !inboxContains(inboxThreadIDs(inboxThreadList(t, f, human, "inbox")), composed) {
		t.Fatal("owner lost the private thread")
	}

	// F7: decide omitting optional inbox_item_id still replays 200 on retry.
	askRef := f.fileAsk("Ship with omitted item id?", map[string]any{"response_proposals": []any{"Ship", "Hold"}})
	decideBody := map[string]any{"proposal_index": 0, "request_key": "decide-omit-item-1"}
	status, dec1 := hostHTTP(t, "POST", base+"/inbox/threads/"+askRef+"/decide", human, decideBody)
	hostStatus(t, status, 200, dec1)
	tid := anyString(inboxDetailThread(t, dec1)["thread_id"])
	status, dec2 := hostHTTP(t, "POST", base+"/inbox/threads/"+tid+"/decide", human, decideBody)
	hostStatus(t, status, 200, dec2)
	if anyString(inboxDetailThread(t, dec2)["thread_id"]) != tid {
		t.Fatalf("decide replay mismatch: %#v", dec2)
	}

	// F2: human reply naming a different To agent updates owner_agent.
	agent2 := seedNotificationTestAgent(t, f.env, "compose.agent2")
	status, rep := hostHTTP(t, "POST", base+"/inbox/threads/"+tid+"/reply", human, map[string]any{
		"body": "Looping in agent 2.", "to_actor_id": agent2.ActorID, "request_key": "reply-handoff-1",
	})
	hostStatus(t, status, 200, rep)
	ownerMap, _ := inboxDetailThread(t, rep)["owner_agent"].(map[string]any)
	if anyString(ownerMap["id"]) != agent2.ActorID {
		t.Fatalf("human reply with to_actor_id must update owner_agent: got %#v want %s", ownerMap, agent2.ActorID)
	}

	// F9: agent reroute moves an inbox/needs_human thread to waiting/waiting_on_agent.
	tid2 := f.fileAsk("Needs reroute from agent?", nil)
	status, rerouted := hostHTTP(t, "POST", base+"/inbox/threads/"+tid2+"/reroute", f.requester, map[string]any{
		"to_actor_id": agent2.ActorID, "note": "Passing to agent 2", "request_key": "agent-reroute-1",
	})
	hostStatus(t, status, 200, rerouted)
	rt := inboxDetailThread(t, rerouted)
	if rt["mailbox"] != "waiting" || rt["turn"] != "waiting_on_agent" {
		t.Fatalf("agent reroute must move thread to waiting/waiting_on_agent: %#v", rt)
	}
}
