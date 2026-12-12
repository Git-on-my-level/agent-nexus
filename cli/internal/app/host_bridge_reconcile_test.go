package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/integrations"
)

type reconcileFixture struct {
	t     *testing.T
	home  string
	app   *App
	out   interface{ Reset() }
	read  func() []byte
	dirs  map[string]string // "<workspace>/<agent>" -> resume namespace
	works map[string]hostbridge.Workspace
}

// newReconcileFixture registers worker and helper in ws-a and worker in ws-b,
// each with its own resume namespace, under a temporary HOME.
func newReconcileFixture(t *testing.T) *reconcileFixture {
	t.Helper()
	home := t.TempDir()
	a, stdout := workspaceTestApp(t, home, home, nil)
	f := &reconcileFixture{t: t, home: home, app: a, out: stdout, read: stdout.Bytes, dirs: map[string]string{}, works: map[string]hostbridge.Workspace{}}
	runtime := &hostbridge.Runtime{Argv: []string{"/bin/cat"}, CWD: home}
	e := hostbridge.Update(context.Background(), hostbridge.Root(home), func(r *hostbridge.Registry) error {
		for _, ws := range []struct{ id, base string }{{"ws-a", "https://a.example"}, {"ws-b", "https://b.example"}} {
			w := hostbridge.Workspace{ID: ws.id, BaseURL: ws.base, HostID: "host-" + ws.id, ConfigDir: home}
			names := []string{"worker"}
			if ws.id == "ws-a" {
				names = append(names, "helper")
			}
			for _, name := range names {
				dir := filepath.Join(home, "ns", ws.id, hostbridge.Namespace(ws.base, "actor-"+name))
				if err := os.MkdirAll(filepath.Join(dir, "runtime-receipts"), 0700); err != nil {
					return err
				}
				f.dirs[ws.id+"/"+name] = dir
				agent := hostbridge.Agent{Name: name, ActorID: "actor-" + name, Jobs: map[string]bool{"answers": true, "wake": true}, RegistryDirs: []string{dir}, Policy: hostbridge.Policy{MaxAttempts: 5, Timeout: time.Minute}, Runtime: runtime}
				if err := hostbridge.Register(r, w, agent); err != nil {
					return err
				}
				w.Agents = append(w.Agents, agent)
			}
			f.works[ws.id] = w
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	return f
}

func (f *reconcileFixture) receipt(key, wake string, r runtimeWakeReceipt) string {
	f.t.Helper()
	r.Wake = wake
	if r.Instance == "" {
		r.Instance = "runtime-fixture"
	}
	path := filepath.Join(f.dirs[key], "runtime-receipts", integrations.Digest(key+"\x00"+wake)+".json")
	if e := integrations.PrivateWrite(path, integrations.JSON(r)); e != nil {
		f.t.Fatal(e)
	}
	old := time.Now().Add(-2 * time.Hour)
	if e := os.Chtimes(path, old, old); e != nil {
		f.t.Fatal(e)
	}
	return path
}

func (f *reconcileFixture) run(wantCode int, args ...string) map[string]any {
	f.t.Helper()
	f.out.Reset()
	argv := append([]string{"--json", "bridge", "reconcile"}, args...)
	if code := f.app.Run(argv); code != wantCode {
		f.t.Fatalf("%v exit=%d want %d: %s", args, code, wantCode, f.read())
	}
	var doc map[string]any
	if e := json.Unmarshal(f.read(), &doc); e != nil {
		f.t.Fatal(e, string(f.read()))
	}
	return asMap(doc["result"])
}

func readReceipt(t *testing.T, path string) runtimeWakeReceipt {
	t.Helper()
	raw, e := integrations.PrivateRead(path)
	if e != nil {
		t.Fatal(e)
	}
	var r runtimeWakeReceipt
	if e = json.Unmarshal(raw, &r); e != nil {
		t.Fatal(e)
	}
	return r
}

func TestBridgeReconcileDryRunMutatesNothing(t *testing.T) {
	f := newReconcileFixture(t)
	path := f.receipt("ws-a/worker", "wake-stuck", runtimeWakeReceipt{State: "uncertain"})
	f.receipt("ws-a/worker", "wake-done", runtimeWakeReceipt{State: "acknowledged"})
	before, _ := os.ReadFile(path)
	for _, args := range [][]string{{"--dry-run"}, {}, {"--dry-run", "--outcome", "completed"}} {
		out := f.run(0, args...)
		rows := asSlice(out["receipts"])
		if out["dry_run"] != true || out["reconciled"] != float64(0) || len(rows) != 1 {
			t.Fatalf("%v: %v", args, out)
		}
		row := asMap(rows[0])
		if row["wakeup_id"] != "wake-stuck" || row["workspace_id"] != "ws-a" || row["agent"] != "worker" || row["state"] != "uncertain" || !strings.HasPrefix(anyString(row["action"]), "would_") {
			t.Fatalf("row %v", row)
		}
		if age, _ := row["age_seconds"].(float64); age < 3600 {
			t.Fatalf("age %v", row)
		}
		if !strings.Contains(anyString(out["next"]), "anx bridge reconcile --all --yes --outcome") {
			t.Fatalf("next %v", out["next"])
		}
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("dry run rewrote the receipt")
	}
	if _, e := os.Stat(filepath.Join(filepath.Dir(path), "reconciled")); !os.IsNotExist(e) {
		t.Fatal("dry run archived a receipt")
	}
}

func TestBridgeReconcileRestoresResumeNamespace(t *testing.T) {
	f := newReconcileFixture(t)
	w := f.works["ws-a"]
	agent := w.Agents[0]
	dir := f.dirs["ws-a/worker"]
	path := f.receipt("ws-a/worker", "wake-stuck", runtimeWakeReceipt{State: "executing", PID: 0})
	check := inspectBridgeResumeCheck(dir, w, agent)
	if check["ok"] != false || !strings.Contains(anyString(check["error"]), "runtime outcome uncertain") {
		t.Fatalf("stuck check %v", check)
	}
	if !strings.Contains(anyString(check["repair"]), "anx bridge reconcile --as worker --workspace ws-a --dry-run") || check["reconcile_command"] != "anx bridge reconcile --as worker --workspace ws-a --dry-run" {
		t.Fatalf("repair hint %v", check)
	}
	if checkRuntimeReceipts(dir) == nil {
		t.Fatal("dispatch not fenced before reconcile")
	}
	for _, outcome := range []string{"failed", "completed", "discard"} {
		state := map[string]string{"completed": "delivered", "failed": "failed", "discard": "acknowledged"}[outcome]
		f.receipt("ws-a/worker", "wake-stuck", runtimeWakeReceipt{State: "uncertain"})
		out := f.run(0, "--as", "worker", "--workspace", "ws-a", "--yes", "--outcome", outcome)
		if out["dry_run"] != false || out["reconciled"] != float64(1) || out["next"] != nil {
			t.Fatalf("%s: %v", outcome, out)
		}
		r := readReceipt(t, path)
		if r.State != state || r.Wake != "wake-stuck" || r.PID != 0 || (outcome == "failed") != (r.Failure == runtimeFailedCode) {
			t.Fatalf("%s receipt %+v", outcome, r)
		}
		if outcome == "failed" {
			rows := asSlice(f.run(0, "--dry-run")["receipts"])
			if len(rows) != 1 || asMap(rows[0])["action"] != "pending_failure_report" {
				t.Fatalf("pending failure: %v", rows)
			}
		}
		if check = inspectBridgeResumeCheck(dir, w, agent); check["ok"] != true || check["status"] != "ready" {
			t.Fatalf("%s check %v", outcome, check)
		}
		if e := checkRuntimeReceipts(dir); e != nil {
			t.Fatalf("%s dispatch still fenced: %v", outcome, e)
		}
	}
	archived, e := os.ReadDir(filepath.Join(dir, "runtime-receipts", "reconciled"))
	if e != nil || len(archived) != 3 {
		t.Fatalf("archive %v %v", archived, e)
	}
	// Settled receipts are not listed again.
	if out := f.run(0, "--dry-run"); len(asSlice(out["receipts"])) != 0 {
		t.Fatalf("settled receipt relisted %v", out)
	}
}

func TestBridgeReconcileRefusesRunningWake(t *testing.T) {
	f := newReconcileFixture(t)
	running := f.receipt("ws-a/worker", "wake-running", runtimeWakeReceipt{State: "executing", PID: os.Getpid()})
	stuck := f.receipt("ws-a/helper", "wake-stuck", runtimeWakeReceipt{State: "executing"})
	out := f.run(0, "--workspace", "ws-a", "--yes", "--outcome", "discard")
	if out["reconciled"] != float64(1) || out["refused"] != float64(1) {
		t.Fatalf("result %v", out)
	}
	for _, raw := range asSlice(out["receipts"]) {
		row := asMap(raw)
		if row["wakeup_id"] == "wake-running" && (row["action"] != "refused" || !strings.HasPrefix(anyString(row["refused"]), "wake_running") || row["pid"] != float64(os.Getpid())) {
			t.Fatalf("running row %v", row)
		}
	}
	if r := readReceipt(t, running); r.State != "executing" || r.PID != os.Getpid() {
		t.Fatalf("running receipt changed %+v", r)
	}
	if r := readReceipt(t, stuck); r.State != "acknowledged" {
		t.Fatalf("stuck receipt %+v", r)
	}
	// A live namespace owner also fences an executing receipt without a PID.
	dir := f.dirs["ws-b/worker"]
	path := f.receipt("ws-b/worker", "wake-live", runtimeWakeReceipt{State: "executing"})
	unlock, e := lockAskBridge(filepath.Join(dir, "consumer.lock"))
	if e != nil {
		t.Fatal(e)
	}
	defer unlock()
	if out = f.run(0, "--workspace", "ws-b", "--yes", "--outcome", "discard"); out["refused"] != float64(1) || out["reconciled"] != float64(0) {
		t.Fatalf("live owner %v", out)
	}
	if r := readReceipt(t, path); r.State != "executing" {
		t.Fatalf("live receipt changed %+v", r)
	}
}

func TestBridgeReconcileFiltersByAgentAndWorkspace(t *testing.T) {
	f := newReconcileFixture(t)
	f.receipt("ws-a/worker", "wake-a-worker", runtimeWakeReceipt{State: "uncertain"})
	f.receipt("ws-a/helper", "wake-a-helper", runtimeWakeReceipt{State: "uncertain"})
	f.receipt("ws-b/worker", "wake-b-worker", runtimeWakeReceipt{State: "uncertain"})
	wakes := func(out map[string]any) string {
		ids := []string{}
		for _, raw := range asSlice(out["receipts"]) {
			ids = append(ids, anyString(asMap(raw)["wakeup_id"]))
		}
		return strings.Join(ids, ",")
	}
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{nil, []string{"wake-a-helper", "wake-a-worker", "wake-b-worker"}},
		{[]string{"--as", "worker"}, []string{"wake-a-worker", "wake-b-worker"}},
		{[]string{"--workspace", "ws-a"}, []string{"wake-a-helper", "wake-a-worker"}},
		{[]string{"--as", "worker", "--workspace", "ws-b"}, []string{"wake-b-worker"}},
		{[]string{"--as", "helper", "--workspace", "ws-b"}, nil},
		{[]string{"--wakeup-id", "wake-a-helper"}, []string{"wake-a-helper"}},
	} {
		got := strings.Split(wakes(f.run(0, append(tc.args, "--dry-run")...)), ",")
		if len(tc.want) == 0 && got[0] == "" {
			continue
		}
		have := map[string]bool{}
		for _, id := range got {
			have[id] = true
		}
		if len(got) != len(tc.want) {
			t.Fatalf("%v got %v want %v", tc.args, got, tc.want)
		}
		for _, id := range tc.want {
			if !have[id] {
				t.Fatalf("%v got %v want %v", tc.args, got, tc.want)
			}
		}
	}
	// Applying a filtered reconcile leaves other registrations untouched.
	f.run(0, "--as", "worker", "--workspace", "ws-b", "--yes", "--outcome", "discard")
	if left := wakes(f.run(0, "--dry-run")); left != "wake-a-worker,wake-a-helper" && left != "wake-a-helper,wake-a-worker" {
		t.Fatalf("remaining %q", left)
	}
}

func TestBridgeReconcileUsageErrors(t *testing.T) {
	f := newReconcileFixture(t)
	for _, args := range [][]string{
		{"--outcome", "maybe"}, {"--dry-run", "--yes"}, {"extra"}, {"--bogus"},
		// --yes never defaults the outcome or the target.
		{"--as", "worker", "--yes"}, {"--yes", "--outcome", "discard"},
		{"--all", "--as", "worker", "--yes", "--outcome", "discard"}, {"--all"},
		{"--force"}, {"--as", "worker", "--force", "--outcome", "discard"},
	} {
		f.out.Reset()
		if code := f.app.Run(append([]string{"--json", "bridge", "reconcile"}, args...)); code != 2 {
			t.Errorf("%v exit=%d: %s", args, code, f.read())
		}
	}
}

// A restarted service owns the namespace, but the recorded runtime and the
// bridge that launched it are gone, so the stale wake can be settled.
func TestBridgeReconcileSettlesDeadPIDUnderLiveService(t *testing.T) {
	f := newReconcileFixture(t)
	done := exec.Command("true")
	if e := done.Run(); e != nil {
		t.Skip("cannot spawn a short-lived process")
	}
	dead := done.Process.Pid
	if bridgeProcessAlive(dead) {
		t.Skip("finished pid reused")
	}
	dir := f.dirs["ws-a/worker"]
	// Without a recorded runtime, a live namespace owner still refuses.
	legacy := f.receipt("ws-a/worker", "wake-prestart", runtimeWakeReceipt{State: "executing", PID: dead})
	path := f.receipt("ws-a/worker", "wake-crashed", runtimeWakeReceipt{State: "executing", PID: dead, RuntimePID: dead, RuntimePGID: dead})
	unlock, e := lockAskBridge(filepath.Join(dir, "consumer.lock"))
	if e != nil {
		t.Fatal(e)
	}
	defer unlock()
	if out := f.run(0, "--as", "worker", "--workspace", "ws-a", "--yes", "--outcome", "failed"); out["reconciled"] != float64(1) || out["refused"] != float64(1) {
		t.Fatalf("result %v", out)
	}
	if r := readReceipt(t, legacy); r.State != "executing" {
		t.Fatalf("pre-start receipt settled under a live owner %+v", r)
	}
	if r := readReceipt(t, path); r.State != "failed" || r.Failure != runtimeFailedCode {
		t.Fatalf("receipt %+v", r)
	}
}

// A wake stopped by its timeout records an uncertain outcome, not a run
// that still looks in progress.
func TestBridgeWakeInterruptionRecordsUncertainReceipt(t *testing.T) {
	h, runtime := newWakeSessionHarness(t, "claude")
	slow := filepath.Join(h.root, "slow")
	if e := os.WriteFile(slow, []byte("#!/bin/sh\nexec sleep 5\n"), 0700); e != nil {
		t.Fatal(e)
	}
	runtime.Argv = []string{slow}
	item := map[string]any{"wakeup_id": "wake-slow", "target_actor_id": "actor", "delivery_status": "requested", "trigger_text": "ping"}
	if e := h.a.deliverRuntimeWake(context.Background(), h.cfg, h.dir, runtime, item, nil, 200*time.Millisecond); e == nil || !strings.Contains(e.Error(), "interrupted") {
		t.Fatalf("err %v", e)
	}
	found, e := stuckRuntimeReceipts(h.dir)
	if e != nil || len(found) != 1 || found[0].receipt.State != "uncertain" || found[0].receipt.PID != 0 || found[0].receipt.Wake != "wake-slow" {
		t.Fatalf("receipts %+v %v", found, e)
	}
}

// A live runtime process group refuses even after its bridge died; --force
// settles it once the operator has confirmed it is idle.
func TestBridgeReconcileChecksRuntimeProcessGroup(t *testing.T) {
	f := newReconcileFixture(t)
	child := exec.CommandContext(context.Background(), "sleep", "30")
	configureAnswerCommand(child)
	if e := child.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	done := exec.Command("true")
	if e := done.Run(); e != nil || bridgeProcessAlive(done.Process.Pid) {
		t.Skip("no dead bridge pid: ", e)
	}
	pid := child.Process.Pid
	path := f.receipt("ws-a/worker", "wake-live-runtime", runtimeWakeReceipt{State: "executing", PID: done.Process.Pid, RuntimePID: pid, RuntimePGID: bridgeRuntimeGroup(pid)})
	out := f.run(0, "--wakeup-id", "wake-live-runtime", "--yes", "--outcome", "failed")
	row := asMap(asSlice(out["receipts"])[0])
	reason := anyString(row["refused"])
	if out["refused"] != float64(1) || !strings.HasPrefix(reason, "wake_running: runtime process") || !strings.Contains(reason, "anx bridge stop") || !strings.Contains(reason, "--force") || row["runtime_pid"] != float64(pid) {
		t.Fatalf("live runtime %v", out)
	}
	if r := readReceipt(t, path); r.State != "executing" {
		t.Fatalf("live runtime receipt changed %+v", r)
	}
	out = f.run(0, "--wakeup-id", "wake-live-runtime", "--yes", "--outcome", "failed", "--force")
	if out["reconciled"] != float64(1) || !strings.HasPrefix(anyString(asMap(asSlice(out["receipts"])[0])["forced"]), "wake_running") {
		t.Fatalf("forced %v", out)
	}
	if r := readReceipt(t, path); r.State != "failed" || r.RuntimePID != 0 || r.RuntimePGID != 0 {
		t.Fatalf("forced receipt %+v", r)
	}
}

func TestBridgeReconcileBusyMessagesNameRemedies(t *testing.T) {
	for _, r := range []runtimeWakeReceipt{{State: "executing", PID: os.Getpid()}, {State: "executing"}} {
		reason := runtimeReceiptBusy(r, true)
		if !strings.Contains(reason, "anx bridge stop") || !strings.Contains(reason, "--yes --outcome <completed|failed|discard> --force") {
			t.Fatalf("reason %q", reason)
		}
	}
}
