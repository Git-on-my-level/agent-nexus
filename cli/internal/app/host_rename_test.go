package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHostRenameParse(t *testing.T) {
	for _, tc := range []struct {
		args            []string
		target, display string
	}{
		{[]string{"davids-macbook-pro-local", "  m5-mbp "}, "davids-macbook-pro-local", "m5-mbp"},
		{[]string{"m5-mbp", "--clear"}, "m5-mbp", ""},
		{[]string{"--clear", "host-1"}, "host-1", ""},
		{[]string{"host-1", ""}, "host-1", ""},
	} {
		target, display, err := parseHostRename(tc.args)
		if err != nil || target != tc.target || display != tc.display {
			t.Errorf("%v: target=%q display=%q err=%v", tc.args, target, display, err)
		}
	}
	for _, args := range [][]string{nil, {"host-1"}, {"host-1", "a", "b"}, {"host-1", "name", "--clear"}, {"host-1", "--typo"}, {" ", "name"}, {"host-1", strings.Repeat("é", 121)}} {
		if _, _, err := parseHostRename(args); err == nil {
			t.Errorf("invalid rename accepted: %v", args)
		}
	}
}

func TestHostRenameWithAdminBearer(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"host", "rename", "davids-macbook-pro-local", "m5-mbp"}, "m5-mbp"},
		{[]string{"host", "rename", "davids-macbook-pro-local", "--clear"}, ""},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			seen := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "PATCH" || r.URL.Path != "/hosts/davids-macbook-pro-local" || r.Header.Get("Authorization") != "Bearer admin-test" {
					t.Errorf("unexpected request: %s %s auth=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || body["display_name"] != tc.want {
					t.Errorf("unexpected body %#v err=%v", body, err)
				}
				seen = true
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"host":{"id":"host-1","slug":"davids-macbook-pro-local","display_name":"m5-mbp"}}`))
			}))
			defer server.Close()
			a := newTestApp(t)
			a.Getenv = func(k string) string {
				if k == "ANX_ACCESS_TOKEN" {
					return "admin-test"
				}
				return ""
			}
			var out, errout bytes.Buffer
			a.Stdout, a.Stderr = &out, &errout
			if exit := a.Run(append([]string{"--json", "--base-url", server.URL}, tc.args...)); exit != 0 || !seen {
				t.Fatalf("exit=%d seen=%v output=%s stderr=%s", exit, seen, out.String(), errout.String())
			}
		})
	}
	if commandSideEffectClass("host rename") != "remote_coordination_write" {
		t.Fatal("host rename must be classified as a remote write")
	}
	if text, ok := helpTopicText("host rename"); !ok || !strings.Contains(text, "--clear") || !strings.Contains(text, "anx host rename") || !strings.Contains(text, "Generated Help: host rename") {
		t.Fatalf("missing rename help: %s", text)
	}
}

func TestHostRenameOtherHostNeedsAdmin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	out := runCLIForTest(t, t.TempDir(), map[string]string{"ANX_BASE_URL": server.URL}, nil, []string{"--json", "--as", "generic", "host", "rename", "some-other-host", "m1-studio"})
	payload := assertEnvelopeError(t, out)
	if code := asMap(payload["error"])["code"]; code != "host_rename_requires_admin" {
		t.Fatalf("wrong error: %s", out)
	}
}

func TestHostRenameSelfUsesHostProof(t *testing.T) {
	seen := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" || r.URL.Path != "/hosts/host-test" || r.Header.Get("Authorization") != "" || r.Header.Get("X-ANX-Host-Signature") == "" {
			t.Errorf("expected a host-proof PATCH: %s %s", r.Method, r.URL.Path)
		}
		seen = true
		_, _ = w.Write([]byte(`{"host":{"id":"host-test","display_name":"m5-mbp"}}`))
	}))
	defer server.Close()
	out := runCLIForTest(t, t.TempDir(), map[string]string{"ANX_BASE_URL": server.URL}, nil, []string{"--json", "--as", "generic", "host", "rename", "host-test", "m5-mbp"})
	if !seen || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("self rename failed: %s", out)
	}
}
