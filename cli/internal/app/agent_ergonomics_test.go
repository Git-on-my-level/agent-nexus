// The output contract agents rely on: help, JSON by default, bounded lists and
// one error line on stderr.

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func runSplit(t *testing.T, server string, args ...string) (int, string, string) {
	t.Helper()
	a, _ := dailyTestApp(t, server)
	var stdout, stderr bytes.Buffer
	a.Stdout, a.Stderr = &stdout, &stderr
	code := a.Run(args)
	return code, stdout.String(), stderr.String()
}

func TestHelpIsRawTextWithinBudget(t *testing.T) {
	root := ""
	for _, args := range [][]string{{}, {"--help"}, {"-h"}, {"help"}, {"--text", "--help"}} {
		code, stdout, stderr := runSplit(t, "http://127.0.0.1:1", args...)
		if code != 0 || stderr != "" || len(stdout) > 2048 || strings.Count(stdout, "\n") < 10 || strings.Contains(stdout, "help_text") {
			t.Fatalf("%v: exit=%d bytes=%d stderr=%q\n%s", args, code, len(stdout), stderr, stdout)
		}
		if root != "" && stdout != root {
			t.Fatalf("%v prints different root help", args)
		}
		root = stdout
	}
	if strings.Index(root, "orient") > strings.Index(root, "Setup:") {
		t.Fatal("the core loop must come before setup")
	}
	code, all, _ := runSplit(t, "http://127.0.0.1:1", "help", "--all", "--json")
	var catalog struct {
		Result struct{ Topics []struct{ Path string } }
	}
	if err := json.Unmarshal([]byte(all), &catalog); code != 0 || err != nil || len(catalog.Result.Topics) < 300 {
		t.Fatalf("catalog exit=%d err=%v topics=%d", code, err, len(catalog.Result.Topics))
	}
	a, _ := dailyTestApp(t, "http://127.0.0.1:1")
	for _, topic := range catalog.Result.Topics {
		var out bytes.Buffer
		a.Stdout, a.Stderr = &out, &out
		a.Run(append([]string{"help"}, strings.Fields(topic.Path)...))
		viaHelp := out.String()
		if viaHelp == "" || strings.Contains(viaHelp, "help_text") || (!guideTopics[topic.Path] && len(viaHelp) > 1536) {
			t.Errorf("help %s: %d bytes", topic.Path, len(viaHelp))
		}
	}
	for _, args := range [][]string{{"--json", "--help"}, {"--help", "--json"}} {
		code, stdout, _ := runSplit(t, "http://127.0.0.1:1", args...)
		if code != 0 || len(stdout) > 4096 || strings.Count(stdout, "\n") != 1 || !json.Valid([]byte(stdout)) || !strings.Contains(stdout, "anx help --all --json") {
			t.Fatalf("%v: exit=%d bytes=%d", args, code, len(stdout))
		}
	}
}

func TestUsageErrorsAreOneRepairableLine(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer server.Close()
	for _, tc := range []struct {
		args []string
		code string
		next string
	}{
		{[]string{"bogus"}, "unknown_command", ""},
		{[]string{"work", "bogus"}, "unknown_subcommand", "anx help work"},
		{[]string{"cards", "list", "--bogus"}, "invalid_flags", "anx help cards list"},
		{[]string{"topics", "create", "--bogus", "x"}, "invalid_flags", "anx help topics create"},
		{[]string{"cards", "list", "--limit", "0"}, "invalid_flags", "anx help cards list"},
		{[]string{"orient", "--output", "xml"}, "invalid_flags", ""},
		{[]string{strings.Repeat("x", 900)}, "unknown_command", ""},
	} {
		code, stdout, stderr := runSplit(t, server.URL, tc.args...)
		var doc map[string]any
		if err := json.Unmarshal([]byte(stderr), &doc); err != nil {
			t.Fatalf("%.40v: %v %q", tc.args, err, stderr)
		}
		if code != 2 || stdout != "" || len(stderr) > 300 || strings.Count(stderr, "\n") != 1 || doc["code"] != tc.code || doc["retryable"] != false || doc["write_sent"] != false {
			t.Errorf("%.40v: exit=%d stdout=%q bytes=%d %s", tc.args, code, stdout, len(stderr), stderr)
		}
		next := anyString(doc["next"])
		if tc.next != "" && next != tc.next {
			t.Errorf("%.40v: next=%q want %q", tc.args, next, tc.next)
		}
		if strings.HasPrefix(next, "anx help") {
			if code, _, stderr := runSplit(t, server.URL, strings.Fields(next)[1:]...); code != 0 {
				t.Errorf("%.40v: suggested command fails: %s %s", tc.args, next, stderr)
			}
		}
		if code, stdout, stderr := runSplit(t, server.URL, append([]string{"--text"}, tc.args...)...); code != 2 || stdout != "" || json.Valid([]byte(stderr)) || strings.Count(stderr, "\n") != 1 {
			t.Errorf("%.40v --text: exit=%d %q", tc.args, code, stderr)
		}
	}
	if code, stdout, _ := runSplit(t, server.URL, "api"); code != 0 || !strings.Contains(stdout, "anx api <operationId>") {
		t.Errorf("bare api: exit=%d %s", code, stdout)
	}
	if calls != 0 {
		t.Fatalf("usage errors made %d requests", calls)
	}
}

func TestOutputModeFlagsWorkInAnyPosition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"topics":[{"ref":"topic:a","title":"A","summary":"","archived_at":null}]}`)
	}))
	defer server.Close()
	base := []string{"--as", "worker", "topics", "list"}
	for _, tc := range []struct {
		args []string
		json bool
	}{
		{base, true},
		{append([]string{"--json"}, base...), true},
		{append(base[:4:4], "--json"), true},
		{append(base[:4:4], "--output", "json"), true},
		{append([]string{"--text"}, base...), false},
		{append(base[:4:4], "--text"), false},
		{append(base[:4:4], "--output=text"), false},
	} {
		code, stdout, stderr := runSplit(t, server.URL, tc.args...)
		if code != 0 || json.Valid([]byte(stdout)) != tc.json {
			t.Errorf("%v: exit=%d %q %s", tc.args, code, stdout, stderr)
		}
		if tc.json && (strings.Count(stdout, "\n") != 1 || strings.Contains(stdout, "archived_at") || strings.Contains(stdout, `"summary"`)) {
			t.Errorf("%v: not compact: %s", tc.args, stdout)
		}
		if strings.Contains(stdout, "fact ") {
			t.Errorf("%v: dotted facts: %s", tc.args, stdout)
		}
	}
}

func TestListReadsAreBoundedByDefault(t *testing.T) {
	var limit string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit = r.URL.Query().Get("limit")
		rows := make([]any, 45)
		for i := range rows {
			rows[i] = map[string]any{"ref": fmt.Sprintf("x:%d", i), "title": "Row"}
		}
		if r.URL.Path == "/cards" {
			start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
			size, _ := strconv.Atoi(limit)
			doc := map[string]any{"view": "compact"}
			end := min(start+size, len(rows))
			if doc["cards"] = rows[start:end]; end < len(rows) {
				doc["next_cursor"] = strconv.Itoa(end)
			}
			_ = json.NewEncoder(w).Encode(doc)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{strings.Trim(r.URL.Path, "/"): rows})
	}))
	defer server.Close()
	list := func(args ...string) map[string]any {
		t.Helper()
		code, stdout, stderr := runSplit(t, server.URL, append([]string{"--as", "worker"}, args...)...)
		if code != 0 {
			t.Fatalf("%v: exit=%d %s", args, code, stderr)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatal(err)
		}
		if rows := asSlice(asMap(doc["result"])["cards"]); len(rows) == defaultListLimit && len(stdout) > 4096 {
			t.Fatalf("default cards page is %d bytes", len(stdout))
		}
		return asMap(doc["result"])
	}
	for _, tc := range []struct {
		args []string
		want string
	}{{[]string{"topics", "list"}, "20"}, {[]string{"topics", "list", "--limit", "7"}, "7"}, {[]string{"topics", "list", "--all"}, ""}} {
		if list(tc.args...); limit != tc.want {
			t.Errorf("%v sent limit=%q want %q", tc.args, limit, tc.want)
		}
	}
	for _, tc := range []struct {
		args  []string
		count int
		more  bool
	}{
		{nil, 20, true}, {[]string{"--limit", "3"}, 3, true}, {[]string{"--all"}, 45, false}, {[]string{"--cursor", "40"}, 5, false},
	} {
		result := list(append([]string{"cards", "list"}, tc.args...)...)
		if got := len(asSlice(result["cards"])); got != tc.count || (result["next_cursor"] != nil) != tc.more {
			t.Errorf("cards list %v: rows=%d next_cursor=%v", tc.args, got, result["next_cursor"])
		}
	}
	result := list("artifacts", "list")
	if len(asSlice(result["artifacts"])) != 20 || result["total"] != float64(45) || result["truncated"] != true {
		t.Errorf("artifacts: rows=%d total=%v truncated=%v", len(asSlice(result["artifacts"])), result["total"], result["truncated"])
	}
	if result = list("artifacts", "list", "--all"); len(asSlice(result["artifacts"])) != 45 || result["truncated"] != nil {
		t.Errorf("artifacts --all: %d rows", len(asSlice(result["artifacts"])))
	}
}
