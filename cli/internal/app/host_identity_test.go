package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/profile"
	"agent-nexus-cli/internal/workspaceconfig"
)

func TestHostIdentityErrorsOfferNextActions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		code    string
		command string
	}{
		{name: "unresolved", args: []string{"--json", "--verbose", "auth", "whoami"}, code: "identity_unresolved", command: "--as"},
		{name: "unenrolled", args: []string{"--json", "--verbose", "--as", "codex", "auth", "whoami"}, code: "host_not_enrolled", command: "enroll"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			home := t.TempDir()
			a.UserHomeDir = func() (string, error) { return home, nil }
			a.Getenv = func(key string) string {
				if key == "HOME" {
					return home
				}
				return ""
			}
			var stdout bytes.Buffer
			a.Stdout = &stdout
			a.Stderr = errorsTo(&stdout, io.Discard)
			if code := a.Run(tc.args); code == 0 {
				t.Fatalf("expected failure: %s", stdout.String())
			}
			var payload map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			failure := asMap(payload["error"])
			if anyString(failure["code"]) != tc.code {
				t.Fatalf("unexpected error: %#v", failure)
			}
			if tc.name == "unresolved" {
				if failure["next"] != "anx doctor" {
					t.Fatalf("unresolved identity guessed a next action: %#v", failure)
				}
				message := anyString(failure["message"])
				if !strings.Contains(message, "--as <agent-name>") || !strings.Contains(message, "ANX_AS=<agent-name>") || !strings.Contains(message, "new name becomes a new persona on its first call") {
					t.Fatalf("generic identity repair missing: %#v", failure)
				}
				return
			}
			if !strings.Contains(anyString(failure["next"]), tc.command) {
				t.Fatalf("missing next action: %#v", failure)
			}
		})
	}
}

func TestIdentityResolutionOrder(t *testing.T) {
	cases := []struct {
		name             string
		env              map[string]string
		as, want, source string
		fails            bool
	}{
		{name: "flag", env: map[string]string{"ANX_AS": "env", "AGENTCTL_ADAPTER": "claude-code", "AGENTCTL_EXECUTION_ID": "exec-one", "CLAUDECODE": "1"}, as: "reviewer", want: "reviewer", source: "flag:--as"},
		{name: "env", env: map[string]string{"AGENTCTL_ADAPTER": "codex", "AGENTCTL_EXECUTION_ID": "exec-one"}, as: "release-bot", want: "release-bot", source: "env:ANX_AS"},
		{name: "agentctl", env: map[string]string{"AGENTCTL_ADAPTER": "claude-code", "AGENTCTL_EXECUTION_ID": "exec-one", "CLAUDECODE": "1"}, want: "claude", source: "agentctl"},
		{name: "claude", env: map[string]string{"CLAUDECODE": "1"}, want: "claude", source: "harness:claude"},
		{name: "codex", env: map[string]string{"CODEX_THREAD_ID": "thread-one"}, want: "codex", source: "harness:codex"},
		{name: "cursor", env: map[string]string{"CURSOR_AGENT_COMPLETED_PATH": "/tmp/out"}, want: "cursor", source: "harness:cursor"},
		{name: "grok", env: map[string]string{"GROK_AGENT": "1"}, want: "grok", source: "harness:grok"},
		{name: "grok wins inherited claude marker", env: map[string]string{"GROK_AGENT": "1", "CLAUDECODE": "1"}, want: "grok", source: "harness:grok"},
		{name: "hermes session", env: map[string]string{"HERMES_SESSION_ID": "s1"}, want: "hermes", source: "harness:hermes"},
		{name: "hermes agent", env: map[string]string{"HERMES_AGENT": "true"}, want: "hermes", source: "harness:hermes"},
		{name: "hermes ai agent", env: map[string]string{"AI_AGENT": "hermes-agent"}, want: "hermes", source: "harness:hermes"},
		{name: "cursor agent cli", env: map[string]string{"CURSOR_AGENT": "1"}, want: "cursor", source: "harness:cursor"},
		{name: "antigravity", env: map[string]string{"ANTIGRAVITY_AGENT": "1", "GEMINI_CLI": "1"}, want: "antigravity", source: "harness:antigravity"},
		{name: "gemini cli", env: map[string]string{"GEMINI_CLI": "1"}, want: "gemini", source: "harness:gemini"},
		{name: "claude wins inherited hermes marker", env: map[string]string{"CLAUDECODE": "1", "HERMES_SESSION_ID": "s1"}, want: "claude", source: "harness:claude"},
		{name: "claude inside t3 code", env: map[string]string{"CLAUDECODE": "1", "T3CODE_THREAD_ID": "t1", "AI_AGENT": "claude-code_2_agent"}, want: "claude", source: "harness:claude"},
		{name: "t3 code alone is not a harness", env: map[string]string{"T3CODE_THREAD_ID": "t1"}, fails: true},
		{name: "secondary markers disagree", env: map[string]string{"HERMES_AGENT": "true", "CURSOR_AGENT": "1"}, fails: true},
		{name: "omp", env: map[string]string{"AGENT": "1"}, want: "omp", source: "harness:omp"},
		{name: "missing", env: map[string]string{}, fails: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			// This table covers the direct fallback independently of locally installed providers.
			a.runtimeIdentity = nil
			a.hasOMPAncestor = func() bool { return true }
			a.Getenv = func(k string) string { return tc.env[k] }
			cfg := config.Resolved{As: tc.as, IdentitySource: tc.source}
			got, source, err := a.identityName(cfg)
			if tc.fails {
				if err == nil {
					t.Fatal("expected identity error")
				}
				return
			}
			if err != nil || got != tc.want || source != tc.source {
				t.Fatalf("%q %q %v", got, source, err)
			}
		})
	}
}

func TestHostEnrollmentAdoptsOrExcludesLocalProfile(t *testing.T) {
	for _, exclude := range []bool{false, true} {
		t.Run(fmt.Sprint("exclude=", exclude), func(t *testing.T) {
			home := t.TempDir()
			pub, key, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			keyPath := profile.KeyPath(home, "reviewer")
			if err := profile.SavePrivateKey(keyPath, key); err != nil {
				t.Fatal(err)
			}
			var posted map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/meta/handshake":
					fmt.Fprint(w, `{"workspace_id":"ws_test","workspace_slug":"personal"}`)
				case "/auth/hosts/enrollments/headless":
					if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
						t.Error(err)
					}
					w.WriteHeader(201)
					fmt.Fprint(w, `{"host":{"id":"host-1","key_id":"key-1","slug":"testhost"}}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			path := profile.ProfilePath(home, "reviewer")
			if err := profile.Save(path, profile.Profile{Agent: "reviewer", AgentID: "agent-1", KeyID: "key-old", BaseURL: server.URL, PrivateKeyPath: keyPath}); err != nil {
				t.Fatal(err)
			}
			a := newTestApp(t)
			a.UserHomeDir = func() (string, error) { return home, nil }
			cfg := config.Resolved{BaseURL: server.URL, Timeout: 10_000_000_000}
			args := []string{"--name", "testhost", "--token", "headless"}
			if exclude {
				args = append(args, "--exclude", "reviewer")
			}
			plan, err := a.hostEnroll(context.Background(), append(append([]string{}, args...), "--plan"), cfg)
			if err != nil {
				t.Fatal(err)
			}
			adoptedPlan := stringList(asMap(plan.Data)["adopt"])
			if (len(adoptedPlan) == 0) != exclude {
				t.Fatalf("bad adoption plan: %#v", plan.Data)
			}
			configDir := filepath.Join(home, ".config", "anx")
			if err := workspaceconfig.Update(configDir, func(c *workspaceconfig.Catalog) error { c.File.Default = "https://existing.example"; return nil }); err != nil {
				t.Fatal(err)
			}
			enrolled, err := a.hostEnroll(context.Background(), args, cfg)
			if err != nil {
				t.Fatal(err)
			}
			prefs, err := workspaceconfig.Load(configDir)
			if err != nil {
				t.Fatal(err)
			}
			if prefs.File.Default != "https://existing.example" || prefs.File.Aliases["personal"] != server.URL {
				t.Fatalf("enrollment changed selection: %#v", prefs.File)
			}
			actions := deriveNextActions("host enroll", nil, enrolled.Data)
			if len(actions) != 4 || strings.Join(actions[0].Argv, " ") != "anx bridge install" || strings.Join(actions[1].Argv, " ") != "anx config use personal" || strings.Join(actions[3].Argv, " ") != "anx skills sync" {
				t.Fatalf("enrollment repairs=%#v", actions)
			}
			proofs := asSlice(posted["adoptions"])
			if (len(proofs) == 0) != exclude {
				t.Fatalf("bad proofs: %#v", posted)
			}
			if !exclude {
				proof := asMap(proofs[0])
				sig, _ := base64.StdEncoding.DecodeString(anyString(proof["signature"]))
				msg := "anx-host-adopt|" + anyString(posted["request_nonce"]) + "|" + anyString(posted["public_key"]) + "|agent-1|reviewer"
				if !ed25519.Verify(pub, []byte(msg), sig) {
					t.Fatal("adoption proof not signed by local profile key")
				}
			}
			_, statErr := os.Stat(path)
			if exclude && statErr != nil || !exclude && !os.IsNotExist(statErr) {
				t.Fatalf("profile deletion mismatch: %v", statErr)
			}
			hostKey := filepath.Join(home, ".config", "anx", "hosts", "ws_test", "host.ed25519")
			st, err := os.Stat(hostKey)
			if err != nil || st.Mode().Perm() != 0600 {
				t.Fatalf("host key permissions: %v %v", st, err)
			}
		})
	}
}

func TestFirstHostEnrollmentSetsWorkspaceDefault(t *testing.T) {
	home := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/meta/handshake":
			fmt.Fprint(w, `{"workspace_id":"ws_test","workspace_slug":"personal"}`)
		case "/auth/hosts/enrollments/headless":
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"host":{"id":"host-1","key_id":"key-1","slug":"testhost"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	a := newTestApp(t)
	a.UserHomeDir = func() (string, error) { return home, nil }
	cfg := config.Resolved{BaseURL: server.URL, Timeout: 10_000_000_000}
	enrolled, err := a.hostEnroll(context.Background(), []string{"--name", "testhost", "--token", "headless"}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !asBool(asMap(enrolled.Data)["workspace_defaulted"]) {
		t.Fatalf("enrollment did not report the new default: %#v", enrolled.Data)
	}
	prefs, err := workspaceconfig.Load(filepath.Join(home, ".config", "anx"))
	if err != nil {
		t.Fatal(err)
	}
	if prefs.File.Default != server.URL {
		t.Fatalf("first enrolled workspace is not the default: %#v", prefs.File)
	}
	for _, next := range deriveNextActions("host enroll", nil, enrolled.Data) {
		if strings.Contains(strings.Join(next.Argv, " "), "config use") {
			t.Fatalf("already-selected workspace offered as a repair: %#v", next)
		}
	}
}
