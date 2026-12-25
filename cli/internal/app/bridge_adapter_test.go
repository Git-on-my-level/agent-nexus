package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

// fakeBridgeBinaries makes bridgeLookPath resolve only the named commands.
func fakeBridgeBinaries(t *testing.T, names ...string) string {
	t.Helper()
	bin := t.TempDir()
	original := bridgeLookPath
	t.Cleanup(func() { bridgeLookPath = original })
	known := map[string]bool{}
	for _, n := range names {
		known[n] = true
	}
	bridgeLookPath = func(name string) (string, error) {
		if known[name] {
			return filepath.Join(bin, name), nil
		}
		return "", exec.ErrNotFound
	}
	return bin
}

func bridgeAgentRuntime(t *testing.T, f *hookFixture) hostbridge.Agent {
	t.Helper()
	r, e := hostbridge.Load(hostbridge.Root(f.home))
	if e != nil {
		t.Fatal(e)
	}
	for _, w := range r.Workspaces {
		for _, agent := range w.Agents {
			if agent.Name == "worker" {
				return agent
			}
		}
	}
	t.Fatal("worker not registered")
	return hostbridge.Agent{}
}

func TestBridgeAddAdapterPresets(t *testing.T) {
	for adapter, wantArgs := range map[string][]string{
		"claude": {"claude", "-p"},
		"codex":  {"codex", "exec", "--skip-git-repo-check", "-"},
		"hermes": {"hermes", "chat", "--query-file", "-", "--oneshot"},
		"cursor": {"cursor-agent", "-p"},
		"omp":    {"omp", "-p"},
	} {
		t.Run(adapter, func(t *testing.T) {
			bin := fakeBridgeBinaries(t, "claude", "codex", "hermes", "cursor-agent", "omp")
			f := newHookFixture(t)
			cwd := t.TempDir()
			out := f.run(t, "bridge", "add", "--as", "worker", "--adapter", adapter, "--cwd", cwd)
			agent := bridgeAgentRuntime(t, f)
			want := append([]string{filepath.Join(bin, wantArgs[0])}, wantArgs[1:]...)
			if agent.Runtime == nil || !reflect.DeepEqual(agent.Runtime.Argv, want) || agent.Runtime.CWD != cwd || agent.Runtime.Adapter != adapter || !agent.Jobs["wake"] || !agent.Jobs["answers"] {
				t.Fatalf("runtime %+v jobs %v", agent.Runtime, agent.Jobs)
			}
			if out["adapter"] != adapter || out["cwd"] != cwd {
				t.Fatalf("result %v", out)
			}
		})
	}
}

func TestBridgeAddAdapterDefaultsAndFallbacks(t *testing.T) {
	bin := fakeBridgeBinaries(t, "agent", "agentctl")
	f := newHookFixture(t)
	wd := t.TempDir()
	f.a.Getwd = func() (string, error) { return wd, nil }
	f.run(t, "bridge", "add", "--as", "worker", "--adapter", "cursor", "--agentctl", "agentctl", "--wake=false")
	agent := bridgeAgentRuntime(t, f)
	if agent.Runtime == nil || agent.Runtime.Argv[0] != filepath.Join(bin, "agent") || agent.Runtime.CWD != wd || agent.Runtime.Agentctl != filepath.Join(bin, "agentctl") || agent.Jobs["wake"] {
		t.Fatalf("cursor fallback %+v jobs %v", agent.Runtime, agent.Jobs)
	}
}

func TestBridgeAddAdapterFailsClosed(t *testing.T) {
	fakeBridgeBinaries(t, "claude")
	f := newHookFixture(t)
	dir := t.TempDir()
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"--adapter", "claude", "--runtime", filepath.Join(dir, "r.json")}, 2},
		{[]string{"--adapter", "bogus"}, 2},
		{[]string{"--cwd", dir}, 2},
		{[]string{"--agentctl", "agentctl"}, 2},
		{[]string{"--adapter", "codex", "--cwd", dir}, 1},
		{[]string{"--adapter", "claude", "--cwd", filepath.Join(dir, "missing")}, 1},
		{[]string{"--adapter", "claude", "--cwd", dir, "--agentctl", "agentctl"}, 1},
	} {
		f.out.Reset()
		argv := append([]string{"--json", "--base-url", f.server.URL, "bridge", "add", "--as", "worker"}, tc.args...)
		if code := f.a.Run(argv); code != tc.code {
			t.Errorf("%v exit=%d want %d: %s", tc.args, code, tc.code, f.out)
		}
	}
	if r, _ := hostbridge.Load(hostbridge.Root(f.home)); len(r.Workspaces) != 0 && len(r.Workspaces[0].Agents) != 0 {
		t.Fatalf("failed add registered: %+v", r.Workspaces)
	}
}

// --adapter replaces a previous runtime; a bare re-add keeps it.
func TestBridgeAddAdapterReplacesPreviousRuntime(t *testing.T) {
	bin := fakeBridgeBinaries(t, "claude", "codex")
	f := newHookFixture(t)
	cwd := t.TempDir()
	f.run(t, "bridge", "add", "--as", "worker", "--adapter", "claude", "--cwd", cwd)
	f.run(t, "bridge", "add", "--as", "worker", "--adapter", "codex", "--cwd", cwd)
	if agent := bridgeAgentRuntime(t, f); agent.Runtime == nil || agent.Runtime.Argv[0] != filepath.Join(bin, "codex") || agent.Runtime.Adapter != "codex" {
		t.Fatalf("adapter not replaced: %+v", agent.Runtime)
	}
	f.run(t, "bridge", "add", "--as", "worker", "--git")
	agent := bridgeAgentRuntime(t, f)
	if agent.Runtime == nil || agent.Runtime.Adapter != "codex" || !agent.Jobs["wake"] || !agent.Jobs["git"] {
		t.Fatalf("bare re-add lost runtime: %+v %v", agent.Runtime, agent.Jobs)
	}
	f.run(t, "bridge", "add", "--as", "worker", "--wake=false")
	if agent = bridgeAgentRuntime(t, f); agent.Runtime == nil || agent.Jobs["wake"] {
		t.Fatalf("--wake=false: %+v %v", agent.Runtime, agent.Jobs)
	}
}

func TestBridgeStatusSummarizesAgents(t *testing.T) {
	fakeBridgeBinaries(t, "claude")
	f := newHookFixture(t)
	empty := f.run(t, "bridge", "status")
	if empty["registrations"] != float64(0) || !strings.Contains(anyString(empty["next"]), "--adapter") {
		t.Fatalf("empty status %v", empty)
	}
	f.run(t, "bridge", "add", "--as", "worker")
	status := f.run(t, "bridge", "status")
	rows := asSlice(status["agents"])
	if len(rows) != 1 {
		t.Fatalf("status %v", status)
	}
	row := asMap(rows[0])
	if row["agent"] != "worker" || row["answers"] != true || row["wake"] != false || row["adapter"] != nil || row["ready"] != false || !strings.HasPrefix(anyString(row["reason"]), "wake_off: no runtime") || anyString(row["workspace_id"]) == "" {
		t.Fatalf("row %v", row)
	}
	f.run(t, "bridge", "add", "--as", "worker", "--adapter", "claude", "--cwd", t.TempDir())
	row = asMap(asSlice(f.run(t, "bridge", "doctor")["agents"])[0])
	if row["adapter"] != "claude" || row["wake"] != true || row["ready"] != false || row["reason"] != "service_stopped: run anx bridge start" {
		t.Fatalf("doctor row %v", row)
	}
}

func TestBridgeAgentSummaryReadiness(t *testing.T) {
	w := hostbridge.Workspace{ID: "ws", BaseURL: "https://x", HostID: "h"}
	agent := hostbridge.Agent{Name: "worker", ActorID: "a", Jobs: map[string]bool{"answers": true, "wake": true}, Runtime: &hostbridge.Runtime{Argv: []string{"/bin/cat"}}}
	w.Agents = []hostbridge.Agent{agent}
	r := hostbridge.Registry{Workspaces: []hostbridge.Workspace{w}}
	key := hostbridge.AgentKey(w, agent)
	now := time.Now()
	state := &localBridgeState{At: now, Ready: map[string]bool{key + "\x00answers": true, key + "\x00wake": true}}
	if row := bridgeAgentSummaries(r, true, state, now)[0]; row["ready"] != true || row["adapter"] != "custom" || row["reason"] != nil {
		t.Fatalf("ready row %v", row)
	}
	state.Ready[key+"\x00wake"] = false
	if row := bridgeAgentSummaries(r, true, state, now)[0]; row["ready"] != false || row["reason"] != "job_not_ready: run anx bridge doctor; settle stuck wake receipts with anx bridge reconcile --as worker --workspace ws --dry-run" {
		t.Fatalf("not ready row %v", row)
	}
	if row := bridgeAgentSummaries(r, true, state, now.Add(time.Minute))[0]; row["ready"] != false || !strings.HasPrefix(anyString(row["reason"]), "status_stale") {
		t.Fatalf("stale row %v", row)
	}
}

func TestWakeWebhookCommands(t *testing.T) {
	type call struct {
		method, path string
		body         map[string]any
	}
	calls := []call{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := call{method: r.Method, path: r.URL.EscapedPath()}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &c.body)
		calls = append(calls, c)
		switch r.Method {
		case "POST":
			w.WriteHeader(201)
			io.WriteString(w, `{"id":"sub_1","kind":"webhook","label":"wake webhook","secret":"s3cr3t","state":"none","attempts":0}`)
		case "GET":
			io.WriteString(w, `{"subscriptions":[{"id":"sub_1","kind":"webhook","label":"wake webhook","endpoint_host":"hooks.example.com","enabled":true,"created_at":"2026-12-01T00:00:00Z"}]}`)
		case "DELETE":
			if strings.HasSuffix(r.URL.Path, "/missing") {
				w.WriteHeader(404)
				io.WriteString(w, `{"error":{"code":"not_found","message":"subscription not found"}}`)
				return
			}
			io.WriteString(w, `{"id":"sub_1","enabled":false}`)
		}
	}))
	defer server.Close()
	a := newTestApp(t)
	a.Stderr = &bytes.Buffer{}
	cfg := config.Resolved{BaseURL: server.URL, AccessToken: "agent", Timeout: 10 * time.Second}
	run := func(args ...string) (string, *commandResult, error) {
		t.Helper()
		return a.runCommand(context.Background(), args, cfg)
	}
	name, res, err := run("wake", "webhook", "set", "https://hooks.example.com/anx")
	if err != nil || name != "wake webhook set" || !strings.Contains(res.Text+anyString(commandResultBody(res)["secret"]), "s3cr3t") {
		t.Fatalf("set %s %+v %v", name, res, err)
	}
	if _, _, err = run("wake", "webhook", "set", "https://hooks.example.com/b", "--label=laptop"); err != nil {
		t.Fatal(err)
	}
	if name, res, err = run("wake", "webhook", "list"); err != nil || name != "wake webhook list" || !strings.Contains(res.Text+fmt.Sprint(res.Data), "hooks.example.com") {
		t.Fatalf("list %+v %v", res, err)
	}
	if _, _, err = run("wake", "webhook", "remove", "sub_1"); err != nil {
		t.Fatal(err)
	}
	_, _, err = run("wake", "webhook", "remove", "missing")
	if errnorm.ExitCode(err) != 3 {
		t.Fatalf("missing remove exit=%d %v", errnorm.ExitCode(err), err)
	}
	want := []call{
		{"POST", "/agent-inbox/subscriptions", map[string]any{"kind": "webhook", "label": "wake webhook", "url": "https://hooks.example.com/anx"}},
		{"POST", "/agent-inbox/subscriptions", map[string]any{"kind": "webhook", "label": "laptop", "url": "https://hooks.example.com/b"}},
		{"GET", "/agent-inbox/subscriptions", nil},
		{"DELETE", "/agent-inbox/subscriptions/sub_1", nil},
		{"DELETE", "/agent-inbox/subscriptions/missing", nil},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls %+v", calls)
	}
	for command, class := range map[string]string{"wake webhook list": "read_only", "wake webhook set": "remote_coordination_write", "wake webhook remove": "remote_coordination_write"} {
		if got := commandSideEffectClass(command); got != class {
			t.Errorf("%s: %s", command, got)
		}
	}
}

func TestWakeWebhookUsageBeforeHostResolution(t *testing.T) {
	for _, args := range [][]string{
		{"wake", "bogus"}, {"wake", "webhook"}, {"wake", "webhook", "bogus"},
		{"wake", "webhook", "set"}, {"wake", "webhook", "set", "http://insecure.example.com"},
		{"wake", "webhook", "set", "https://a.example.com", "https://b.example.com"},
		{"wake", "webhook", "set", "https://a.example.com", "--label", ""},
		{"wake", "webhook", "set", "https://a.example.com", "--label", "a", "--label", "b"},
		{"wake", "webhook", "list", "extra"}, {"wake", "webhook", "list", "--label", "x"},
		{"wake", "webhook", "remove"}, {"wake", "webhook", "remove", "a", "b"},
	} {
		a := newTestApp(t)
		a.Getenv = func(string) string { return "" }
		a.UserHomeDir = func() (string, error) { return t.TempDir(), nil }
		a.Stderr = &bytes.Buffer{}
		a.Stdout = &bytes.Buffer{}
		if code := a.Run(args); code != 2 {
			t.Errorf("%v returned %d: %s", args, code, a.Stdout)
		}
	}
	if _, err := parseWakeCommand([]string{"webhook", "set", "https://a.example.com"}); err != nil {
		t.Fatal(err)
	}
	var usage *errnorm.Error
	if _, err := parseWakeCommand([]string{"webhook", "nope"}); !errors.As(err, &usage) || usage.Code != "unknown_subcommand" {
		t.Fatalf("unknown subcommand %v", err)
	}
}
