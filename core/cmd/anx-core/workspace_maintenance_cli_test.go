package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkspaceMaintenance(t *testing.T) {
	for _, tc := range []struct {
		command, method, path, body string
		flags                       []string
	}{
		{"rebuild-projections", "POST", "/derived/rebuild", `{"actor_id":"actor-1"}`, []string{"--actor-id", "actor-1"}},
		{"rebuild-blob-usage", "POST", "/ops/blob-usage/rebuild", "{}", nil},
		{"access-index-status", "GET", "/auth/access/index", "", nil},
	} {
		t.Run(tc.command, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil || r.Method != tc.method || r.URL.Path != tc.path ||
					strings.TrimSpace(string(body)) != tc.body || r.Header.Get("Authorization") != "Bearer test-bearer" {
					t.Errorf("unexpected request: %s %s %q, read error %v", r.Method, r.URL.Path, body, err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				io.WriteString(w, "{\"ok\":true}\n")
			}))
			defer server.Close()
			env := map[string]string{"ANX_CORE_BASE_URL": server.URL, "ANX_ACCESS_TOKEN": "test-bearer"}
			var out bytes.Buffer
			if err := workspaceMaintenance(context.Background(), append([]string{tc.command}, tc.flags...), func(k string) string { return env[k] }, &out, io.Discard); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != "{\"ok\":true}\n" {
				t.Fatalf("unexpected response %q", got)
			}
		})
	}
}

func TestWorkspaceMaintenanceDoesNotFollowRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/derived/rebuild" {
			t.Errorf("followed redirect to %s", r.URL.Path)
		}
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	env := map[string]string{"ANX_ACCESS_TOKEN": "test-bearer"}
	err := workspaceMaintenance(context.Background(), []string{"rebuild-projections", "--base-url", server.URL}, func(k string) string { return env[k] }, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("expected redirect error, got %v", err)
	}
}
