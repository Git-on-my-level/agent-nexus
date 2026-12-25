// The agent-facing contract every command shares: help is raw text and never
// acts, output is one compact JSON line, errors are one short line on stderr.

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"agent-nexus-cli/internal/output"
)

// runContract runs argv against server exactly as a shell would, without the
// verbose errors other tests turn on.
func runContract(t *testing.T, server *httptest.Server, args ...string) (int, string, string) {
	t.Helper()
	home := t.TempDir()
	var stdout, stderr bytes.Buffer
	a := newTestAppWithHome(home)
	a.verboseErrors = false
	a.Stdin, a.Stdout, a.Stderr = strings.NewReader(""), &stdout, &stderr
	a.StdinIsTTY = func() bool { return false }
	env := map[string]string{"HOME": home, "ANX_ACCESS_TOKEN": "fixture"}
	if server != nil {
		env["ANX_BASE_URL"] = server.URL
	}
	a.Getenv = func(key string) string { return env[key] }
	code := a.Run(args)
	return code, stdout.String(), stderr.String()
}

func countingServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if handler != nil {
			handler(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server, &calls
}

func TestHelpIsShortRawTextAndNeverActs(t *testing.T) {
	t.Parallel()
	server, calls := countingServer(t, nil)
	check := func(limit int, args ...string) string {
		t.Helper()
		code, stdout, stderr := runContract(t, server, args...)
		if code != 0 || stderr != "" || stdout == "" || len(stdout) > limit {
			t.Fatalf("%v: exit=%d stdout=%d bytes (limit %d) stderr=%q\n%s", args, code, len(stdout), limit, stderr, stdout)
		}
		if strings.Contains(stdout, "help_text") || strings.Contains(stdout, `\n`) || strings.HasPrefix(stdout, "{") {
			t.Fatalf("%v: help is not raw text: %s", args, stdout)
		}
		return stdout
	}
	root := check(2048, "--help")
	for _, args := range [][]string{{"-h"}, {"help"}, {}, {"--text", "--help"}} {
		if got := check(2048, args...); got != root {
			t.Fatalf("%v differs from --help", args)
		}
	}
	if core, setup := strings.Index(root, "orient"), strings.Index(root, "Setup:"); core < 0 || setup < core {
		t.Fatalf("core loop must come before setup:\n%s", root)
	}
	for _, topic := range runtimeHelpDocTopics() {
		check(1500, append([]string{"help"}, strings.Fields(topic.Path)...)...)
	}
	for _, args := range [][]string{{"work", "create", "--help"}, {"note", "card:x", "text", "--help"}, {"done", "-h"}, {"tell", "card:x", "--help", "hi"}, {"done", "card:x", "--evidence", "https://e.example", "--help"}, {"plan", "step", "add", "card:x", "--help", "--title", "t"}, {"cards"}, {"auth"}, {"api", "--help"}} {
		check(1500, args...)
	}
	if calls.Load() != 0 {
		t.Fatalf("help sent %d requests", calls.Load())
	}
}

func TestJSONHelpKeepsTheCatalogBehindAll(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--json", "--help"}, {"--help", "--json"}, {"help", "--json"}} {
		code, stdout, stderr := runContract(t, nil, args...)
		result := asMap(assertEnvelopeOK(t, stdout)["result"])
		if code != 0 || stderr != "" || len(stdout) > 4096 || result["topics"] != nil || result["all"] != "anx help --all --json" || len(asSlice(result["commands"])) != len(coreCommands) {
			t.Fatalf("%v: exit=%d %d bytes: %s", args, code, len(stdout), stdout)
		}
	}
	_, stdout, _ := runContract(t, nil, "help", "--all", "--json")
	if topics := asSlice(asMap(assertEnvelopeOK(t, stdout)["result"])["topics"]); len(topics) != len(runtimeHelpDocTopics()) {
		t.Fatalf("full catalog has %d topics", len(topics))
	}
}

func TestOutputFlagsWorkInAnyPosition(t *testing.T) {
	t.Parallel()
	_, compact, _ := runContract(t, nil, "version")
	if strings.Count(compact, "\n") != 1 || !json.Valid([]byte(compact)) {
		t.Fatalf("default is not one JSON line: %s", compact)
	}
	for _, args := range [][]string{{"--json", "version"}, {"version", "--json"}, {"--output", "json", "version"}, {"version", "--output=json"}} {
		if code, stdout, _ := runContract(t, nil, args...); code != 0 || stdout != compact {
			t.Fatalf("%v: exit=%d %s", args, code, stdout)
		}
	}
	for _, args := range [][]string{{"--text", "version"}, {"version", "--text"}, {"version", "--output", "text"}} {
		if code, stdout, _ := runContract(t, nil, args...); code != 0 || !strings.HasPrefix(stdout, "CLI version: ") {
			t.Fatalf("%v: exit=%d %s", args, code, stdout)
		}
	}
}

func TestErrorsAreOneShortLineOnStderr(t *testing.T) {
	t.Parallel()
	usage, calls := countingServer(t, nil)
	failing := func(status int, code, message string) *httptest.Server {
		server, _ := countingServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			fmt.Fprintf(w, `{"error":{"code":%q,"message":%q}}`, code, message)
		})
		return server
	}
	for _, tc := range []struct {
		args      []string
		server    *httptest.Server
		exit      int
		code      string
		next      string
		retryable bool
		message   string
	}{
		{args: []string{"wrok"}, exit: 2, code: "unknown_command", message: "wrok"},
		{args: []string{"work", "bogus"}, exit: 2, code: "unknown_subcommand", next: "anx help work", message: "bogus"},
		{args: []string{"debug", "ref-edges", "lst"}, exit: 2, code: "unknown_subcommand", next: "anx help debug ref-edges list", message: "lst"},
		{args: []string{"attention", "feedback", "list"}, exit: 2, code: "unknown_subcommand", next: "anx help attention", message: "feedback"},
		{args: []string{"help", "work", "bogus"}, exit: 2, code: "unknown_command", next: "anx help work", message: "bogus"},
		{args: []string{"events", "list"}, exit: 2, next: "anx help debug events list"},
		{args: []string{"api"}, exit: 2, next: "anx help api", message: "anx api <operationId>"},
		{args: []string{"work", "list", "--bogus"}, exit: 2, code: "invalid_flags", next: "anx help work list", message: "bogus"},
		{args: []string{"cards", "get", "card:x", "--bogus"}, exit: 2, code: "invalid_flags", next: "anx help cards get", message: "bogus"},
		{args: []string{"--bogus", "orient"}, exit: 2, code: "invalid_flags", message: "bogus"},
		{args: []string{"work", "list", "--limit", "5", "--all"}, exit: 2, code: "invalid_flags", next: "anx help work list"},
		{args: []string{"work", "get", "card:x"}, server: failing(404, "not_found", strings.Repeat("gone ", 200)), exit: 3, code: "not_found"},
		{args: []string{"work", "get", "card:x"}, server: failing(401, "auth_required", "no"), exit: 5, code: "auth_required", next: "anx auth whoami"},
		{args: []string{"boards", "get", "board:x"}, server: failing(409, "conflict", "changed"), exit: 4, code: "conflict"},
	} {
		server := tc.server
		if server == nil {
			server = usage
		}
		for _, text := range []bool{false, true} {
			args := tc.args
			if text {
				args = append([]string{"--text"}, args...)
			}
			exit, stdout, stderr := runContract(t, server, args...)
			if exit != tc.exit || stdout != "" || len(stderr) > output.MaxErrorBytes || strings.Count(stderr, "\n") != 1 {
				t.Errorf("%v: exit=%d stdout=%q stderr=%d bytes %q", args, exit, stdout, len(stderr), stderr)
				continue
			}
			if text {
				if !strings.HasPrefix(stderr, "error ") {
					t.Errorf("%v: %s", args, stderr)
				}
				continue
			}
			var line map[string]any
			if err := json.Unmarshal([]byte(stderr), &line); err != nil {
				t.Fatalf("%v: %v %s", args, err, stderr)
			}
			if tc.code != "" && line["code"] != tc.code || tc.next != "" && line["next"] != tc.next || line["retryable"] != tc.retryable || line["write_sent"] != false || !strings.Contains(anyString(line["message"]), tc.message) {
				t.Errorf("%v: %s", args, stderr)
			}
			// A suggested help command must itself work.
			if next := strings.Fields(anyString(line["next"])); len(next) == 0 || next[0] != "anx" {
				t.Errorf("%v: no recovery command: %s", args, stderr)
			} else if next[1] == "help" {
				if code, _, failure := runContract(t, nil, next[1:]...); code != 0 {
					t.Errorf("%v suggests a failing command: %s", args, failure)
				}
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("usage errors sent %d requests", calls.Load())
	}
}

func TestListsAreBoundedByDefault(t *testing.T) {
	t.Parallel()
	const total = 45
	server, _ := countingServer(t, func(w http.ResponseWriter, r *http.Request) {
		rows := func(prefix string, from, to int) []any {
			out := []any{}
			for i := from; i < to; i++ {
				out = append(out, map[string]any{"ref": fmt.Sprintf("%s:%03d", prefix, i), "title": fmt.Sprintf("Row %d", i), "body": strings.Repeat("long ", 400), "updated_at": "2026-10-01T00:00:00Z"})
			}
			return out
		}
		switch r.URL.Path {
		case "/cards", "/work":
			from, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			if limit == 0 {
				limit = total
			}
			page := map[string]any{strings.TrimPrefix(r.URL.Path, "/"): rows("card", from, min(from+limit, total))}
			if from+limit < total {
				page["next_cursor"] = strconv.Itoa(from + limit)
			}
			json.NewEncoder(w).Encode(page)
		case "/artifacts":
			json.NewEncoder(w).Encode(map[string]any{"artifacts": rows("artifact", 0, total)})
		default:
			io.WriteString(w, `{}`)
		}
	})
	for _, tc := range []struct {
		command string
		field   string
	}{{"cards list", "cards"}, {"work list", "work"}, {"artifacts list", "artifacts"}} {
		list := func(flags ...string) (map[string]any, int) {
			t.Helper()
			args := append(strings.Fields(tc.command), flags...)
			code, stdout, stderr := runContract(t, server, args...)
			if code != 0 {
				t.Fatalf("%v: exit=%d %s", args, code, stderr)
			}
			result := asMap(assertEnvelopeOK(t, stdout)["result"])
			if tc.field != "artifacts" && len(flags) == 0 && len(stdout) > 4096 {
				t.Errorf("%v: %d bytes", args, len(stdout))
			}
			return result, len(asSlice(result[tc.field]))
		}
		result, shown := list()
		if shown != 20 || result["truncated"] != true || result["next_cursor"] == nil && result["total"] != float64(total) {
			t.Errorf("%s: shown=%d truncated=%v cursor=%v total=%v", tc.command, shown, result["truncated"], result["next_cursor"], result["total"])
		}
		if _, shown := list("--limit", "3"); shown != 3 {
			t.Errorf("%s --limit 3: shown=%d", tc.command, shown)
		}
		if result, shown := list("--all"); shown != total || result["truncated"] != nil || result["next_cursor"] != nil {
			t.Errorf("%s --all: shown=%d truncated=%v", tc.command, shown, result["truncated"])
		}
	}
	_, stdout, _ := runContract(t, server, "cards", "list")
	if strings.Contains(stdout, "long long") {
		t.Fatal("card rows are not summarized")
	}
	_, stdout, _ = runContract(t, server, "--verbose", "cards", "list", "--limit", "1")
	if !strings.Contains(stdout, "long long") {
		t.Fatal("--verbose must return complete rows")
	}
}

func TestWorkParticipantsTypoSuggestsHelp(t *testing.T) {
	code, stdout, stderr := runContract(t, nil, "work", "participants", "lst")
	if code != 2 {
		t.Fatalf("exit=%d want 2 (stderr=%s)", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout=%q want empty", stdout)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(stderr)), &payload); err != nil {
		t.Fatalf("stderr not json: %v (%s)", err, stderr)
	}
	if got := payload["next"]; got != "anx help work participants list" {
		t.Fatalf("next=%q want %q", got, "anx help work participants list")
	}
}
