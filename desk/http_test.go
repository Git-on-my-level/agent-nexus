package desk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func httpClient(t *testing.T, s *SQLiteStore) func(string, string, string, string, int) string {
	t.Helper()
	for _, id := range []AgentID{"a", "b"} {
		if err := s.Register(context.Background(), Agent{id, "w"}, string(id)); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(Handler(s, Bearer{s, Human{"h", []WorkspaceID{"w", "other"}}, "h"}))
	t.Cleanup(server.Close)
	return func(token, method, path, data string, status int) string {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(data))
		if err != nil {
			t.Error(err)
			return ""
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Error(err)
			return ""
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Errorf("%s got %d %s %v", path, resp.StatusCode, b, err)
		}
		return string(b)
	}
}

func TestHTTP(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	const asks = "/v2/w/asks"
	const data = `{"title":"Release","idempotency_key":"k"}`
	original := call("a", "POST", asks, data, 200)
	if call("a", "POST", asks, data, 200) != original {
		t.Fatal("receipt")
	}
	call("a", "POST", asks, strings.Replace(data, "Release", "Hold", 1), 409)
	var r Receipt
	if err := json.Unmarshal([]byte(original), &r); err != nil {
		t.Fatal(err)
	}
	path := asks + "/" + string(r.AskID)
	thread := "/v2/w/inbox/threads/" + string(r.ID)
	call("a", "POST", "/account/inbox", "{}", 403)
	call("a", "GET", "/v2/other/asks/open-count", "", 403)
	for _, action := range []string{"decide", "reply", "snooze", "resolve", "reopen"} {
		call("a", "POST", thread+"/"+action, `{"response_text":"yes"}`, 403)
	}
	call("a", "POST", path+"/decide", "{}", 404)
	for _, action := range []string{"relay", "withdraw", "witness"} {
		call("a", "POST", path+"/"+action, `{"assurance":3}`, 400)
	}
	call("a", "POST", path+"/relay", `{"answer":"yes"}`, 400)
	call("a", "POST", path+"/relay", `{"answer":"yes","evidence":"ref"}`, 200)
	call("a", "POST", path+"/witness", "{}", 403)
	call("b", "POST", path+"/witness", "{}", 200)
	call("h", "POST", thread+"/decide", `{"response_text":"no"}`, 200)
	var tellReceipt Receipt
	if err := json.Unmarshal([]byte(call("a", "POST", "/v2/w/tells", `{"title":"FYI","idempotency_key":"f"}`, 200)), &tellReceipt); err != nil {
		t.Fatal(err)
	}
	// Another agent cannot withdraw someone else's tell; owner can withdraw via /asks/{id}/withdraw or /tells/{id}/withdraw.
	call("b", "POST", "/v2/w/asks/"+string(tellReceipt.ID)+"/withdraw", `{"reason":"not mine"}`, 403)
	if body := call("a", "POST", "/v2/w/asks/"+string(tellReceipt.ID)+"/withdraw", `{"reason":"stale"}`, 200); !strings.Contains(body, `"closed_at":`) || strings.Contains(body, `"closed_at":null`) {
		t.Fatalf("expected closed tell, got %s", body)
	}
	call("a", "POST", "/v2/w/asks/"+string(tellReceipt.ID)+"/withdraw", `{"reason":"again"}`, 409)
	var tellReceipt2 Receipt
	if err := json.Unmarshal([]byte(call("a", "POST", "/v2/w/tells", `{"title":"FYI 2","idempotency_key":"f2"}`, 200)), &tellReceipt2); err != nil {
		t.Fatal(err)
	}
	if body := call("a", "POST", "/v2/w/tells/"+string(tellReceipt2.ID)+"/withdraw", `{"reason":"cleanup"}`, 200); !strings.Contains(body, `"closed_at":`) || strings.Contains(body, `"closed_at":null`) {
		t.Fatalf("expected closed tell via /tells, got %s", body)
	}
	if waitingBody := call("h", "POST", "/account/inbox", `{"mailbox":"waiting"}`, 200); strings.Contains(waitingBody, string(tellReceipt.ID)) || strings.Contains(waitingBody, string(tellReceipt2.ID)) {
		t.Fatalf("withdrawn tells should leave waiting mailbox: %s", waitingBody)
	}
	if doneBody := call("h", "POST", "/account/inbox", `{"mailbox":"done"}`, 200); !strings.Contains(doneBody, string(tellReceipt.ID)) || !strings.Contains(doneBody, string(tellReceipt2.ID)) {
		t.Fatalf("withdrawn tells should appear in done mailbox: %s", doneBody)
	}
	if !strings.Contains(call("h", "POST", "/account/inbox", "{}", 200), `"threads":[]`) {
		t.Fatal("unexpected inbox")
	}
	if err := json.Unmarshal([]byte(call("a", "POST", asks, strings.Replace(data, `"k"`, `"z"`, 1), 200)), &r); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { done <- call("a", "GET", asks+"?ids="+string(r.ID)+"&wait=5s", "", 200) }()
	select {
	case <-done:
		t.Fatal("poll returned early")
	case <-time.After(50 * time.Millisecond):
	}
	start := time.Now()
	call("h", "POST", "/v2/w/inbox/threads/"+string(r.ID)+"/decide", `{"response_text":"yes"}`, 200)
	if body := <-done; time.Since(start) >= 200*time.Millisecond || !strings.Contains(body, `"assurance":3`) {
		t.Fatal(time.Since(start), body)
	}
	const dash = "/v2/w/dashboards/main"
	for i := 1; i <= 100; i++ {
		call("a", "PUT", dash, fmt.Sprintf(`{"generation":%d,"report":%s}`, i, report), 200)
	}
	call("a", "PUT", dash, `{"generation":99,"report":`+report+"}", 409)
	call("a", "PUT", dash, `{"generation":101,"report":`+strings.Replace(report, "Watch", strings.Repeat("a", 128<<10), 1)+"}", 400)
	call("h", "GET", dash, "", 200)
	call("h", "GET", "/v2/outside/dashboards/main", "", 403)
	call("h", "PUT", dash, "{}", 403)
	var n, g int
	if err := s.db.QueryRow("SELECT count(*),max(generation) FROM desk_dashboards WHERE workspace_id='w'").Scan(&n, &g); err != nil || n != 1 || g != 100 {
		t.Fatal(n, g, err)
	}
	call("h", "DELETE", dash, "", 403)
	call("a", "DELETE", "/v2/w/dashboards/_bad", "", 400)
	if body := call("a", "DELETE", dash, "", 200); !strings.Contains(body, `"deleted":true`) {
		t.Fatal(body)
	}
	if body := call("a", "DELETE", dash, "", 200); !strings.Contains(body, `"deleted":false`) {
		t.Fatal(body)
	}
	call("h", "GET", dash, "", 404)
	if err := s.db.QueryRow("SELECT count(*) FROM desk_dashboards WHERE workspace_id='w'").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	// Agent-scoped workspace open asks endpoint exposes metadata across agents in the same workspace only.
	if _, err := s.In("w").Create(context.Background(), "other-agent", Ask{Key: "open-1", Title: "Approve redesign", Subject: "SCA-10465"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.In("w").Create(context.Background(), "other-agent", Ask{Key: "tell-1", Title: "FYI only"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.In("outside").Create(context.Background(), "other-agent", Ask{Key: "outside-1", Title: "Secret outside"}, false); err != nil {
		t.Fatal(err)
	}
	openBody := call("a", "GET", "/v2/w/asks/open", "", 200)
	if !strings.Contains(openBody, `"subject_ref":"SCA-10465"`) || !strings.Contains(openBody, `"agent_id":"other-agent"`) || strings.Contains(openBody, "FYI only") || strings.Contains(openBody, "Secret outside") {
		t.Fatalf("unexpected open asks response: %s", openBody)
	}
	// Relayed answer past expires_at must not report expired:true (matches scan/refresh).
	past := time.Now().UTC().Add(-time.Hour)
	rRelayed, err := s.In("w").Create(context.Background(), "a", Ask{Key: "relayed-past", Title: "Relayed past expiry", ExpiresAt: &past}, false)
	if err != nil {
		t.Fatal(err)
	}
	call("a", "POST", "/v2/w/asks/"+string(rRelayed.ID)+"/relay", `{"answer":"Approved","evidence":"chat"}`, 200)
	var openResp OpenAsksPage
	if err := json.Unmarshal([]byte(call("a", "GET", "/v2/w/asks/open", "", 200)), &openResp); err != nil {
		t.Fatal(err)
	}
	if openResp.OpenCount != len(openResp.Asks) || openResp.Truncated {
		t.Fatalf("unexpected open page metadata: %+v", openResp)
	}
	for _, item := range openResp.Asks {
		if item.AskID == rRelayed.AskID && item.Expired {
			t.Fatalf("relayed ask incorrectly marked expired: %+v", item)
		}
	}
	call("a", "GET", "/v2/w/asks/open?cursor=!!!bad", "", 400)
	call("a", "GET", "/v2/outside/asks/open", "", 403)
}

func TestHumanWebAnswers(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	const inbox = "/v2/w/inbox/threads"
	ask := func(data string) string {
		t.Helper()
		var r Receipt
		if err := json.Unmarshal([]byte(call("a", "POST", "/v2/w/asks", data, 200)), &r); err != nil {
			t.Fatal(err)
		}
		return string(r.ID)
	}
	checkEvents := func(id string, kinds ...string) {
		t.Helper()
		rows, err := s.db.Query("SELECT data FROM desk_outbox WHERE workspace_id='w' AND thread_id=? ORDER BY rowid", id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var raw []byte
			var event OutboxEvent
			if err := rows.Scan(&raw); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &event); err != nil {
				t.Fatal(err)
			}
			got = append(got, event.Kind)
		}
		if rows.Err() != nil || !slices.Equal(got, kinds) {
			t.Fatalf("outbox %v, want %v: %v", got, kinds, rows.Err())
		}
	}
	check := func(body string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Fatalf("missing %s in %s", part, body)
			}
		}
	}
	if err := s.Register(context.Background(), Agent{"private", "other"}, "outside"); err != nil {
		t.Fatal(err)
	}
	id := ask(`{"title":"What time?","idempotency_key":"free"}`)
	thread := inbox + "/" + id
	list := call("h", "GET", inbox, "", 200)
	if strings.Contains(list, "private") {
		t.Fatal("foreign agent leaked into workspace roster")
	}
	check(list, `"agents":[{`, `"id":"b"`, `"wake_state":"answer_only"`, `"last_signal_at":`, `"open_inbox_item_id":"`+id+`"`)
	const answer = `{"body":"Noon","to_actor_id":"a","request_key":"answer"}`
	for range 2 {
		check(call("h", "POST", thread+"/reply", answer, 200), `"status":"answered"`, `"assurance":"direct"`, `"chosen_text":"Noon"`, `"mailbox":"done"`, `"version":2`, `"agents":[{`, `"wake_state":"answer_only"`)
	}
	call("h", "POST", thread+"/reply", `{"body":"Bring lunch"}`, 409)
	const reply = `{"body":"Bring lunch","request_key":"reply","to_actor_id":"a"}`
	for range 2 {
		check(call("h", "POST", thread+"/note", reply, 200), `"kind":"note"`, `"body":"Bring lunch"`, `"version":3`)
	}
	call("h", "POST", thread+"/reply", strings.Replace(reply, "lunch", "snacks", 1), 409)
	call("h", "POST", thread+"/resolve", reply, 409)
	check(call("h", "POST", thread+"/reply", answer, 200), `"version":3`)
	checkEvents(id, "create", "decide")
	stored, err := s.In("w").Get(context.Background(), "w", ThreadID(id))
	if err != nil || len(stored.Entries) != 3 || len(stored.Answers) != 1 || stored.Answers[0].Assurance != Direct {
		t.Fatal(stored, err)
	}

	for _, preset := range []struct{ key, fields string }{
		{"options", `"options":[{"label":"Yes","value":"yes"},{"label":"No","value":"no"}]`},
		{"recommendation", `"recommendation":"No"`},
	} {
		id := ask(fmt.Sprintf(`{"title":"Migrate?","idempotency_key":"%s",%s}`, preset.key, preset.fields))
		thread := inbox + "/" + id
		const question = `{"body":"Which database do you mean?","request_key":"clarify"}`
		check(call("h", "POST", thread+"/reply", question, 200), `"kind":"message"`, `"body":"Which database do you mean?"`, `"status":"open"`, `"has_open_proposal":true`, `"mailbox":"inbox"`)
		check(call("h", "POST", thread+"/decide", `{"response_text":"No","version":2,"request_key":"pick"}`, 200), `"status":"answered"`, `"chosen_text":"No"`, `"assurance":"direct"`)
		checkEvents(id, "create", "reply", "decide")
	}

	for _, witnessed := range []bool{false, true} {
		id := ask(fmt.Sprintf(`{"title":"Ship?","idempotency_key":"relay-%t","options":[{"label":"No","value":"no"}]}`, witnessed))
		path := "/v2/w/asks/" + id
		thread := inbox + "/" + id
		call("a", "POST", path+"/relay", `{"answer":"Yes","evidence":"chat"}`, 200)
		kinds := []string{"create", "relay"}
		level := "relayed"
		if witnessed {
			call("b", "POST", path+"/witness", "{}", 200)
			kinds = append(kinds, "witness")
			level = "witnessed"
		}
		check(call("h", "GET", inbox, "", 200), `"inbox":1`, `"has_open_proposal":true`, `"open_inbox_item_id":"`+id+`"`)
		check(call("h", "GET", thread, "", 200), `"status":"open"`, `"can_correct":true`, `"assurance":"`+level+`"`)
		choice := fmt.Sprintf(`{"response_text":"No","version":%d,"request_key":"pick"}`, len(kinds))
		for range 2 {
			check(call("h", "POST", thread+"/decide", choice, 200), `"status":"answered"`, `"has_open_proposal":false`, `"chosen_text":"No"`, `"assurance":"direct"`)
		}
		call("h", "POST", thread+"/decide", strings.Replace(choice, "No", "Yes", 1), 409)
		checkEvents(id, append(kinds, "answer.corrected")...)
	}

	bad := call("a", "PUT", "/v2/w/dashboards/bad-report", `{"generation":1,"report":{"kind":"anx.visual-report","schema_version":1,"title":"Bad","summary":"Bad","generated_at":"2026-12-27T00:00:00Z","projects":[],"sources":[],"panels":[]}}`, 400)
	check(bad, `"error":"Bad Request"`, `"details":[`, `projects`)
}

func TestTimelineTailKeepsProposalAndCaps(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	ctx := context.Background()
	r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"fat","title":"Fat timeline?","options":[{"label":"Yes","value":"yes"},{"label":"No","value":"no"}]}`, 200))
	humanScope := s.ForHuman("h", []WorkspaceID{"w"})
	for i := 1; i <= 120; i++ {
		if _, err := humanScope.Apply(ctx, r.ID, Event{Kind: "note", Body: fmt.Sprintf("note-%03d", i)}); err != nil {
			t.Fatal(err)
		}
	}

	type detailResp struct {
		EntriesTruncated bool `json:"entries_truncated"`
		Entries          []struct {
			ID    string `json:"id"`
			Kind  string `json:"kind"`
			Title string `json:"title"`
			Body  string `json:"body"`
		} `json:"entries"`
	}

	threadPath := "/v2/w/inbox/threads/" + string(r.ID)
	getResp := parseJSON[detailResp](t, call("h", "GET", threadPath, "", 200))
	if !getResp.EntriesTruncated {
		t.Fatal("expected entries_truncated=true on GET")
	}
	if len(getResp.Entries) > 101 || len(getResp.Entries) < 2 {
		t.Fatalf("unexpected entry count: %d", len(getResp.Entries))
	}
	if getResp.Entries[0].Kind != "proposal" || getResp.Entries[0].Title != "Fat timeline?" || getResp.Entries[0].ID != string(r.ID)+":0" {
		t.Fatalf("first entry should be pinned proposal, got %+v", getResp.Entries[0])
	}
	last := getResp.Entries[len(getResp.Entries)-1]
	if last.Body != "note-120" || last.ID != fmt.Sprintf("%s:%d", r.ID, 120) {
		t.Fatalf("last entry should be note-120 with seq-based id, got %+v", last)
	}
	for _, e := range getResp.Entries {
		if e.Body == "note-005" {
			t.Fatal("middle note-005 should not be in the tail page")
		}
	}

	// POST action also returns the capped tail including the new note and pinned proposal.
	postResp := parseJSON[detailResp](t, call("h", "POST", threadPath+"/note", `{"body":"note-121"}`, 200))
	if !postResp.EntriesTruncated || len(postResp.Entries) > 101 {
		t.Fatalf("POST tail not capped: truncated=%v len=%d", postResp.EntriesTruncated, len(postResp.Entries))
	}
	if postResp.Entries[0].Kind != "proposal" || postResp.Entries[len(postResp.Entries)-1].Body != "note-121" {
		t.Fatalf("POST tail missing proposal or latest note: first=%+v last=%+v", postResp.Entries[0], postResp.Entries[len(postResp.Entries)-1])
	}

	// Agent GET /asks/{id} also caps the timeline.
	agentResp := parseJSON[detailResp](t, call("a", "GET", "/v2/w/asks/"+string(r.ID), "", 200))
	if !agentResp.EntriesTruncated || len(agentResp.Entries) > 101 || agentResp.Entries[0].Kind != "proposal" {
		t.Fatalf("agent GET not capped: truncated=%v len=%d", agentResp.EntriesTruncated, len(agentResp.Entries))
	}

	// Paging older entries with entries_before returns earlier notes and omits the latest.
	// Oldest tail entry on postResp (index 1, right after pinned seq 1) is seq 23 (note-022).
	older := parseJSON[detailResp](t, call("h", "GET", fmt.Sprintf("%s?entries_before=%d", threadPath, 23), "", 200))
	if older.EntriesTruncated {
		t.Fatal("expected final older page not to be truncated")
	}
	var sawMiddle, sawLatest bool
	for _, e := range older.Entries {
		if e.Body == "note-005" {
			sawMiddle = true
		}
		if e.Body == "note-121" {
			sawLatest = true
		}
	}
	if !sawMiddle || sawLatest {
		t.Fatalf("older page mismatch: sawMiddle=%v sawLatest=%v", sawMiddle, sawLatest)
	}
	call("h", "GET", threadPath+"?entries_before=-1", "", 400)

	// Header loads the projection without entries.
	hdr, err := s.In("w").Header(ctx, "w", r.ID)
	if err != nil || hdr.ID != r.ID || hdr.Version != 122 || len(hdr.Entries) != 0 {
		t.Fatalf("Header mismatch: %+v err=%v", hdr, err)
	}
}

func TestDeliveryAckBindsAttemptAndRelayRequestKey(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	var receipt Receipt
	if err := json.Unmarshal([]byte(call("a", "POST", "/v2/w/asks", `{"title":"Ack test","idempotency_key":"ack-1"}`, 200)), &receipt); err != nil {
		t.Fatal(err)
	}
	type claimResp struct {
		Delivery *OutboxEvent `json:"delivery"`
	}
	var c1 claimResp
	if err := json.Unmarshal([]byte(call("a", "POST", "/v2/w/deliveries/claim", "", 200)), &c1); err != nil || c1.Delivery == nil || c1.Delivery.Attempts != 1 {
		t.Fatalf("first claim: %+v err=%v", c1, err)
	}
	// Expire the first lease so a second claim advances attempts to 2.
	past := time.Now().Add(-time.Minute).UnixNano()
	if _, err := s.db.Exec("UPDATE desk_deliveries SET next_attempt_at=?, lease_until=? WHERE workspace_id='w' AND id=?", past, past, c1.Delivery.DeliveryID); err != nil {
		t.Fatal(err)
	}
	var c2 claimResp
	if err := json.Unmarshal([]byte(call("a", "POST", "/v2/w/deliveries/claim", "", 200)), &c2); err != nil || c2.Delivery == nil || c2.Delivery.Attempts != 2 {
		t.Fatalf("second claim: %+v err=%v", c2, err)
	}
	ackPath := "/v2/w/deliveries/" + c2.Delivery.DeliveryID + "/ack"
	// Empty / missing attempts is 400.
	call("a", "POST", ackPath, "", 400)
	call("a", "POST", ackPath, `{}`, 400)
	// Stale attempt 1 is 409 and must leave attempt 2 delivered.
	call("a", "POST", ackPath, `{"attempts":1}`, 409)
	var status string
	if err := s.db.QueryRow("SELECT status FROM desk_deliveries WHERE workspace_id='w' AND id=?", c2.Delivery.DeliveryID).Scan(&status); err != nil || status != string(Delivered) {
		t.Fatalf("after stale ack status=%q err=%v", status, err)
	}
	// Current attempt 2 succeeds idempotently twice.
	call("a", "POST", ackPath, `{"attempts":2}`, 200)
	call("a", "POST", ackPath, `{"attempts":2}`, 200)

	// Relay with request_key replays idempotently instead of returning 409.
	relayPath := "/v2/w/asks/" + string(receipt.ID) + "/relay"
	call("a", "POST", relayPath, `{"answer":"Approved","evidence":"chat","request_key":"rk-relay-1"}`, 200)
	call("a", "POST", relayPath, `{"answer":"Approved","evidence":"chat","request_key":"rk-relay-1"}`, 200)
}
