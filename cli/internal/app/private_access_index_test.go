package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrivateAccessIndexCLI(t *testing.T) {
	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	for _, tc := range []struct {
		verb, method, mode string
	}{
		{"status", http.MethodGet, ""},
		{"set-mode", http.MethodPut, "compare"},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			sent := 0
			http.DefaultTransport = fixtureRoundTripper(func(r *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet && r.URL.Path == "/meta/handshake" {
					_, _ = io.WriteString(w, "{}")
					return w.Result(), nil
				}
				sent++
				if r.Method != tc.method || r.URL.Path != "/auth/access/index" || r.Header.Get("Authorization") != "Bearer human-test" {
					t.Errorf("unexpected request: %s %s %v", r.Method, r.URL.Path, r.Header)
				}
				if tc.method == http.MethodPut {
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || body["mode"] != tc.mode {
						t.Errorf("mode request: %+v, %v", body, err)
					}
				}
				_, _ = io.WriteString(w, `{"mode":"compare","pending_generation":2,"ready":{"roots":true,"closure":true,"scan":false,"provenance":true},"scan":{"phase":2,"provenance_phase":3,"batches_completed":17,"cursor_started":true,"target_stage":4},"compare":{"decisions":10,"mismatches_by_kind":{"thread":1,"event":2},"last_mismatch_at":null}}`)
				return w.Result(), nil
			})

			args := []string{"--base-url", "https://private-access.example", "access", "index", tc.verb}
			if tc.mode != "" {
				args = append(args, tc.mode)
			}
			run := func(args []string) string {
				t.Helper()
				a := newTestApp(t)
				home := t.TempDir()
				a.UserHomeDir = func() (string, error) { return home, nil }
				a.Getenv = func(k string) string {
					if k == "ANX_ACCESS_TOKEN" {
						return "human-test"
					}
					return ""
				}
				var out, errout bytes.Buffer
				a.Stdout, a.Stderr = &out, &errout
				if code := a.Run(args); code != 0 {
					t.Fatalf("exit=%d stdout=%s stderr=%s", code, &out, &errout)
				}
				return out.String()
			}
			text := run(args)
			want := "ok command=\"access index " + tc.verb + "\"\n" +
				"fact result.compare.decisions=10\n" +
				"fact result.compare.mismatches_by_kind.event=2\n" +
				"fact result.compare.mismatches_by_kind.thread=1\n" +
				"fact result.mode=compare\n" +
				"fact result.pending_generation=2\n" +
				"fact result.ready.closure=true\n" +
				"fact result.ready.provenance=true\n" +
				"fact result.ready.roots=true\n" +
				"fact result.ready.scan=false\n" +
				"fact result.scan.batches_completed=17\n" +
				"fact result.scan.cursor_started=true\n" +
				"fact result.scan.phase=2\n" +
				"fact result.scan.provenance_phase=3\n" +
				"fact result.scan.target_stage=4\n"
			if text != want {
				t.Fatalf("text output:\n%s\nwant:\n%s", text, want)
			}
			var result struct {
				OK      bool           `json:"ok"`
				Version int            `json:"schema_version"`
				Command string         `json:"command"`
				Result  map[string]any `json:"result"`
			}
			encoded := run(append([]string{"--json"}, args...))
			if err := json.Unmarshal([]byte(encoded), &result); err != nil || !result.OK ||
				result.Version != 2 || result.Command != "access index "+tc.verb || result.Result["mode"] != "compare" {
				t.Fatalf("JSON envelope: %s (%v)", encoded, err)
			}
			if sent != 2 {
				t.Fatalf("sent %d access index requests, want 2", sent)
			}
		})
	}
}

func TestPrivateAccessIndexCLIUsageBeforeIdentity(t *testing.T) {
	for _, args := range [][]string{
		{"access", "index", "set-mode"},
		{"access", "index", "set-mode", "ON"},
		{"access", "index", "set-mode", "on", "off"},
		{"access", "index", "status", "--unknown"},
		{"access", "index", "unknown"},
	} {
		a := newTestApp(t)
		a.Getenv = func(string) string { return "" }
		if code := a.Run(args); code != 2 {
			t.Errorf("%v exit=%d want=2", args, code)
		}
	}
}

func TestPrivateAccessIndexCLIHelp(t *testing.T) {
	for _, tc := range []struct {
		topic, want string
	}{
		{"access", "access index status"},
		{"access index", "access index set-mode"},
		{"access index status", "ANX_ACCESS_TOKEN"},
		{"access index set-mode", "set-mode <off|compare|on>"},
	} {
		help, ok := helpTopicText(tc.topic)
		if !ok || !strings.Contains(humanSessionHelp(tc.topic, help), tc.want) {
			t.Errorf("help for %q missing %q: %s", tc.topic, tc.want, help)
		}
	}
}

func TestPrivateAccessIndexCLIReadinessConflict(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = fixtureRoundTripper(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/meta/handshake" {
			_, _ = io.WriteString(w, "{}")
		} else {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":{"code":"index_not_ready","message":"Wait for roots, closure, scan, and provenance to be ready before enabling on."}}`)
		}
		return w.Result(), nil
	})
	a := newTestApp(t)
	a.Getenv = func(key string) string {
		if key == "ANX_ACCESS_TOKEN" {
			return "human-test"
		}
		return ""
	}
	var out, errout bytes.Buffer
	a.Stdout, a.Stderr = &out, &errout
	exit := a.Run([]string{"--json", "--base-url", "https://private-access.example", "access", "index", "set-mode", "on"})
	if exit != 4 || !strings.Contains(out.String(), "index_not_ready") ||
		!strings.Contains(out.String(), "Run anx access index status to check the readiness flags.") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", exit, &out, &errout)
	}
}
