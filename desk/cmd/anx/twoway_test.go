package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentCommands(t *testing.T) {
	for _, tc := range []struct{ args, path, method, body, stdin string }{
		{"events --after 0 --wait 1s", "events?after=0&wait=1s", "GET", "", ""},
		{"thread abc", "asks/abc", "GET", "", ""},
		{"reply-agent abc hi --version 7", "asks/abc/reply", "POST", `"version":7`, ""},
		{"revise abc -", "asks/abc/revise", "POST", `"request_key":"retry"`, `{"title":"Updated","request_key":"retry"}`},
		{"webhook set https://example.org/notify", "webhook", "PUT", `"url":"https://example.org/notify"`, ""},
		{"webhook get", "webhook", "GET", "", ""},
		{"webhook delete", "webhook", "DELETE", "", ""},
	} {
		t.Run(tc.args, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil || r.Method != tc.method || r.URL.RequestURI() != "/v2/local/"+tc.path || !strings.Contains(string(body), tc.body) || r.Header.Get("Authorization") != "Bearer local-test" {
					t.Errorf("%v %s %s %s", err, r.Method, r.URL, body)
				}
				fmt.Fprint(w, `{"ok":true}`)
			}))
			defer srv.Close()
			var out bytes.Buffer
			err := run(append([]string{"--url", srv.URL, "--token", "local-test"}, strings.Fields(tc.args)...), func(string) string { return "" }, strings.NewReader(tc.stdin), &out, io.Discard)
			if err != nil || !json.Valid(out.Bytes()) {
				t.Fatal(err, out.String())
			}
		})
	}
}

func TestMCP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v2/local/asks/t/reply" {
			t.Error(r.URL)
		}
		fmt.Fprint(w, `{"version":3}`)
	}))
	defer srv.Close()
	input := `{"jsonrpc":"2.0","method":"initialize","id":1,"params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","method":"tools/list","id":2}
{"jsonrpc":"2.0","method":"tools/call","id":3,"params":{"name":"desk_decide","arguments":{"id":"t"}}}
{"jsonrpc":"2.0","method":"tools/call","id":"r","params":{"name":"desk_reply","arguments":{"id":"t","body":"update"}}}
`
	var out bytes.Buffer
	if err := run([]string{"--url", srv.URL, "--token", "local-test", "mcp"}, func(string) string { return "" }, strings.NewReader(input), &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], "v2.1.0") || !strings.Contains(lines[2], "-32602") || !strings.Contains(lines[3], `"isError":false`) {
		t.Fatal(lines)
	}
	var list struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal([]byte(lines[1]), &list); err != nil || len(list.Result.Tools) != 6 {
		t.Fatal(err, lines[1])
	}
	for i, k := range []string{"ask", "await", "events", "thread", "reply", "revise"} {
		if list.Result.Tools[i].Name != "desk_"+k {
			t.Fatal(k)
		}
	}
}

func TestListenerCursorExecAndCap(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("after") {
		case "":
			fmt.Fprint(w, `{"events":[],"next_cursor":2}`)
		case "2":
			fmt.Fprint(w, `{"events":[{"seq":3,"thread_id":"t"},{"seq":4,"thread_id":"t"},{"seq":5,"thread_id":"u"}],"next_cursor":5}`)
		case "5":
			fmt.Fprint(w, `{}`)
		default:
			t.Error(r.URL)
			fmt.Fprint(w, `{}`)
		}
	}))
	defer srv.Close()
	var out, errs bytes.Buffer
	args := []string{"--url", srv.URL, "--token", "local-test", "listen", "--cursor-file", file, "--exec", "cat", "--max-per-thread-day", "1"}
	for range 2 {
		err := run(args, func(string) string { return "" }, strings.NewReader(""), &out, &errs)
		if err == nil || err.Error() != "invalid events page" {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(file)
	var state checkpoint
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Cursor != 5 || state.Counts["t"] != 1 || state.Counts["u"] != 1 || out.String() != `{"seq":3,"thread_id":"t"}{"seq":5,"thread_id":"u"}` || !strings.Contains(errs.String(), "limit reached") {
		t.Fatal(err, string(raw), out.String(), errs.String())
	}
}

// A handler that keeps failing, such as during an outage of whatever it calls,
// must not use up the daily limit: the event would be skipped and the cursor
// would move past a human answer that nobody handled.
func TestListenerRetriesFailedEventPastCap(t *testing.T) {
	dir := t.TempDir()
	file, up := filepath.Join(dir, "state"), filepath.Join(dir, "up")
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") != "2" {
			fmt.Fprint(w, `{}`)
			return
		}
		// End the first listener after its failed attempt, so the second one
		// has to recognize the retry from the saved state.
		if polls++; polls == 2 {
			fmt.Fprint(w, `{}`)
			return
		}
		fmt.Fprint(w, `{"events":[{"seq":3,"thread_id":"t"},{"seq":4,"thread_id":"t"}],"next_cursor":4}`)
	}))
	defer srv.Close()
	var out, errs bytes.Buffer
	listen := func() {
		t.Helper()
		args := []string{"--url", srv.URL, "--token", "local-test", "listen", "--after", "2", "--cursor-file", file, "--exec", "test -e '" + up + "' && cat", "--max-per-thread-day", "1"}
		if err := run(args, func(string) string { return "" }, strings.NewReader(""), &out, &errs); err == nil || err.Error() != "invalid events page" {
			t.Fatal(err)
		}
	}
	listen()
	if out.Len() != 0 {
		t.Fatal(out.String())
	}
	if err := os.WriteFile(up, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	listen()
	// The retry runs; the next event on the thread is still over the limit.
	if out.String() != `{"seq":3,"thread_id":"t"}` || !strings.Contains(errs.String(), "skipping event 4") || strings.Contains(errs.String(), "skipping event 3") {
		t.Fatal(out.String(), errs.String())
	}
}
