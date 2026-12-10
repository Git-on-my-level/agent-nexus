package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	hostbridge "agent-nexus-cli/internal/bridge"
)

func TestBridgeDaemonVersionFlagsStaleService(t *testing.T) {
	if check, warn := bridgeDaemonVersion(false, &localBridgeState{Version: "v0.0.1"}, "v0.0.2"); check["ok"] != true || warn != "" {
		t.Fatalf("stopped service flagged: %v %q", check, warn)
	}
	if check, warn := bridgeDaemonVersion(true, &localBridgeState{Version: "v0.0.2"}, "v0.0.2"); check["ok"] != true || warn != "" {
		t.Fatalf("current service flagged: %v %q", check, warn)
	}
	check, warn := bridgeDaemonVersion(true, &localBridgeState{Version: "v0.0.1"}, "v0.0.2")
	if check["ok"] != false || warn != "stale_daemon: running v0.0.1, binary on disk is v0.0.2; restart bridge: anx bridge stop && anx bridge start" {
		t.Fatalf("stale service: %v %q", check, warn)
	}
	if _, warn = bridgeDaemonVersion(true, &localBridgeState{}, "v0.0.2"); !strings.HasPrefix(warn, "stale_daemon: the running service predates version reporting") {
		t.Fatalf("unversioned service: %q", warn)
	}
}

func TestClassifyRuntimeAuthStatus(t *testing.T) {
	exitErr := exec.Command("sh", "-c", "exit 1").Run()
	for _, tc := range []struct {
		err      error
		timedOut bool
		output   string
		want     string
	}{
		{nil, false, `{"loggedIn": true, "authMethod": "claude.ai"}`, "ready"},
		{nil, false, "Logged in using ChatGPT", "ready"},
		{nil, false, `{"loggedIn": false}`, "auth_failed"},
		{exitErr, false, "Not logged in", "auth_failed"},
		{exitErr, false, "", "auth_failed"},
		{exitErr, false, "Not inside a trusted directory and --skip-git-repo-check was not specified.", "runtime_config_failed"},
		{nil, true, "", "unknown"},
		{errors.New("exec: not found"), false, "", "unknown"},
	} {
		if got := classifyRuntimeAuthStatus(tc.err, tc.timedOut, tc.output); got.State != tc.want {
			t.Fatalf("%v %v %q: %+v want %s", tc.err, tc.timedOut, tc.output, got, tc.want)
		}
	}
}

func TestBridgeDoctorReportsSignedOutRuntime(t *testing.T) {
	bin := fakeBridgeBinaries(t, "claude")
	writeExecutable(t, bin+"/claude", "#!/bin/sh\nif [ \"$1 $2\" = \"auth status\" ]; then echo '{\"loggedIn\": false}'; exit 1; fi\nexit 0\n")
	f := newHookFixture(t)
	f.run(t, "bridge", "add", "--as", "worker", "--adapter", "claude", "--cwd", t.TempDir())
	doctor := f.run(t, "bridge", "doctor")
	row := asMap(asSlice(doctor["agents"])[0])
	if row["ready"] != false || !strings.HasPrefix(anyString(row["reason"]), "auth_failed: claude is not signed in; run claude auth login") {
		t.Fatalf("doctor row %v", row)
	}
	var auth map[string]any
	for _, raw := range asSlice(doctor["checks"]) {
		if c := asMap(raw); c["check"] == "runtime_auth" {
			auth = c
		}
	}
	if auth == nil || auth["ok"] != false || auth["state"] != "auth_failed" || !strings.Contains(anyString(auth["repair"]), "claude auth login") {
		t.Fatalf("runtime_auth check %v", auth)
	}
	// Status stays fast: it never runs the runtime's sign-in probe.
	status := f.run(t, "bridge", "status")
	if row := asMap(asSlice(status["agents"])[0]); strings.HasPrefix(anyString(row["reason"]), "auth_failed") {
		t.Fatalf("status ran the auth probe: %v", row)
	}
}

func TestBridgeDoctorDoesNotTreatUntrustedDirectoryAsSignedOut(t *testing.T) {
	bin := fakeBridgeBinaries(t, "codex")
	writeExecutable(t, bin+"/codex", "#!/bin/sh\nif [ \"$1 $2\" = \"login status\" ]; then\n  for arg in \"$@\"; do\n    if [ \"$arg\" = \"--skip-git-repo-check\" ]; then echo 'Logged in using ChatGPT'; exit 0; fi\n  done\n  echo 'Not inside a trusted directory and --skip-git-repo-check was not specified.' >&2\n  exit 1\nfi\nexit 0\n")
	f := newHookFixture(t)
	f.run(t, "bridge", "add", "--as", "worker", "--adapter", "codex", "--cwd", t.TempDir())
	doctor := f.run(t, "bridge", "doctor")
	row := asMap(asSlice(doctor["agents"])[0])
	reason := anyString(row["reason"])
	if strings.Contains(reason, "not signed in") || strings.Contains(reason, "auth_failed") || strings.Contains(reason, "codex login") {
		t.Fatalf("untrusted directory reported as signed out: %v", row)
	}
	var auth map[string]any
	for _, raw := range asSlice(doctor["checks"]) {
		if c := asMap(raw); c["check"] == "runtime_auth" {
			auth = c
		}
	}
	if auth == nil || auth["ok"] != true || auth["state"] != "ready" {
		t.Fatalf("runtime_auth check %v", auth)
	}
}

func TestBridgeRuntimeAuthConfigFailureIsNotSignedOut(t *testing.T) {
	original := bridgeRuntimeAuthProbe
	t.Cleanup(func() { bridgeRuntimeAuthProbe = original })
	bridgeRuntimeAuthProbe = func(context.Context, hostbridge.Runtime) (bridgeRuntimeAuth, bool) {
		return bridgeRuntimeAuth{State: "runtime_config_failed", Detail: "Not inside a trusted directory"}, true
	}
	runtime := &hostbridge.Runtime{Argv: []string{"/bin/codex", "login", "status", "--skip-git-repo-check"}, Adapter: "codex", CWD: "/w"}
	checks, failed := bridgeRuntimeAuthChecks(context.Background(), hostbridge.Registry{Workspaces: []hostbridge.Workspace{{ID: "ws", Agents: []hostbridge.Agent{
		{Name: "a", ActorID: "a", Jobs: map[string]bool{"wake": true}, Runtime: runtime},
	}}}})
	if len(failed) != 0 || len(checks) != 1 || checks[0]["ok"] != false || checks[0]["state"] != "runtime_config_failed" || strings.Contains(anyString(checks[0]["repair"]), "codex login") {
		t.Fatalf("checks=%v failed=%v", checks, failed)
	}
	rows := []map[string]any{{"workspace_id": "ws", "actor_id": "a", "ready": true}}
	markBridgeAuthFailures(rows, failed)
	if rows[0]["ready"] != true {
		t.Fatalf("agent marked signed out: %v", rows[0])
	}
}

func TestBridgeRuntimeAuthChecksProbeOncePerRuntime(t *testing.T) {
	original := bridgeRuntimeAuthProbe
	t.Cleanup(func() { bridgeRuntimeAuthProbe = original })
	calls := 0
	bridgeRuntimeAuthProbe = func(context.Context, hostbridge.Runtime) (bridgeRuntimeAuth, bool) {
		calls++
		return bridgeRuntimeAuth{State: "ready"}, true
	}
	runtime := &hostbridge.Runtime{Argv: []string{"/bin/codex", "exec", "--skip-git-repo-check", "-"}, Adapter: "codex", CWD: "/w"}
	custom := &hostbridge.Runtime{Argv: []string{"/bin/cat"}, CWD: "/w"}
	w := hostbridge.Workspace{ID: "ws", Agents: []hostbridge.Agent{
		{Name: "a", ActorID: "a", Jobs: map[string]bool{"wake": true}, Runtime: runtime},
		{Name: "b", ActorID: "b", Jobs: map[string]bool{"wake": true}, Runtime: runtime},
		{Name: "c", ActorID: "c", Jobs: map[string]bool{"wake": true}, Runtime: custom},
		{Name: "d", ActorID: "d", Jobs: map[string]bool{"wake": false}, Runtime: runtime},
	}}
	checks, failed := bridgeRuntimeAuthChecks(context.Background(), hostbridge.Registry{Workspaces: []hostbridge.Workspace{w}})
	if calls != 1 || len(checks) != 2 || len(failed) != 0 {
		t.Fatalf("calls=%d checks=%v failed=%v", calls, checks, failed)
	}
}

func writeExecutable(t *testing.T, path, script string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}
