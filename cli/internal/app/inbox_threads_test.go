package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStripThreadRef(t *testing.T) {
	t.Parallel()
	if got := stripThreadRef("thread:launch-plan"); got != "launch-plan" {
		t.Fatalf("strip = %q", got)
	}
	if got := stripThreadRef("THREAD:launch-plan"); got != "launch-plan" {
		t.Fatalf("case strip = %q", got)
	}
	if got := stripThreadRef("launch-plan"); got != "launch-plan" {
		t.Fatalf("bare = %q", got)
	}
}

func TestAskThreadIDStripsThreadPrefix(t *testing.T) {
	t.Parallel()
	raw := runCLIForTest(t, t.TempDir(), nil, nil, []string{
		"--json", "ask", "Accept?",
		"--situation", "A launch decision is waiting.",
		"--impact", "The team cannot finish until we choose.",
		"--why", "This is the quickest safe approach.",
		"--recommend", "Accept",
		"--alt", "Wait",
		"--subject-ref", "card:launch",
		"--thread-id", "thread:launch-plan",
		"--dry-run",
	})
	payload := assertEnvelopeOK(t, raw)
	event := asMap(asMap(asMap(payload["result"])["body"])["event"])
	if got := anyString(event["thread_id"]); got != "launch-plan" {
		t.Fatalf("thread_id = %q, raw=%s", got, raw)
	}
}

func TestInboxThreadCommands(t *testing.T) {
	t.Parallel()
	detail := `{
		"thread": {"thread_id":"thr1","ref":"thread:thr1","subject":"Ship the guard","mailbox":"inbox","turn":"needs_human","owner_agent":{"id":"actor:claude","display":"claude","kind":"agent","host":"m5"}},
		"participants": [{"id":"actor:claude","display":"claude","kind":"agent","host":"m5"},{"id":"actor:human","display":"ada","kind":"human","host":""}],
		"summary_text": "Guard is ready.",
		"context": {"ref":"card:launch","title":"Launch","state":"active"},
		"entries": [
			{"id":"e1","kind":"message","created_at":"2026-12-07T12:00:00Z","actor":{"id":"actor:claude","display":"claude","kind":"agent"},"body":"Ready for review."},
			{"id":"e2","kind":"proposal","created_at":"2026-12-07T12:01:00Z","actor":{"id":"actor:claude","display":"claude","kind":"agent"},"title":"Ship it?","situation":"The guard is green.","recommendation":{"action":"Ship","why":"It is the smallest fix."},"status":"open"},
			{"id":"e3","kind":"decision","created_at":"2026-12-07T12:02:00Z","actor":{"id":"actor:human","display":"ada","kind":"human"},"chosen_text":"Ship","outcome":"approved"},
			{"id":"e4","kind":"system","created_at":"2026-12-07T12:03:00Z","subtype":"inbox_thread_resolved","text":"Resolved."}
		]
	}`
	var gotMethod, gotPath, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.RequestURI()
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/inbox/threads/thr1":
			_, _ = w.Write([]byte(detail))
		case r.Method == http.MethodPost && r.URL.Path == "/inbox/threads/thr1/reply":
			_, _ = w.Write([]byte(detail))
		case r.Method == http.MethodPost && r.URL.Path == "/inbox/threads/thr1/resolve":
			_, _ = w.Write([]byte(detail))
		case r.Method == http.MethodGet && r.URL.Path == "/inbox/threads":
			_, _ = w.Write([]byte(`{"threads":[{"thread_id":"thr1","ref":"thread:thr1","subject":"Ship the guard","mailbox":"waiting","turn":"waiting_on_agent","unread":false,"last_preview":"Ready"}],"counts":{"inbox":1,"waiting":2,"snoozed":0,"done":3},"default_recipient_actor_id":"actor:claude"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/inbox/settings":
			_, _ = w.Write([]byte(`{"default_recipient_actor_id":"actor:claude","updated_at":"2026-12-07T00:00:00Z"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/inbox/settings":
			_, _ = w.Write([]byte(`{"default_recipient_actor_id":null,"updated_at":"2026-12-07T01:00:00Z"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	show := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "--as", "agent-a", "thread", "thread:thr1"}))
	if gotMethod != http.MethodGet || gotPath != "/inbox/threads/thr1" {
		t.Fatalf("show %s %s", gotMethod, gotPath)
	}
	thread := asMap(asMap(show["result"])["thread"])
	if anyString(thread["subject"]) != "Ship the guard" || anyString(thread["mailbox"]) != "inbox" {
		t.Fatalf("show result %#v", show["result"])
	}
	text := runCLIForTest(t, t.TempDir(), nil, nil, []string{"--text", "--base-url", server.URL, "--as", "agent-a", "thread", "thr1"})
	for _, want := range []string{"thread ref=thread:thr1", "subject=\"Ship the guard\"", "mailbox=inbox", "turn=needs_human", "initiative ref=card:launch", "participant id=actor:claude", "timeline kind=message", "Ready for review.", "timeline kind=proposal", "timeline kind=decision", "timeline kind=system", "subtype=inbox_thread_resolved"} {
		if !strings.Contains(text, want) {
			t.Fatalf("text missing %q:\n%s", want, text)
		}
	}

	reply := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "--as", "agent-a", "reply", "thread:thr1", "On it.", "--update", "--to", "actor:claude"}))
	if gotMethod != http.MethodPost || gotPath != "/inbox/threads/thr1/reply" {
		t.Fatalf("reply %s %s", gotMethod, gotPath)
	}
	var posted map[string]any
	if err := json.Unmarshal([]byte(gotBody), &posted); err != nil {
		t.Fatal(err)
	}
	if posted["body"] != "On it." || posted["to_actor_id"] != "actor:claude" || posted["disposition"] != "update" || posted["resolve"] != nil {
		t.Fatalf("reply body %#v", posted)
	}
	if anyString(asMap(asMap(reply["result"])["thread"])["ref"]) != "thread:thr1" {
		t.Fatalf("reply result %#v", reply["result"])
	}

	assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "--as", "agent-a", "reply", "thr1", "Done.", "--resolve"}))
	if gotPath != "/inbox/threads/thr1/reply" || !strings.Contains(gotBody, `"disposition":"resolve"`) {
		t.Fatalf("resolve with message %s body=%s", gotPath, gotBody)
	}

	assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), map[string]string{"ANX_ACCESS_TOKEN": "human"}, nil, []string{"--json", "--base-url", server.URL, "reply", "thr1", "Thanks."}))
	if gotPath != "/inbox/threads/thr1/reply" || gotBody != `{"body":"Thanks."}` {
		t.Fatalf("human reply %s body=%s", gotPath, gotBody)
	}

	assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "--as", "agent-a", "reply", "thr1", "--resolve"}))
	if gotMethod != http.MethodPost || gotPath != "/inbox/threads/thr1/resolve" {
		t.Fatalf("resolve %s %s body=%s", gotMethod, gotPath, gotBody)
	}

	listed := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "--as", "agent-a", "inbox", "list", "--mailbox", "waiting", "--q", "guard"}))
	if gotMethod != http.MethodGet || gotPath != "/inbox/threads?mailbox=waiting&q=guard" {
		t.Fatalf("list %s %s", gotMethod, gotPath)
	}
	threads := asSlice(asMap(listed["result"])["threads"])
	if len(threads) != 1 || anyString(asMap(threads[0])["mailbox"]) != "waiting" {
		t.Fatalf("list result %#v", listed["result"])
	}
	bare := runCLIForTest(t, t.TempDir(), nil, nil, []string{"--text", "--base-url", server.URL, "--as", "agent-a", "inbox", "--mailbox", "inbox"})
	if !strings.Contains(bare, "thread ref=thread:thr1") || !strings.Contains(bare, "counts inbox=1") {
		t.Fatalf("list text:\n%s", bare)
	}
	if gotPath != "/inbox/threads?mailbox=inbox" {
		t.Fatalf("bare inbox path %s", gotPath)
	}

	settings := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "--as", "agent-a", "inbox", "settings"}))
	if gotMethod != http.MethodGet || gotPath != "/inbox/settings" {
		t.Fatalf("settings get %s %s", gotMethod, gotPath)
	}
	if anyString(asMap(settings["result"])["default_recipient_actor_id"]) != "actor:claude" {
		t.Fatalf("settings %#v", settings["result"])
	}
	cleared := runCLIForTest(t, t.TempDir(), nil, nil, []string{"--text", "--base-url", server.URL, "--as", "agent-a", "inbox", "settings", "--default-recipient", "none"})
	if gotMethod != http.MethodPut || gotPath != "/inbox/settings" {
		t.Fatalf("settings put %s %s", gotMethod, gotPath)
	}
	if !strings.Contains(gotBody, `"default_recipient_actor_id":null`) {
		t.Fatalf("settings body %s", gotBody)
	}
	if !strings.Contains(cleared, "default_recipient=none") {
		t.Fatalf("settings text %s", cleared)
	}
}

func TestInboxThreadUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"--json", "thread"},
		{"--json", "reply"},
		{"--json", "reply", "thread:thr1"},
		{"--json", "inbox", "--mailbox", "later"},
	} {
		payload := assertEnvelopeError(t, runCLIForTest(t, t.TempDir(), nil, nil, args))
		if asMap(payload["error"])["code"] == "" {
			t.Fatalf("missing usage error for %v: %#v", args, payload)
		}
	}
}

func TestInboxAgentReplyRequiresOneDisposition(t *testing.T) {
	t.Parallel()
	for _, flags := range [][]string{nil, {"--update", "--ask"}, {"--resolve", "--update"}, {"--ask", "--ask"}} {
		args := append([]string{"--json", "--as", "agent-a", "reply", "thread:thr1", "Working on it."}, flags...)
		result := assertEnvelopeError(t, runCLIForTest(t, t.TempDir(), nil, nil, args))
		e := asMap(result["error"])
		if e["code"] != "invalid_flags" || !strings.Contains(anyString(e["message"]), "exactly one of --ask (need input), --update (progress), or --resolve (done)") {
			t.Fatalf("flags %v: %#v", flags, result)
		}
	}
}
