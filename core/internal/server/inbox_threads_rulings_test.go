package server

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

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
	for _, action := range []string{"reply", "snooze", "resolve", "reopen", "reroute", "fork"} {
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

func TestMergeInboxRulingsFractionalSecond(t *testing.T) {
	const sec = "2026-12-09T12:00:00"
	rulings := []primitives.OperatingRuling{
		{OperatingRulingProposal: primitives.OperatingRulingProposal{RulingID: "R-20261209-01", Title: "Exact"}, CreatedAt: sec + "Z", Status: "proposed", CreatedBy: "author"},
		{OperatingRulingProposal: primitives.OperatingRulingProposal{RulingID: "R-20261209-02", Title: "Half"}, CreatedAt: sec + ".5Z", Status: "proposed", CreatedBy: "author"},
	}
	threads := []primitives.InboxThreadState{
		{ThreadID: "thread:later", Mailbox: "inbox", Turn: "needs_human", LastActivityAt: sec + ".51Z"},
		{ThreadID: "thread:exact", Mailbox: "inbox", Turn: "needs_human", LastActivityAt: sec + "Z"},
	}
	full, err := mergeInboxRulings(primitives.InboxThreadListFilter{Mailbox: "inbox"}, rulings, threads, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, thread := range full.threads {
		got = append(got, thread.ThreadID)
	}
	// .51, then .5, then the exact second. Equal instants break by thread id.
	want := []string{"thread:later", "ruling:R-20261209-02", "ruling:R-20261209-01", "thread:exact"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", got, want)
	}
	cursor := primitives.EncodeInboxCursorAfter(full.threads[1])
	page, err := mergeInboxRulings(primitives.InboxThreadListFilter{Mailbox: "inbox", Cursor: cursor}, rulings, threads[1:], "", 10)
	if err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, thread := range page.threads {
		got = append(got, thread.ThreadID)
	}
	want = []string{"ruling:R-20261209-01", "thread:exact"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("after %s = %v, want %v", cursor, got, want)
	}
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
}
