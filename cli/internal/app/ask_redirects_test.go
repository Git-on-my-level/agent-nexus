package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAskReportsCoreRedirects(t *testing.T) {
	for name, tc := range map[string]struct {
		response string
		want     []string
	}{
		"repeat":            {`{"deduplicated":true,"event":{"id":"open-1","payload":{"title":"Rerun?"}}}`, []string{"event:open-1", "ask_already_open"}},
		"answered repeat":   {`{"deduplicated":true,"event":{"id":"ask-1","payload":{"title":"Rerun?"}},"response":{"id":"ans-1","payload":{"response_text":"Ship it"}}}`, []string{"event:ask-1", `"status":"answered"`, `"answer":"Ship it"`, "ask_already_answered"}},
		"ruling":            {`{"answered_by_ruling":true,"ruling":{"ref":"ruling:r1","kind":"answer","answer":"Yes, rerun freely"}}`, []string{"Yes, rerun freely", "ask_covered_by_ruling", "ruling:r1"}},
		"not a decision":    {`{"redirected":"tell","ruling":{"ref":"ruling:r2","kind":"not_a_decision"},"event":{"id":"fyi-1"}}`, []string{"ask_not_a_decision", "posted as a tell"}},
		"too few choices":   {`{"redirected":"tell","event":{"id":"fyi-1","type":"message_posted"}}`, []string{"ask_needs_two_choices", "Posted as a tell, not an ask", "asks need at least two choices", "Re-run with --alt", "to ask for a decision"}},
		"filed with intent": {`{"event":{"id":"new-1","thread_id":"thread-1"}}`, []string{"event:new-1"}},
	} {
		t.Run(name, func(t *testing.T) {
			var payload map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/cards/"):
					fmt.Fprint(w, `{"card":{"id":"c1","ref":"card:task","thread_id":"thread-1"}}`)
				case r.Method == http.MethodGet && r.URL.Path == "/rulings":
					fmt.Fprint(w, `{"rulings":[{"ref":"ruling:r9","kind":"answer","question":"Rerun the export diagnostic twice?","answer":"Once is enough","active":true}]}`)
				case r.Method == http.MethodPost && r.URL.Path == "/events":
					var input map[string]any
					_ = json.NewDecoder(r.Body).Decode(&input)
					payload = asMap(asMap(input["event"])["payload"])
					fmt.Fprint(w, tc.response)
				default:
					fmt.Fprint(w, `{"events":[],"your_asks":[],"decisions":[]}`)
				}
			}))
			defer server.Close()
			home := t.TempDir()
			writeDerivedAgentFixture(t, home, "agent-a", `{"agent":"agent-a","username":"agent.alpha","actor_id":"actor_asker","access_token":"token-a","access_token_expires_at":"2099-01-01T00:00:00Z"}`)
			raw := runCLIForTest(t, home, map[string]string{}, nil, []string{
				"--json", "--base-url", server.URL, "--as", "agent-a",
				"ask", "Rerun the export diagnostic?", "--subject-ref", "card:task", "--again", "--irreversible", "--cost", "$40 of compute",
				"--situation", "The diagnostic reads counts only and changes nothing in the export.", "--impact", "The serializer work waits on each rerun until someone approves it.", "--why", "It is read-only and cheap.", "--recommend", "Yes, rerun it",
			})
			assertEnvelopeOK(t, raw)
			for _, want := range tc.want {
				if !strings.Contains(raw, want) {
					t.Errorf("output lacks %q: %s", want, raw)
				}
			}
			stakes := asMap(payload["stakes"])
			if payload["again"] != true || stakes["irreversible"] != true || stakes["cost"] != "$40 of compute" {
				t.Errorf("payload intent=%v stakes=%v", payload["again"], stakes)
			}
		})
	}
}

func TestTellPostsAnFYIAndRulingsListReads(t *testing.T) {
	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/cards/"):
			fmt.Fprint(w, `{"card":{"id":"c1","ref":"card:support","thread_id":"thread-1"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/rulings":
			fmt.Fprint(w, `{"source_revision":"fixture","rulings":[{"ruling_id":"R-20261015-01","ref":"ruling:R-20261015-01","kind":"operating","question":"Rerun?","body":"Yes","scope":"workspace","topic":"diagnostic","status":"active","uses":3,"active":true},{"ruling_id":"R-20261015-02","ref":"ruling:R-20261015-02","kind":"operating","question":"Digest 1","body":"File this as a tell.","scope":"workspace","topic":"diagnostic","status":"active","uses":1,"active":true}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/events":
			var input map[string]any
			_ = json.NewDecoder(r.Body).Decode(&input)
			payload = asMap(asMap(input["event"])["payload"])
			fmt.Fprint(w, `{"event":{"id":"fyi-1","thread_id":"thread-1"}}`)
		default:
			fmt.Fprint(w, `{}`)
		}
	}))
	defer server.Close()
	home := t.TempDir()
	writeDerivedAgentFixture(t, home, "agent-a", `{"agent":"agent-a","username":"agent.alpha","actor_id":"actor_asker","access_token":"token-a","access_token_expires_at":"2099-01-01T00:00:00Z"}`)
	raw := runCLIForTest(t, home, map[string]string{}, nil, []string{"--json", "--base-url", server.URL, "--as", "agent-a", "tell", "card:support", "Nightly backlog: 3 of 41 tickets older than a week", "--body", "Same as yesterday."})
	assertEnvelopeOK(t, raw)
	if payload["kind"] != "fyi" || payload["title"] != "Nightly backlog: 3 of 41 tickets older than a week" || !strings.Contains(raw, "event:fyi-1") {
		t.Fatalf("payload=%v output=%s", payload, raw)
	}
	text := runCLIForTest(t, home, map[string]string{}, nil, []string{"--text", "--base-url", server.URL, "--as", "agent-a", "rulings", "list"})
	for _, want := range []string{`R-20261015-01  "Rerun?" · active · workspace/diagnostic`, `R-20261015-02  "Digest 1"`} {
		if !strings.Contains(text, want) {
			t.Errorf("rulings list lacks %q: %s", want, text)
		}
	}
	for _, bad := range [][]string{{"tell", "card:support"}, {"tell", "card:support", "two\nlines"}, {"rulings"}} {
		if out := runCLIForTestJSONError(t, home, map[string]string{}, append([]string{"--json", "--base-url", server.URL, "--as", "agent-a"}, bad...)); !strings.Contains(out, "usage:") && !strings.Contains(out, "one line") {
			t.Errorf("%v should be a usage error: %s", bad, out)
		}
	}
}

func TestAskTooFewChoicesPrintsNotice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/cards/"):
			fmt.Fprint(w, `{"card":{"id":"c1","ref":"card:task","thread_id":"thread-1"}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/events":
			fmt.Fprint(w, `{"redirected":"tell","event":{"id":"fyi-1","type":"message_posted"}}`)
		default:
			fmt.Fprint(w, `{"events":[],"your_asks":[],"decisions":[]}`)
		}
	}))
	defer server.Close()
	home := t.TempDir()
	writeDerivedAgentFixture(t, home, "agent-a", `{"agent":"agent-a","username":"agent.alpha","actor_id":"actor_asker","access_token":"token-a","access_token_expires_at":"2099-01-01T00:00:00Z"}`)
	args := []string{
		"--base-url", server.URL, "--as", "agent-a",
		"ask", "Rerun the export diagnostic?", "--subject-ref", "card:task",
		"--situation", "The diagnostic reads counts only and changes nothing in the export.",
		"--impact", "The serializer work waits on each rerun until someone approves it.",
		"--why", "It is read-only and cheap.", "--recommend", "Yes, rerun it",
	}
	text := runCLIForTest(t, home, map[string]string{}, nil, args)
	for _, want := range []string{"ask_needs_two_choices", "Posted as a tell, not an ask", "asks need at least two choices", "Re-run with --alt", "to ask for a decision"} {
		if !strings.Contains(text, want) {
			t.Fatalf("text output lacks %q: %s", want, text)
		}
	}
	raw := runCLIForTest(t, home, map[string]string{}, nil, append([]string{"--json"}, args...))
	assertEnvelopeOK(t, raw)
	for _, want := range []string{"ask_needs_two_choices", "Posted as a tell, not an ask", "asks need at least two choices", "Re-run with --alt", "to ask for a decision"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("json output lacks %q: %s", want, raw)
		}
	}
}
