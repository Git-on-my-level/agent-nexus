package server

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func inboxRulingFixture(t *testing.T) (authIntegrationEnv, lockoutPrincipalSeed, notificationTestAgent) {
	t.Helper()
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken})
	human := seedHumanPrincipalForLockoutTest(t, context.Background(), env.workspace.DB(), "ruling-inbox-human", "ruling-inbox-human-actor", "ruling-inbox-human", "ruling-inbox-human-token")
	agent := seedNotificationTestAgent(t, env, "ruling.inbox")
	return env, human, agent
}

func proposeInboxRuling(t *testing.T, env authIntegrationEnv, token, id, title, body string) {
	t.Helper()
	req := reviewRulingBody(id)
	req["title"], req["body"], req["topic"] = title, body, "topic-"+strings.ToLower(id[len(id)-2:])
	status, result := hostHTTP(t, "POST", env.server.URL+"/rulings/propose", token, req)
	hostStatus(t, status, 201, result)
}

func inboxRulingList(t *testing.T, env authIntegrationEnv, token, query string) map[string]any {
	t.Helper()
	status, p := hostHTTP(t, "GET", env.server.URL+"/inbox/threads?"+query, token, nil)
	hostStatus(t, status, 200, p)
	return p
}

func inboxCount(p map[string]any, mailbox string) int {
	counts, _ := p["counts"].(map[string]any)
	n, _ := counts[mailbox].(float64)
	return int(n)
}

func rulingDetailEntries(t *testing.T, detail map[string]any) []map[string]any {
	t.Helper()
	raw, _ := detail["entries"].([]any)
	out := []map[string]any{}
	for _, e := range raw {
		entry, _ := e.(map[string]any)
		out = append(out, entry)
	}
	if len(out) == 0 {
		t.Fatalf("no entries: %#v", detail)
	}
	return out
}

func TestInboxThreadRulingListDetailConfirm(t *testing.T) {
	env, human, agent := inboxRulingFixture(t)
	base := env.server.URL
	before := inboxCount(inboxRulingList(t, env, human.AccessToken, "mailbox=inbox"), "inbox")
	proposeInboxRuling(t, env, agent.AccessToken, "R-20261127-01", "Deploy windows", "Deploy only on weekdays.\nSecond line.")
	proposeInboxRuling(t, env, agent.AccessToken, "R-20261127-02", "Review owners", "Every PR names a reviewer.")
	one, two := "ruling:R-20261127-01", "ruling:R-20261127-02"

	list := inboxRulingList(t, env, human.AccessToken, "mailbox=inbox")
	ids := inboxThreadIDs(list)
	if !inboxContains(ids, one) || !inboxContains(ids, two) || inboxCount(list, "inbox") != before+2 {
		t.Fatalf("proposals missing from human inbox: ids=%v counts=%v", ids, list["counts"])
	}
	for _, raw := range list["threads"].([]any) {
		row := raw.(map[string]any)
		if row["thread_id"] != one {
			continue
		}
		owner, _ := row["owner_agent"].(map[string]any)
		open, _ := row["open_proposal"].(map[string]any)
		if row["ref"] != one || row["mailbox"] != "inbox" || row["turn"] != "human" || row["unread"] != true || row["subject"] != "Deploy windows" ||
			row["subject_ref"] != one || row["has_open_proposal"] != true || open["kind"] != "ruling_proposal" || open["execution_mode"] != "core_action" ||
			strings.HasPrefix(anyString(owner["id"]), "actor:") || !strings.Contains(anyString(row["last_preview"]), "Deploy only on weekdays.") ||
			strings.Contains(anyString(row["last_preview"]), "Second line") {
			t.Fatalf("ruling row shape: %#v", row)
		}
	}
	if agentList := inboxRulingList(t, env, agent.AccessToken, "mailbox=inbox"); inboxContains(inboxThreadIDs(agentList), one) {
		t.Fatalf("agent inbox lists a proposal it cannot decide: %v", inboxThreadIDs(agentList))
	}
	for query, want := range map[string][]string{
		"q=" + url.QueryEscape("WEEKDAYS"):    {one},
		"q=topic-02":                          {two},
		"subject_ref=" + url.QueryEscape(one): {one},
		"filter=unread":                       {two, one},
		"filter=proposal":                     {two, one},
		"filter=blocked":                      {},
	} {
		got := []string{}
		for _, id := range inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, query)) {
			if strings.HasPrefix(id, "ruling:") {
				got = append(got, id)
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: got %v want %v", query, got, want)
		}
	}

	status, detail := hostHTTP(t, "GET", base+"/inbox/threads/"+one, human.AccessToken, nil)
	hostStatus(t, status, 200, detail)
	thread := inboxDetailThread(t, detail)
	entries := rulingDetailEntries(t, detail)
	proposal := entries[0]
	options, _ := proposal["options"].([]any)
	if thread["mailbox"] != "inbox" || len(entries) != 1 || proposal["kind"] != "proposal" || proposal["status"] != "open" ||
		proposal["execution_mode"] != "core_action" || proposal["proposal_kind"] != "ruling_proposal" || proposal["inbox_item_id"] != one || len(options) != 2 ||
		options[0].(map[string]any)["action"] != "confirm_ruling" || options[1].(map[string]any)["action"] != "withdraw_ruling" ||
		!strings.Contains(anyString(proposal["situation"]), "R-20261127-01") {
		t.Fatalf("proposed detail: %#v", detail)
	}
	if ctxMap, _ := detail["context"].(map[string]any); ctxMap["ref"] != one || ctxMap["ruling_proposal"] == nil {
		t.Fatalf("context: %#v", detail["context"])
	}

	status, read := hostHTTP(t, "POST", base+"/inbox/threads/"+one+"/read", human.AccessToken, map[string]any{"unread": false})
	hostStatus(t, status, 200, read)
	// Without a conversation there is nothing to snooze; reply starts one
	// (TestInboxThreadRulingConversation) and the rest stay refused.
	for _, action := range []string{"snooze", "resolve", "reopen", "reroute", "fork"} {
		status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+one+"/"+action, human.AccessToken, map[string]any{"body": "x", "request_key": "k-" + action})
		hostStatus(t, status, 400, p)
	}
	status, p := hostHTTP(t, "GET", base+"/inbox/threads/ruling:not-a-ruling", human.AccessToken, nil)
	hostStatus(t, status, 404, p)

	decide := map[string]any{"inbox_item_id": one, "proposal_index": 0, "response_text": "Confirm ruling", "outcome": "answered", "action": "confirm_ruling", "note": "", "request_key": "confirm-one"}
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+one+"/decide", agent.AccessToken, decide)
	hostStatus(t, status, 403, p)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+one+"/decide", human.AccessToken, map[string]any{"action": "confirm_ruling"})
	hostStatus(t, status, 400, p)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+one+"/decide", human.AccessToken, map[string]any{"action": "approve_access", "request_key": "bad"})
	hostStatus(t, status, 400, p)
	for i := 0; i < 2; i++ { // the second call replays
		status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+one+"/decide", human.AccessToken, decide)
		hostStatus(t, status, 200, p)
		entries = rulingDetailEntries(t, p)
		if inboxDetailThread(t, p)["mailbox"] != "done" || entries[0]["status"] != "answered" || len(entries) != 2 ||
			entries[1]["kind"] != "decision" || entries[1]["chosen_text"] != "Confirm ruling" || entries[1]["proposal_event_id"] != one {
			t.Fatalf("confirm result %d: %#v", i, p)
		}
	}
	ruling, err := env.primitiveStore.(*primitives.Store).GetOperatingRulingByID(context.Background(), "R-20261127-01")
	if err != nil || ruling.Status != "active" {
		t.Fatalf("ruling not active: %+v %v", ruling, err)
	}
	list = inboxRulingList(t, env, human.AccessToken, "mailbox=inbox")
	if inboxContains(inboxThreadIDs(list), one) || !inboxContains(inboxThreadIDs(list), two) || inboxCount(list, "inbox") != before+1 {
		t.Fatalf("confirmed ruling still in inbox: %v %v", inboxThreadIDs(list), list["counts"])
	}
	status, detail = hostHTTP(t, "GET", base+"/inbox/threads/"+one, agent.AccessToken, nil)
	hostStatus(t, status, 200, detail)
	if inboxDetailThread(t, detail)["mailbox"] != "done" || inboxDetailThread(t, detail)["turn"] != "none" {
		t.Fatalf("active detail: %#v", detail)
	}
}

func TestInboxThreadRulingWithdraw(t *testing.T) {
	env, human, agent := inboxRulingFixture(t)
	base := env.server.URL
	other := seedHumanPrincipalForLockoutTest(t, context.Background(), env.workspace.DB(), "ruling-inbox-other", "ruling-inbox-other-actor", "ruling-inbox-other", "ruling-inbox-other-token")
	proposeInboxRuling(t, env, agent.AccessToken, "R-20261127-03", "Withdraw me", "Temporary.")
	id := "ruling:R-20261127-03"
	// The UI omits action for legacy options; proposal_index 1 withdraws.
	decide := map[string]any{"inbox_item_id": id, "proposal_index": 1, "response_text": "Withdraw proposal", "outcome": "declined", "request_key": "withdraw-three"}
	for i := 0; i < 2; i++ {
		status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/decide", human.AccessToken, decide)
		hostStatus(t, status, 200, p)
		entries := rulingDetailEntries(t, p)
		if inboxDetailThread(t, p)["mailbox"] != "done" || entries[0]["status"] != "withdrawn" || entries[len(entries)-1]["chosen_text"] != "Withdraw proposal" {
			t.Fatalf("withdraw result %d: %#v", i, p)
		}
	}
	if _, err := env.primitiveStore.(*primitives.Store).GetOperatingRulingByID(context.Background(), "R-20261127-03"); err != primitives.ErrNotFound {
		t.Fatalf("withdrawn ruling still readable: %v", err)
	}
	if inboxContains(inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox=inbox")), id) {
		t.Fatal("withdrawn ruling still listed")
	}
	status, p := hostHTTP(t, "GET", base+"/inbox/threads/"+id, other.AccessToken, nil)
	hostStatus(t, status, 404, p)
}

func TestInboxThreadRulingPaginationMergesThreads(t *testing.T) {
	env, human, agent := inboxRulingFixture(t)
	for i := 1; i <= 3; i++ {
		status, p := hostHTTP(t, "POST", env.server.URL+"/inbox/threads", agent.AccessToken, map[string]any{"subject": fmt.Sprintf("Agent note %d", i), "body": "Please read.", "to_actor_id": human.ActorID, "request_key": fmt.Sprintf("note-%d", i)})
		hostStatus(t, status, 201, p)
		proposeInboxRuling(t, env, agent.AccessToken, fmt.Sprintf("R-20261128-%02d", i), fmt.Sprintf("Paged ruling %d", i), "Paged.")
	}
	want := inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox=inbox&limit=100"))
	rulings := 0
	for _, id := range want {
		if strings.HasPrefix(id, "ruling:") {
			rulings++
		}
	}
	if rulings != 3 || len(want) < 6 {
		t.Fatalf("full page: %v", want)
	}
	got, cursor := []string{}, ""
	for pages := 0; pages < 20; pages++ {
		p := inboxRulingList(t, env, human.AccessToken, "mailbox=inbox&limit=2&cursor="+url.QueryEscape(cursor))
		got = append(got, inboxThreadIDs(p)...)
		cursor = anyString(p["next_cursor"])
		if cursor == "" {
			break
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("paged %v != full %v", got, want)
	}
}

func TestInboxThreadRulingHiddenFromReadersWithoutAccess(t *testing.T) {
	env, owner, _ := inboxRulingFixture(t)
	ctx := context.Background()
	if err := env.workspace.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	s := env.primitiveStore.(*primitives.Store)
	stranger := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "ruling-inbox-stranger", "ruling-inbox-stranger-actor", "ruling-inbox-stranger", "ruling-inbox-stranger-token")
	board, err := s.CreateBoard(ctx, owner.ActorID, map[string]any{"title": "Private board"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchThread(ctx, owner.ActorID, anyString(board["thread_id"]), map[string]any{"pm_actor_id": owner.ActorID}, nil); err != nil {
		t.Fatal(err)
	}
	before := inboxCount(inboxRulingList(t, env, stranger.AccessToken, "mailbox=inbox"), "inbox")
	proposeInboxRuling(t, env, owner.AccessToken, "R-20261129-01", "Private ruling", "Use "+anyString(board["ref"]))
	id := "ruling:R-20261129-01"
	if !inboxContains(inboxThreadIDs(inboxRulingList(t, env, owner.AccessToken, "mailbox=inbox")), id) {
		t.Fatal("owner cannot see own proposal")
	}
	list := inboxRulingList(t, env, stranger.AccessToken, "mailbox=inbox")
	if inboxContains(inboxThreadIDs(list), id) || inboxCount(list, "inbox") != before || strings.Contains(fmt.Sprint(list), "Private ruling") {
		t.Fatalf("private proposal leaked into list or count: %v", list)
	}
	status, p := hostHTTP(t, "GET", env.server.URL+"/inbox/threads/"+id, stranger.AccessToken, nil)
	hostStatus(t, status, 404, p)
	status, p = hostHTTP(t, "POST", env.server.URL+"/inbox/threads/"+id+"/read", stranger.AccessToken, map[string]any{"unread": false})
	hostStatus(t, status, 404, p)
	status, p = hostHTTP(t, "POST", env.server.URL+"/inbox/threads/"+id+"/decide", stranger.AccessToken, map[string]any{"action": "confirm_ruling", "request_key": "stranger"})
	hostStatus(t, status, 404, p)
	if r, err := s.GetOperatingRulingByID(ctx, "R-20261129-01"); err != nil || r.Status != "proposed" {
		t.Fatalf("stranger changed the ruling: %+v %v", r, err)
	}
	// F1: even if a human without board access withdraws a private proposal
	// via /rulings/withdraw, the archived Inbox detail must still stay 404.
	_, _ = hostHTTP(t, "POST", env.server.URL+"/rulings/withdraw", stranger.AccessToken, map[string]any{
		"ruling_ids": []string{"R-20261129-01"}, "idempotency_key": "stranger-withdraw",
	})
	status, p = hostHTTP(t, "GET", env.server.URL+"/inbox/threads/"+id, stranger.AccessToken, nil)
	hostStatus(t, status, 404, p)
	if strings.Contains(fmt.Sprint(p), "Private ruling") || strings.Contains(fmt.Sprint(p), anyString(board["ref"])) {
		t.Fatalf("withdrawn private proposal leaked to stranger: %v", p)
	}
	// F3: an authorized withdrawer still sees a matcher proposal's criteria.
	matcherReq := reviewRulingBody("R-20261129-02")
	matcherReq["topic"] = "matcher-archive"
	matcherReq["title"] = "Matcher ruling"
	matcherReq["body"] = "Inform the operator."
	matcherReq["source_quote"] = "Send a notice for this."
	matcherReq["matcher"] = map[string]any{
		"predicates": []map[string]any{{"field": "topic", "op": "eq", "value": "alerts"}},
		"effect":     "tell",
		"expires_at": time.Now().UTC().AddDate(0, 0, 30).Format(time.RFC3339),
	}
	status, p = hostHTTP(t, "POST", env.server.URL+"/rulings/propose", owner.AccessToken, matcherReq)
	hostStatus(t, status, 201, p)
	status, p = hostHTTP(t, "POST", env.server.URL+"/inbox/threads/ruling:R-20261129-02/decide", owner.AccessToken, map[string]any{
		"action": "withdraw_ruling", "request_key": "withdraw-matcher",
	})
	hostStatus(t, status, 200, p)
	if !strings.Contains(fmt.Sprint(p), "Applies to asks matching:") {
		t.Fatalf("withdrawn matcher proposal dropped matcher criteria: %v", p)
	}
}

func inboxRow(t *testing.T, p map[string]any, id string) map[string]any {
	t.Helper()
	for _, raw := range p["threads"].([]any) {
		if row := raw.(map[string]any); row["thread_id"] == id {
			return row
		}
	}
	return nil
}

func rulingBackingThread(t *testing.T, env authIntegrationEnv, reader, rulingID string) primitives.InboxRulingThread {
	t.Helper()
	ref := "ruling:" + rulingID
	links, err := env.primitiveStore.(*primitives.Store).InboxRulingBackingThreads(context.Background(), reader, []string{ref})
	if err != nil {
		t.Fatal(err)
	}
	return links[ref]
}

func TestInboxThreadRulingConversation(t *testing.T) {
	env, human, agent := inboxRulingFixture(t)
	base := env.server.URL
	before := inboxRulingList(t, env, human.AccessToken, "mailbox=inbox")
	proposeInboxRuling(t, env, agent.AccessToken, "R-20261210-01", strings.Repeat("Long deploy window title ", 12), "Deploy only on weekdays.")
	id := "ruling:R-20261210-01"
	inboxBefore, waitingBefore := inboxCount(before, "inbox"), inboxCount(before, "waiting")

	ask := map[string]any{"body": "Why weekdays only?", "request_key": "ask-1"}
	var backingID string
	for i := 0; i < 2; i++ { // the second call replays
		status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/reply", human.AccessToken, ask)
		hostStatus(t, status, 200, p)
		thread, entries := inboxDetailThread(t, p), rulingDetailEntries(t, p)
		delivery, _ := thread["delivery"].(map[string]any)
		if thread["thread_id"] != id || thread["mailbox"] != "waiting" || thread["has_open_proposal"] != true || delivery["target_actor_id"] != agent.ActorID ||
			len(entries) != 2 || entries[0]["status"] != "open" || entries[1]["kind"] != "message" || entries[1]["body"] != "Why weekdays only?" {
			t.Fatalf("reply %d: %#v", i, p)
		}
		link := rulingBackingThread(t, env, human.ActorID, "R-20261210-01")
		if link.ThreadID == "" || (backingID != "" && link.ThreadID != backingID) || len([]rune(link.Subject)) > 200 {
			t.Fatalf("backing thread %d: %+v (first %s)", i, link, backingID)
		}
		backingID = link.ThreadID
	}
	assertListedOnce := func(mailbox string) map[string]any {
		t.Helper()
		for _, box := range []string{"inbox", "waiting", "snoozed"} {
			list := inboxRulingList(t, env, human.AccessToken, "mailbox="+box)
			ids := inboxThreadIDs(list)
			if inboxContains(ids, backingID) || inboxContains(ids, id) != (box == mailbox) {
				t.Fatalf("%s lists %v (ruling in %s)", box, ids, mailbox)
			}
		}
		list := inboxRulingList(t, env, human.AccessToken, "mailbox="+mailbox)
		return list
	}
	list := assertListedOnce("waiting")
	if inboxCount(list, "inbox") != inboxBefore || inboxCount(list, "waiting") != waitingBefore+1 {
		t.Fatalf("counts double the ruling: %v (before inbox=%d waiting=%d)", list["counts"], inboxBefore, waitingBefore)
	}
	// The proposing agent works the backing thread; it never sees ruling:<id>.
	status, p := hostHTTP(t, "POST", base+"/inbox/threads/ruling:R-20261210-01/reply", agent.AccessToken, map[string]any{"body": "x", "request_key": "agent-ruling"})
	hostStatus(t, status, 403, p)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+backingID+"/reply", agent.AccessToken, map[string]any{"body": "Weekend on-call is thin.", "request_key": "answer-1"})
	hostStatus(t, status, 200, p)

	list = assertListedOnce("inbox")
	row := inboxRow(t, list, id)
	open, _ := row["open_proposal"].(map[string]any)
	if row["mailbox"] != "inbox" || row["has_open_proposal"] != true || open["kind"] != "ruling_proposal" || row["subject_ref"] != id ||
		!strings.Contains(anyString(row["last_preview"]), "Weekend on-call") || inboxCount(list, "inbox") != inboxBefore+1 || inboxCount(list, "waiting") != waitingBefore {
		t.Fatalf("answered ruling row: %#v counts %v", row, list["counts"])
	}
	status, detail := hostHTTP(t, "GET", base+"/inbox/threads/"+id, human.AccessToken, nil)
	hostStatus(t, status, 200, detail)
	entries := rulingDetailEntries(t, detail)
	if len(entries) != 3 || entries[0]["kind"] != "proposal" || entries[0]["status"] != "open" || entries[2]["body"] != "Weekend on-call is thin." {
		t.Fatalf("merged timeline: %#v", entries)
	}
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/read", human.AccessToken, map[string]any{"unread": false})
	hostStatus(t, status, 200, p)
	if row := inboxRow(t, inboxRulingList(t, env, human.AccessToken, "mailbox=inbox"), id); row["unread"] != false {
		t.Fatalf("read did not clear the conversation: %#v", row)
	}

	until := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/snooze", human.AccessToken, map[string]any{"until": until, "request_key": "snooze-1"})
	hostStatus(t, status, 200, p)
	if inboxDetailThread(t, p)["mailbox"] != "snoozed" {
		t.Fatalf("snooze: %#v", p)
	}
	assertListedOnce("snoozed")
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/snooze", human.AccessToken, map[string]any{"until": nil, "request_key": "snooze-2"})
	hostStatus(t, status, 200, p)
	assertListedOnce("inbox")

	decide := map[string]any{"inbox_item_id": id, "action": "confirm_ruling", "request_key": "confirm-conversation"}
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/decide", human.AccessToken, decide)
	hostStatus(t, status, 200, p)
	entries = rulingDetailEntries(t, p)
	if inboxDetailThread(t, p)["mailbox"] != "done" || len(entries) < 4 || entries[0]["status"] != "answered" || entries[len(entries)-1]["kind"] != "decision" {
		t.Fatalf("confirm with conversation: %#v", p)
	}
	if link := rulingBackingThread(t, env, human.ActorID, "R-20261210-01"); link.Mailbox != "done" {
		t.Fatalf("backing thread left open after confirm: %+v", link)
	}
	for _, box := range []string{"inbox", "waiting", "snoozed"} {
		if ids := inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox="+box)); inboxContains(ids, id) || inboxContains(ids, backingID) {
			t.Fatalf("decided ruling lingers in %s: %v", box, ids)
		}
	}
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/reply", human.AccessToken, map[string]any{"body": "Too late?", "request_key": "ask-late"})
	hostStatus(t, status, 409, p)
}

func TestInboxThreadRulingConversationWithdrawResolvesBacking(t *testing.T) {
	env, human, agent := inboxRulingFixture(t)
	base := env.server.URL
	proposeInboxRuling(t, env, agent.AccessToken, "R-20261210-02", "Withdraw after asking", "Temporary.")
	id := "ruling:R-20261210-02"
	status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/reply", human.AccessToken, map[string]any{"body": "Is this still needed?", "request_key": "ask-w"})
	hostStatus(t, status, 200, p)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/decide", human.AccessToken, map[string]any{"action": "withdraw_ruling", "request_key": "withdraw-w"})
	hostStatus(t, status, 200, p)
	entries := rulingDetailEntries(t, p)
	if inboxDetailThread(t, p)["mailbox"] != "done" || entries[0]["status"] != "withdrawn" || entries[1]["body"] != "Is this still needed?" {
		t.Fatalf("withdraw with conversation: %#v", p)
	}
	if link := rulingBackingThread(t, env, human.ActorID, "R-20261210-02"); link.Mailbox != "done" {
		t.Fatalf("backing thread left open after withdraw: %+v", link)
	}
}

func TestInboxThreadRulingConversationStaysPrivate(t *testing.T) {
	env, owner, _ := inboxRulingFixture(t)
	ctx := context.Background()
	if err := env.workspace.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	s := env.primitiveStore.(*primitives.Store)
	stranger := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "ruling-talk-stranger", "ruling-talk-stranger-actor", "ruling-talk-stranger", "ruling-talk-stranger-token")
	board, err := s.CreateBoard(ctx, owner.ActorID, map[string]any{"title": "Private board"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchThread(ctx, owner.ActorID, anyString(board["thread_id"]), map[string]any{"pm_actor_id": owner.ActorID}, nil); err != nil {
		t.Fatal(err)
	}
	proposeInboxRuling(t, env, owner.AccessToken, "R-20261210-03", "Private conversation", "Use "+anyString(board["ref"]))
	id := "ruling:R-20261210-03"
	status, p := hostHTTP(t, "POST", env.server.URL+"/inbox/threads/"+id+"/reply", owner.AccessToken, map[string]any{"body": "Note to self.", "notify_mode": "none", "request_key": "self-note"})
	hostStatus(t, status, 200, p)
	backing := rulingBackingThread(t, env, owner.ActorID, "R-20261210-03")
	if backing.ThreadID == "" {
		t.Fatal("owner cannot see the conversation")
	}
	// Visibility is enforced on the stranger's scoped HTTP reads.
	for _, box := range []string{"inbox", "waiting", "snoozed", "done"} {
		list := inboxRulingList(t, env, stranger.AccessToken, "mailbox="+box)
		if ids := inboxThreadIDs(list); inboxContains(ids, backing.ThreadID) || inboxContains(ids, id) || strings.Contains(fmt.Sprint(list), "Private conversation") {
			t.Fatalf("private conversation leaked into %s: %v", box, list)
		}
	}
	status, p = hostHTTP(t, "GET", env.server.URL+"/inbox/threads/"+backing.ThreadID, stranger.AccessToken, nil)
	hostStatus(t, status, 404, p)
	status, p = hostHTTP(t, "POST", env.server.URL+"/inbox/threads/"+id+"/reply", stranger.AccessToken, map[string]any{"body": "Hi", "notify_mode": "none", "request_key": "stranger-ask"})
	hostStatus(t, status, 404, p)
}

func TestInboxThreadRulingOpenConversationMatchesScopeAndBody(t *testing.T) {
	env, human, agent := inboxRulingFixture(t)
	base := env.server.URL
	before := inboxRulingList(t, env, human.AccessToken, "mailbox=inbox")
	proposeInboxRuling(t, env, agent.AccessToken, "R-20261210-11", "Plain title", "unique-body-token in the ruling body")
	id := "ruling:R-20261210-11"
	status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/reply", human.AccessToken, map[string]any{"body": "a short question", "request_key": "ask-filter"})
	hostStatus(t, status, 200, p)
	waiting := inboxRulingList(t, env, human.AccessToken, "mailbox=waiting")
	for _, query := range []string{
		"mailbox=waiting&q=unique-body-token",
		"mailbox=waiting&subject_ref=workspace",
		"mailbox=waiting&q=" + url.QueryEscape("short question"),
	} {
		list := inboxRulingList(t, env, human.AccessToken, query)
		row := inboxRow(t, list, id)
		if row == nil || row["mailbox"] != "waiting" || row["subject_ref"] != id || !strings.Contains(anyString(row["last_preview"]), "short question") || row["has_open_proposal"] != true {
			t.Fatalf("%s hid the open conversation: %#v ids=%v", query, row, inboxThreadIDs(list))
		}
		if inboxCount(list, "inbox") != inboxCount(waiting, "inbox") || inboxCount(list, "waiting") != inboxCount(waiting, "waiting") {
			t.Fatalf("%s changed counts: %v vs %v", query, list["counts"], waiting["counts"])
		}
	}
	if inboxContains(inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox=inbox&q=unique-body-token")), id) {
		t.Fatal("waiting conversation listed in inbox")
	}
	if inboxContains(inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox=waiting&q=no-such-token")), id) {
		t.Fatal("unrelated query kept the conversation")
	}
	if inboxContains(inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox=waiting&subject_ref=account")), id) {
		t.Fatal("other scope kept the conversation")
	}
	if inboxCount(waiting, "inbox") != inboxCount(before, "inbox") || inboxCount(waiting, "waiting") != inboxCount(before, "waiting")+1 {
		t.Fatalf("open conversation double-counted: before %v after %v", before["counts"], waiting["counts"])
	}
}

func TestInboxThreadRulingReplyBindsVisibleOpenThread(t *testing.T) {
	env, human, agent := inboxRulingFixture(t)
	base := env.server.URL
	ctx := context.Background()
	stranger := seedHumanPrincipalForLockoutTest(t, ctx, env.workspace.DB(), "ruling-reply-stranger", "ruling-reply-stranger-actor", "ruling-reply-stranger", "ruling-reply-stranger-token")
	proposeInboxRuling(t, env, agent.AccessToken, "R-20261210-21", "Visible ruling", "Keep this proposal.")
	id := "ruling:R-20261210-21"
	status, p := hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/reply", human.AccessToken, map[string]any{"body": "First question", "request_key": "ask-a"})
	hostStatus(t, status, 200, p)
	first := rulingBackingThread(t, env, human.ActorID, "R-20261210-21")
	if first.ThreadID == "" || first.Mailbox != "waiting" {
		t.Fatalf("first conversation: %+v", first)
	}
	status, composed := hostHTTP(t, "POST", base+"/inbox/threads", human.AccessToken, map[string]any{
		"subject": "Hidden", "body": "secret-newer", "subject_ref": id, "to_actor_id": agent.ActorID, "request_key": "hidden-newer",
	})
	hostStatus(t, status, 201, composed)
	hiddenID := anyString(inboxDetailThread(t, composed)["thread_id"])
	if hiddenID == "" || hiddenID == first.ThreadID {
		t.Fatalf("hidden thread: %s", hiddenID)
	}
	if _, err := env.workspace.DB().ExecContext(ctx, `UPDATE inbox_thread_state SET recipient_actor_id=? WHERE thread_id=?`, stranger.ActorID, hiddenID); err != nil {
		t.Fatal(err)
	}
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/reply", human.AccessToken, map[string]any{"body": "Second question", "request_key": "ask-b"})
	hostStatus(t, status, 200, p)
	if !strings.Contains(fmt.Sprint(p), "Second question") || !strings.Contains(fmt.Sprint(p), "First question") || strings.Contains(fmt.Sprint(p), "secret-newer") {
		t.Fatalf("reply diverged from the visible conversation: %#v", p)
	}
	var preview string
	if err := env.workspace.DB().QueryRowContext(ctx, `SELECT last_preview FROM inbox_thread_state WHERE thread_id=?`, hiddenID).Scan(&preview); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(preview, "Second question") {
		t.Fatalf("hidden thread received the reply: %q", preview)
	}
	if got := rulingBackingThread(t, env, human.ActorID, "R-20261210-21"); got.ThreadID != first.ThreadID {
		t.Fatalf("reply forked the visible conversation: %+v", got)
	}
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+first.ThreadID+"/resolve", human.AccessToken, map[string]any{"reason": "Enough for now", "request_key": "resolve-visible"})
	hostStatus(t, status, 200, p)
	status, p = hostHTTP(t, "POST", base+"/inbox/threads/"+id+"/reply", human.AccessToken, map[string]any{"body": "After resolve", "request_key": "ask-c"})
	hostStatus(t, status, 200, p)
	if !strings.Contains(fmt.Sprint(p), "After resolve") {
		t.Fatalf("new question missing: %#v", p)
	}
	doneIDs := inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox=done"))
	waitingIDs := inboxThreadIDs(inboxRulingList(t, env, human.AccessToken, "mailbox=waiting"))
	if !inboxContains(doneIDs, first.ThreadID) || inboxContains(waitingIDs, first.ThreadID) {
		t.Fatalf("resolved conversation reopened: done=%v waiting=%v", doneIDs, waitingIDs)
	}
	if !inboxContains(waitingIDs, id) {
		t.Fatalf("new question not listed: %v", waitingIDs)
	}
	if next := rulingBackingThread(t, env, human.ActorID, "R-20261210-21"); next.ThreadID == "" || next.ThreadID == first.ThreadID || next.Mailbox == "done" {
		t.Fatalf("reply reopened the resolved conversation: %+v", next)
	}
}
