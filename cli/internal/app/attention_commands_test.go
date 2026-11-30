package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAttentionCLIAndPreflight(t *testing.T) {
	tests := []struct {
		args         []string
		method, path string
	}{
		{[]string{"attention", "visits", "--scope-ref", "builtin:initiatives"}, "POST", "/attention/visits"},
		{[]string{"attention", "changes", "--scope-ref", "builtin:initiatives"}, "GET", "/attention/changes"},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tc.method || r.URL.Path != tc.path {
					t.Errorf("request=%s %s", r.Method, r.URL)
				}
				if tc.path == "/attention/visits" {
					var body map[string]any
					json.NewDecoder(r.Body).Decode(&body)
					if len(body) != 1 || body["scope_ref"] != "builtin:initiatives" {
						t.Error(body)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"items":[],"next_cursor":null}`))
			}))
			defer server.Close()
			argv := append([]string{"--json", "--base-url", server.URL}, tc.args...)
			assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), map[string]string{}, nil, argv))
		})
	}
	for _, args := range [][]string{{"place"}, {"place", "card:x", "--for", "actor:h", "--to", "unknown", "--reason", "x"}, {"place", "card:x", "--for", "actor:h", "--to", "watch", "--reason", strings.Repeat("é", 201)}, {"feedback", "list", "--since", "bad"}, {"items", "--unknown", "x"}, {"agent", "set"}, {"changes"}, {"feedback", "create"}, {"feedback", "create", "card:x", "--surface", "watch"}, {"feedback", "create", "card:x", "--signal", "snooze", "--surface", "watch", "--seconds-visible", "-1"}, {"visits"}, {"visits", "--scope-ref", "builtin:initiatives", "extra"}} {
		if _, err := parseAttentionCommand(args); err == nil {
			t.Fatalf("invalid args accepted: %v", args)
		}
	}
	for _, name := range []string{"attention place", "attention agent set", "attention feedback create", "attention visits"} {
		if commandSideEffectClass(name) != "remote_coordination_write" {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"attention items", "attention feedback list", "attention agent get"} {
		if commandSideEffectClass(name) != "read_only" {
			t.Fatal(name)
		}
	}
}
