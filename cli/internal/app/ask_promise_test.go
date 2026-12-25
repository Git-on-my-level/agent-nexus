package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func askDryRun(t *testing.T, extra ...string) map[string]any {
	t.Helper()
	args := append([]string{"--json", "ask", "Accept?", "--body", "Context", "--situation", "A launch decision is waiting.", "--impact", "The team cannot finish until we choose.", "--why", "This is the quickest safe approach.", "--recommend", "Accept", "--subject-ref", "card:launch", "--thread-id", "thr1", "--dry-run"}, extra...)
	return assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, args))
}

func TestAskByBlocksPriorityPayload(t *testing.T) {
	doc := askDryRun(t, "--by", "2026-10-20", "--blocks", "card:report", "--blocks", "card:dashboard", "--priority", "p1")
	payload := asMap(asMap(asMap(asMap(doc["result"])["body"])["event"])["payload"])
	if payload["by"] != "2026-10-20" || payload["priority"] != "p1" {
		t.Fatalf("payload=%#v", payload)
	}
	if blocks := stringList(payload["blocks"]); len(blocks) != 2 || blocks[0] != "card:report" {
		t.Fatalf("blocks=%#v", payload["blocks"])
	}
}

// Word spellings stay accepted on input for older scripts, and are sent as the
// canonical p0..p3 value so every reader ranks them the same way.
func TestAskTopicAndDefaultPayload(t *testing.T) {
	doc := askDryRun(t, "--topic", "release-policy", "--default", "Accept")
	payload := asMap(asMap(asMap(asMap(doc["result"])["body"])["event"])["payload"])
	if payload["topic"] != "release-policy" || payload["default"] != "Accept" {
		t.Fatalf("payload=%#v", payload)
	}
}

func TestAskPriorityAliasesFoldToCanonical(t *testing.T) {
	for in, want := range map[string]string{"critical": "p0", "urgent": "p0", "High": "p1", "medium": "p2", "normal": "p2", "low": "p3", "P2": "p2"} {
		doc := askDryRun(t, "--priority", in)
		payload := asMap(asMap(asMap(asMap(doc["result"])["body"])["event"])["payload"])
		if payload["priority"] != want {
			t.Fatalf("--priority %s sent %#v, want %q", in, payload["priority"], want)
		}
	}
}

func TestAskMalformedByAndBlocksAreUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		flags []string
		code  string
	}{
		{[]string{"--by", "friday"}, "invalid_by"},
		{[]string{"--blocks", "not a ref"}, "invalid_request"},
		{[]string{"--priority", "asap"}, "invalid_request"},
	} {
		args := append([]string{"--json", "ask", "Accept?", "--body", "Context", "--situation", "A launch decision is waiting.", "--impact", "The team cannot finish until we choose.", "--why", "This is the quickest safe approach.", "--recommend", "Accept", "--subject-ref", "card:launch", "--thread-id", "thr1", "--dry-run"}, tc.flags...)
		payload := assertEnvelopeError(t, runCLIForTest(t, t.TempDir(), nil, nil, args))
		if asMap(payload["error"])["code"] != tc.code {
			t.Fatalf("%v: %#v", tc.flags, payload)
		}
	}
}

func askSubjectServer(t *testing.T, card string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/agents/agent-1":
			fmt.Fprint(w, `{"agent":{"id":"agent-1","actor_id":"actor-1","handle":"worker.host"},"open_asks":[]}`)
		case strings.HasPrefix(r.URL.Path, "/cards/"):
			fmt.Fprint(w, card)
		case r.URL.Path == "/events" && r.Method == http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			var doc map[string]any
			_ = json.Unmarshal(body, &doc)
			fmt.Fprintf(w, `{"event":{"id":%q,"type":"human_attention_requested"}}`, anyString(asMap(doc["event"])["id"]))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestAskWarningOvertakenSubject(t *testing.T) {
	server := askSubjectServer(t, `{"card":{"id":"card-1","ref":"card:labels","thread_id":"thread-1","possibly_moot":{"flagged":true,"reason":"all 2 linked sources are merged"}}}`)
	defer server.Close()
	a, out := dailyTestApp(t, server.URL)
	if exit := a.Run([]string{"--json", "--as", "worker", "ask", "Pick label scheme?", "--body", "Context", "--situation", "A launch decision is waiting.", "--impact", "The team cannot finish until we choose.", "--why", "This is the quickest safe approach.", "--recommend", "Short", "--subject-ref", "card:labels", "--by", "1d"}); exit != 0 {
		t.Fatalf("exit=%d %s", exit, out.String())
	}
	doc := commandDoc(t, a, out)
	msg := warningCodes(doc)["ask_overtaken_subject"]
	if !strings.Contains(msg, "since the subject last moved") || !strings.Contains(msg, "anx ask withdraw event:") || !strings.Contains(msg, "--reason overtaken") {
		t.Fatalf("warnings=%#v", doc["warnings"])
	}
}
