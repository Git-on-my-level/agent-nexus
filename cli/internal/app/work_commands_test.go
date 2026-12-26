package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"agent-nexus-cli/internal/registry"
)

func TestWorkUsageBeforeProfileResolution(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"one", "two"} {
		writeDerivedAgentFixture(t, home, name, `{"agent":"`+name+`","base_url":"http://127.0.0.1:1","access_token":"fixture","access_token_expires_at":"2099-01-01T00:00:00Z"}`)
	}
	for _, tc := range []struct {
		args []string
		code string
	}{
		{[]string{"work", "list", "--nonsense"}, "invalid_flags"},
		{[]string{"work", "list", "--limit", "0"}, "invalid_request"},
		{[]string{"work", "list", "--limit", "abc"}, "invalid_flags"},
		{[]string{"work", "get"}, "invalid_request"},
		{[]string{"report", "render"}, "invalid_request"},
		{[]string{"report", "render", "dashboard", "--sql", "x"}, "invalid_flags"},
		{[]string{"work", "get", "first", "second"}, "invalid_args"},
		{[]string{"work", "get", "../decisions"}, "invalid_request"},
		{[]string{"work", "get", "id", "--work-id", "other"}, "invalid_request"},
		{[]string{"sessions", "register"}, "invalid_request"},
		{[]string{"sessions", "get", "../private"}, "invalid_request"},
		{[]string{"work", "participants", "register", "card:launch"}, "invalid_request"},
		{[]string{"work", "participants", "list", "card:launch", "--limit", "0"}, "invalid_request"},
		{[]string{"work", "invent"}, "unknown_subcommand"},
		{[]string{"work", "observations", "submit"}, "invalid_request"},
		{[]string{"work", "observations", "submit", "--workspace-id", "other"}, "invalid_flags"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			a := newTestApp(t)
			a.Stdout = &stdout
			a.Stderr = &stderr
			a.Stdin = strings.NewReader("")
			a.UserHomeDir = func() (string, error) { return home, nil }
			a.ReadFile = os.ReadFile
			a.Getenv = func(string) string { return "" }
			if got := a.Run(append([]string{"--json"}, tc.args...)); got != 2 {
				t.Errorf("exit=%d want 2: %s", got, stderr.String())
			}
			payload := assertEnvelopeError(t, stderr.String())
			if got := asMap(payload["error"])["code"]; got != tc.code {
				t.Errorf("code=%v want %s: %s", got, tc.code, stdout.String())
			}
		})
	}
}

func TestWorkHelpOffline(t *testing.T) {
	for _, args := range [][]string{{"help", "work"}, {"work", "list", "--help"}, {"work", "observations", "submit", "--help"}, {"sessions", "register", "--help"}, {"work", "participants", "register", "--help"}, {"host", "discover", "--help"}} {
		payload := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, append([]string{"--json"}, args...)))
		raw, _ := json.Marshal(payload["result"])
		if !strings.Contains(string(raw), "anx ") {
			t.Errorf("missing useful help: %s", raw)
		}
	}
}

func TestWorkListBoardFlagShowsRepairCommandBeforeProfileResolution(t *testing.T) {
	var stdout, stderr bytes.Buffer
	a := newTestApp(t)
	a.Stdout = &stdout
	a.Stderr = &stderr
	a.Stdin = strings.NewReader("")
	a.UserHomeDir = func() (string, error) { return t.TempDir(), nil }
	a.ReadFile = os.ReadFile
	a.Getenv = func(string) string { return "" }
	if got := a.Run([]string{"--json", "work", "list", "--board", "board:launch"}); got != 2 {
		t.Fatalf("exit=%d want 2: %s", got, stderr.String())
	}
	payload := assertEnvelopeError(t, stderr.String())
	err := asMap(payload["error"])
	if got := anyStringValue(err["code"]); got != "invalid_flags" {
		t.Fatalf("code=%q want invalid_flags: %s", got, stdout.String())
	}
	if got := anyStringValue(err["message"]); !strings.Contains(got, "anx boards cards list --board <board-ref>") {
		t.Fatalf("repair hint missing from error: %s", stdout.String())
	}
}

func TestWorkRequestsUseCentralAPI(t *testing.T) {
	for _, tc := range []struct {
		args                                []string
		method, path, query, body, response string
	}{
		{[]string{"work", "list", "--project-ref", "topic:launch", "--source", "github", "--owner", "actor:dev", "--phase", "review", "--freshness", "stale", "--limit", "2", "--cursor", "opaque+cursor"}, "GET", "/work", "cursor=opaque%2Bcursor&freshness=stale&limit=2&owner=actor%3Adev&phase=review&project_ref=topic%3Alaunch&source=github", "", `{"work":[],"next_cursor":"next"}`},
		{[]string{"report", "render", "document:dashboard"}, "GET", "/docs/document:dashboard/report", "", "", `{"observed_at":"2026-10-04T00:00:00Z","panels":[]}`},
		{[]string{"work", "get", "card:launch"}, "GET", "/work/card:launch", "", "", `{"work":{"ref":"card:launch","phase":"unknown"}}`},
		{[]string{"work", "observations", "list", "card:launch", "--limit", "1", "--cursor", "next"}, "GET", "/work/card:launch/observations", "cursor=next&limit=1", "", `{"observations":[],"next_cursor":"older"}`},
		{[]string{"work", "observations", "submit", "card:launch", "--from-file", "-"}, "POST", "/work/card:launch/observations", "", `{"observation":{"idempotency_key":"report-1","reader_id":"reader","reader_revision":"v1","observed_at":"2026-09-08T00:00:00Z","status":"reported","facts":{},"evidence":[]}}`, `{"duplicate":true,"observation":{"id":"obs-1"},"work":{"ref":"card:launch"}}`},
		{[]string{"work", "refresh", "request", "card:launch"}, "POST", "/work/card:launch/refresh", "", `{}`, `{"refresh":{"state":"queued"}}`},
		{[]string{"work", "refresh", "get", "card:launch"}, "GET", "/work/card:launch/refresh", "", "", `{"refresh":{"state":"failed","last_error":"unavailable"}}`},
		{[]string{"work", "capabilities"}, "GET", "/work/capabilities", "", "", `{"capabilities":{"refresh":false}}`},
		{[]string{"sessions", "register", "--from-file", "-"}, "POST", "/sessions", "", `{"provider":"custom","native_session_id":"opaque","sequence":1,"activity":"idle","capabilities":{"resume":"unknown","history":"unsupported","logs":"unknown"}}`, `{"session":{"session_id":"session-1","provider":"custom","activity":"idle","sequence":1}}`},
		{[]string{"sessions", "get", "session-1"}, "GET", "/sessions/session-1", "", "", `{"session":{"session_id":"session-1","provider":"custom","activity":"idle","sequence":1}}`},
		{[]string{"work", "participants", "register", "card:launch", "--from-file", "-"}, "POST", "/work/card:launch/participants", "", `{"session_id":"session-1","sequence":1,"activity":"active"}`, `{"participant":{"participant_id":"participant-1","agent_id":"agent-1","activity":"active","sequence":1}}`},
		{[]string{"work", "participants", "list", "card:launch", "--limit", "2", "--cursor", "next+page"}, "GET", "/work/card:launch/participants", "cursor=next%2Bpage&limit=2", "", `{"participants":[{"participant_id":"participant-1","agent_id":"agent-1","activity":"idle","sequence":1}],"next_cursor":"page2"}`},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/meta/handshake" {
					// Best-effort web_url decoration; the mock reports none.
					http.NotFound(w, r)
					return
				}
				calls++
				if r.Method != tc.method || r.URL.Path != tc.path || r.URL.RawQuery != tc.query {
					t.Errorf("request=%s %s, want %s %s?%s", r.Method, r.URL, tc.method, tc.path, tc.query)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer fixture-token" {
					t.Errorf("auth=%q", got)
				}
				body, _ := io.ReadAll(r.Body)
				if tc.body == "" {
					if len(body) > 0 {
						t.Errorf("unexpected body %s", body)
					}
				} else {
					var got, want any
					_ = json.Unmarshal(body, &got)
					_ = json.Unmarshal([]byte(tc.body), &want)
					g, _ := json.Marshal(got)
					w, _ := json.Marshal(want)
					if string(g) != string(w) {
						t.Errorf("body=%s want %s", g, w)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.response)
			}))
			defer server.Close()
			result := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), map[string]string{"ANX_ACCESS_TOKEN": "fixture-token"}, strings.NewReader(tc.body), append([]string{"--json", "--base-url", server.URL}, tc.args...)))
			if calls != 1 {
				t.Errorf("calls=%d", calls)
			}
			// Pages and summary rows say so inside the result.
			data := asMap(result["result"])
			if (data["truncated"] == true) != (data["next_cursor"] != nil) {
				t.Errorf("a partial page must be marked: %v", data)
			}
			delete(data, "truncated")
			delete(data, "view")
			got, _ := json.Marshal(data)
			var want any
			_ = json.Unmarshal([]byte(tc.response), &want)
			w, _ := json.Marshal(want)
			if string(got) != string(w) {
				t.Errorf("payload=%s want %s", got, w)
			}
		})
	}
}

func TestWorkContextReadOnlyAndFreshnessHonest(t *testing.T) {
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/meta/handshake" {
			http.NotFound(w, r)
			return
		}
		calls = append(calls, r.URL.RequestURI())
		if r.Method != "GET" {
			t.Errorf("read triggered %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/work/card:launch":
			io.WriteString(w, `{"work":{"ref":"card:launch","phase":"done","freshness":{"status":"error","last_observed_at":"2026-01-01T00:00:00Z"},"executions":[{"result_ref":"artifact:build"}],"latest_observation":{"status":"uncertain"}}}`)
		case "/work/card:launch/observations":
			io.WriteString(w, `{"observations":[{"status":"error"}],"next_cursor":"older"}`)
		case "/work/card:launch/refresh":
			io.WriteString(w, `{"refresh":{"state":"failed","last_error":"reader unavailable"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	payload := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "context", "card:launch", "--limit", "1", "--cursor", "page"}))
	body := asMap(payload["result"])
	if got := asMap(body["observations"])["next_cursor"]; got != "older" {
		t.Errorf("pagination lost: %v", body)
	}
	if got := asMap(body["refresh"])["state"]; got != "failed" {
		t.Errorf("failure lost: %v", body)
	}
	if len(calls) != 3 || calls[1] != "/work/card:launch/observations?cursor=page&limit=1" {
		t.Errorf("requests=%v", calls)
	}
	calls = nil
	payload = assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "work", "freshness", "card:launch"}))
	body = asMap(payload["result"])
	if got := asMap(body["freshness"])["status"]; got != "error" {
		t.Errorf("freshness=%v", body)
	}
	if len(calls) != 1 {
		t.Errorf("freshness calls=%v", calls)
	}
}

func TestWorkRemoteErrorsAndInvalidBodies(t *testing.T) {
	for _, status := range []int{401, 403, 404, 409, 429, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				io.WriteString(w, `{"error":{"code":"scope_denied","message":"fixture denial","details":{"workspace":"other"}}}`)
			}))
			defer server.Close()
			payload := assertEnvelopeError(t, runCLIForTest(t, t.TempDir(), map[string]string{"ANX_ACCESS_TOKEN": "fixture"}, strings.NewReader(`{"observation":{}}`), []string{"--json", "--base-url", server.URL, "work", "observations", "submit", "card:launch", "--from-file", "-"}))
			if machineEnvelopeCommandID(payload) != "work.observations.submit" {
				t.Errorf("identity lost: %v", payload)
			}
			if !strings.Contains(fmt.Sprint(payload["error"]), "fixture denial") {
				t.Errorf("remote failure lost: %v", payload)
			}
			if calls != 1 {
				t.Errorf("unexpected write retry: %d", calls)
			}
		})
	}
	for _, body := range []string{"", `null`, `[]`, `{"observation":{}} {}`, `{"observation":`} {
		result := assertEnvelopeError(t, runCLIForTest(t, t.TempDir(), nil, strings.NewReader(body), []string{"--json", "--base-url", "http://127.0.0.1:1", "work", "observations", "submit", "card:launch", "--from-file", "-"}))
		if code := asMap(result["error"])["code"]; code != "invalid_json" {
			t.Errorf("body %q code=%v", body, code)
		}
	}
}

func TestWorkMetadataDocsAreDiscoverable(t *testing.T) {
	for _, topic := range []string{"work", "work observations submit"} {
		payload := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "debug", "meta", "doc", topic}))
		if !strings.Contains(fmt.Sprint(payload), "anx ") {
			t.Errorf("missing actionable help %s: %v", topic, payload)
		}
	}
}

func TestWorkGroupHelpDoesNotRequireProfileSelection(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"one", "two"} {
		writeDerivedAgentFixture(t, home, name, `{"agent":"`+name+`","base_url":"http://127.0.0.1:1","access_token":"fixture"}`)
	}
	for _, args := range [][]string{{"work"}, {"work", "observations"}, {"work", "refresh"}} {
		assertEnvelopeOK(t, runCLIForTest(t, home, nil, nil, append([]string{"--json"}, args...)))
	}
}

func TestWorkRejectsNonObjectSuccessResponse(t *testing.T) {
	for _, body := range []string{`<html>proxy login</html>`, `null`, `[]`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) }))
		payload := assertEnvelopeError(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "work", "capabilities"}))
		if asMap(payload["error"])["code"] != "invalid_response" {
			t.Errorf("not a protocol error: %v", payload)
		}
		server.Close()
	}
}

func TestWorkTextKeepsPaginationAndReceiptUncertainty(t *testing.T) {
	work := formatWorkCommandText("work list", map[string]any{"work": []any{map[string]any{"ref": "card:example", "title": "Synthetic", "phase": "done", "freshness": map[string]any{"status": "unknown"}}}, "next_cursor": "next"})
	if !strings.Contains(work, "card:example") || !strings.Contains(work, "freshness=unknown") || !strings.Contains(work, "next_cursor: next") {
		t.Errorf("lost work semantics: %s", work)
	}
	errored := formatWorkCommandText("work list", map[string]any{"work": []any{map[string]any{"ref": "card:launch", "title": "Tracked", "phase": "review", "source": map[string]any{"authority": "github"}, "freshness": map[string]any{"status": "error", "last_error": map[string]any{"code": "policy_denied", "message": "Generated reader has no active version"}}, "refresh": map[string]any{"state": "failed", "last_error": map[string]any{"code": "policy_denied", "message": "Generated reader has no active version"}}}}})
	if !strings.Contains(errored, "freshness=error") || !strings.Contains(errored, "last_error=policy_denied: Generated reader has no active version") {
		t.Fatalf("list hid refresh error: %s", errored)
	}
	got := formatWorkCommandText("work get", map[string]any{"work": map[string]any{"ref": "card:launch", "title": "Tracked", "phase": "review", "source": map[string]any{"authority": "github"}, "freshness": map[string]any{"status": "error", "last_error": map[string]any{"code": "rate_limited", "message": "GitHub rate limit reached; next attempt at 2026-09-13T05:00:00Z"}}, "refresh": map[string]any{"state": "failed", "last_error": map[string]any{"code": "rate_limited", "message": "GitHub rate limit reached; next attempt at 2026-09-13T05:00:00Z"}}}})
	if !strings.Contains(got, "last_error=rate_limited: GitHub rate limit reached") {
		t.Fatalf("get hid refresh error: %s", got)
	}
}

func TestWorkCommandDispatchCoversRegistry(t *testing.T) {
	meta, err := registry.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range meta.Commands {
		path := strings.TrimSpace(cmd.CLIPath)
		if !strings.HasPrefix(path, "work ") && !strings.HasPrefix(path, "sessions ") {
			continue
		}
		runtimePath := runtimePathFromRegistryPath(path)
		if isWorkTreeCommand(strings.Fields(runtimePath)) {
			continue
		}
		if _, ok := workCommands[runtimePath]; !ok {
			t.Errorf("registry command %s (%s) missing from workCommands as %q", cmd.CommandID, path, runtimePath)
		}
	}
}
