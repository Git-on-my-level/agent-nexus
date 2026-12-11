package app

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/hostidentity"
	"agent-nexus-cli/internal/integrations"
)

// wakeSessionHarness drives deliverRuntimeWake against a fake core and a fake
// runtime binary that logs each invocation's argv and stdin prompt.
type wakeSessionHarness struct {
	t       *testing.T
	a       *App
	cfg     config.Resolved
	dir     string
	root    string
	home    string
	log     string
	expire  string
	active  string
	fails   atomic.Int32
	entries atomic.Int32
	wakes   int
}

var wakeSessionThreadEntries = []string{
	`{"id":"ev1","kind":"message","created_at":"2026-01-01T00:00:00Z","actor":{"id":"human","display":"Pat","kind":"human"},"body":"first question about the launch"}`,
	`{"id":"ev2","kind":"message","created_at":"2026-01-01T00:05:00Z","actor":{"id":"human","display":"Pat","kind":"human"},"body":"second reply with a follow-up"}`,
	`{"id":"ev3","kind":"message","created_at":"2026-01-01T00:10:00Z","actor":{"id":"human","display":"Pat","kind":"human"},"body":"third nudge"}`,
}

// fakeRuntimeScript fails a resume with an unknown-session error while the
// expire marker exists; codex mode prints a JSON thread.started event.
func newWakeSessionHarness(t *testing.T, adapter string) (*wakeSessionHarness, hostbridge.Runtime) {
	t.Helper()
	if testing.Short() {
		t.Skip("real process integration")
	}
	h := &wakeSessionHarness{t: t, root: t.TempDir(), home: t.TempDir()}
	h.entries.Store(1)
	h.log = filepath.Join(h.root, "invocations")
	h.expire = filepath.Join(h.root, "expire")
	h.active = filepath.Join(h.root, "active")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/artifacts/"):
			fmt.Fprint(w, `{"subject_ref":"card:work","trigger":{"text":"wake"}}`)
		case r.URL.Path == "/agent-wakeups/claim", r.URL.Path == "/agent-wakeups/complete":
			fmt.Fprint(w, `{}`)
		case r.URL.Path == "/agent-wakeups/fail":
			h.fails.Add(1)
			fmt.Fprint(w, `{}`)
		case r.URL.Path == "/inbox/threads/thr-1":
			n := int(h.entries.Load())
			fmt.Fprintf(w, `{"thread":{"thread_id":"thr-1","subject":"Launch","turn":"agent"},"entries":[%s]}`, strings.Join(wakeSessionThreadEntries[:n], ","))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	h.a, _ = workspaceTestApp(t, h.home, h.home, map[string]string{"ANX_CONFIG_DIR": h.root})
	_, key, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = hostidentity.SaveAt(h.root, hostidentity.Host{ID: "host", KeyID: "key", Slug: "fixture", WorkspaceID: "ws", BaseURL: server.URL}, key); e != nil {
		t.Fatal(e)
	}
	h.dir = filepath.Join(h.root, "answer-resumes", hostbridge.Namespace(server.URL, "actor"))
	if e = os.MkdirAll(h.dir, 0700); e != nil {
		t.Fatal(e)
	}
	h.cfg = config.Resolved{BaseURL: server.URL, As: "worker", ActorID: "actor", ConfigDir: h.root, AccessToken: "fixture", Timeout: time.Second, Sources: map[string]string{"base_url": "fixture"}}
	script := filepath.Join(h.root, adapter)
	// Startup error for an unknown session, and (with the active marker) a
	// resumed agent that worked, then failed mentioning "thread not found".
	resumed := `case " $* " in *" --resume "*) resumed=1;; esac`
	missing := `echo 'Error: No conversation found with session ID: x' >&2`
	active := `echo 'Looked it up: thread not found in the tracker'; echo 'thread not found' >&2`
	fresh := ""
	if adapter == "codex" {
		resumed = `case " $* " in *" resume "*) resumed=1;; esac`
		missing = `echo 'Error: thread not found: x' >&2`
		active = `printf '{"type":"turn.started"}\n{"type":"item.completed","item":{"type":"command_execution"}}\n{"type":"error","message":"thread not found"}\n'; echo 'thread not found' >&2`
		fresh = `[ -n "$resumed" ] || printf '{"type":"thread.started","thread_id":"thread-%s"}\n{"type":"turn.completed"}\n' "$$"`
	}
	body := "#!/bin/sh\nresumed=\n" + resumed + "\n" +
		"{ printf 'ARGV %s\\n' \"$*\"; cat; printf '\\n=====\\n'; } >> " + integrations.ShellQuote(h.log) + "\n" +
		"if [ -n \"$resumed\" ] && [ -e " + integrations.ShellQuote(h.active) + " ]; then " + active + "; exit 1; fi\n" +
		"if [ -n \"$resumed\" ] && [ -e " + integrations.ShellQuote(h.expire) + " ]; then " + missing + "; exit 1; fi\n" +
		fresh + "\nexit 0\n"
	if e = os.WriteFile(script, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
	preset, _ := hostbridge.LookupAdapterPreset(adapter)
	return h, hostbridge.Runtime{Argv: append([]string{script}, preset.Args...), CWD: h.root, Adapter: adapter}
}

// wake delivers one thread wake and returns the invocations it caused.
func (h *wakeSessionHarness) wake(r hostbridge.Runtime) []string {
	h.t.Helper()
	before := h.invocations()
	h.wakes++
	item := map[string]any{"wakeup_id": fmt.Sprintf("wake-%d", h.wakes), "target_actor_id": "actor", "delivery_status": "requested", "inbox_thread_id": "thr-1", "thread_id": "thr-1", "trigger_text": "reply"}
	if e := h.a.deliverRuntimeWake(context.Background(), h.cfg, h.dir, r, item, nil, 10*time.Second); e != nil {
		h.t.Fatal(e)
	}
	return h.invocations()[len(before):]
}

func (h *wakeSessionHarness) invocations() []string {
	raw, e := os.ReadFile(h.log)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		h.t.Fatal(e)
	}
	parts := strings.Split(string(raw), "\n=====\n")
	return parts[:len(parts)-1]
}

func (h *wakeSessionHarness) session() wakeSessionEntry {
	h.t.Helper()
	s, ok := lookupWakeSession(filepath.Join(hostbridge.Root(h.home), wakeSessionFileName), wakeSessionEntry{WorkspaceID: "ws", ActorID: "actor", InboxThreadID: "thr-1"})
	if !ok {
		h.t.Fatal("no session recorded")
	}
	return s
}

func argvField(t *testing.T, invocation, flag string) string {
	t.Helper()
	first, _, _ := strings.Cut(invocation, "\n")
	fields := strings.Fields(strings.TrimPrefix(first, "ARGV "))
	for i, f := range fields {
		if f == flag && i+1 < len(fields) {
			return fields[i+1]
		}
	}
	t.Fatalf("argv %q lacks %s", first, flag)
	return ""
}

func TestBridgeWakeSessionResumeClaude(t *testing.T) {
	h, runtime := newWakeSessionHarness(t, "claude")
	// First turn: pinned new session and the full inlined thread.
	calls := h.wake(runtime)
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "ARGV -p --session-id ") || !strings.Contains(calls[0], "first question about the launch") {
		t.Fatalf("first turn %q", calls)
	}
	id := argvField(t, calls[0], "--session-id")
	if s := h.session(); s.SessionID != id || s.Adapter != "claude" || s.LastEventID != "ev1" {
		t.Fatalf("stored %+v want %s", s, id)
	}
	// Second turn on the same thread resumes with only the new reply.
	h.entries.Store(2)
	calls = h.wake(runtime)
	if len(calls) != 1 || argvField(t, calls[0], "--resume") != id || strings.Contains(calls[0], "--session-id") {
		t.Fatalf("resume turn %q", calls)
	}
	if !strings.Contains(calls[0], "second reply with a follow-up") || strings.Contains(calls[0], "first question about the launch") {
		t.Fatalf("resume prompt not incremental: %q", calls[0])
	}
	if s := h.session(); s.SessionID != id || s.LastEventID != "ev2" {
		t.Fatalf("after resume %+v", s)
	}
	// The runtime forgot the session: clear it and rerun fresh with full context.
	h.entries.Store(3)
	if e := os.WriteFile(h.expire, nil, 0600); e != nil {
		t.Fatal(e)
	}
	calls = h.wake(runtime)
	if len(calls) != 2 || argvField(t, calls[0], "--resume") != id {
		t.Fatalf("fallback calls %q", calls)
	}
	newID := argvField(t, calls[1], "--session-id")
	if newID == id || !strings.Contains(calls[1], "first question about the launch") || !strings.Contains(calls[1], "third nudge") {
		t.Fatalf("fallback turn %q", calls[1])
	}
	if s := h.session(); s.SessionID != newID || s.LastEventID != "ev3" {
		t.Fatalf("after fallback %+v", s)
	}
}

func TestBridgeWakeSessionResumeCodex(t *testing.T) {
	h, runtime := newWakeSessionHarness(t, "codex")
	calls := h.wake(runtime)
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "ARGV exec --skip-git-repo-check --json -\n") || !strings.Contains(calls[0], "first question about the launch") {
		t.Fatalf("first turn %q", calls)
	}
	id := h.session().SessionID
	if !strings.HasPrefix(id, "thread-") {
		t.Fatalf("thread id not captured: %q", id)
	}
	h.entries.Store(2)
	calls = h.wake(runtime)
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "ARGV exec --skip-git-repo-check --json resume "+id+" -\n") {
		t.Fatalf("resume turn %q", calls)
	}
	if !strings.Contains(calls[0], "second reply with a follow-up") || strings.Contains(calls[0], "first question about the launch") {
		t.Fatalf("resume prompt not incremental: %q", calls[0])
	}
	h.entries.Store(3)
	if e := os.WriteFile(h.expire, nil, 0600); e != nil {
		t.Fatal(e)
	}
	calls = h.wake(runtime)
	if len(calls) != 2 || !strings.Contains(calls[0], " resume "+id+" ") || strings.Contains(calls[1], " resume ") || !strings.Contains(calls[1], "first question about the launch") {
		t.Fatalf("fallback calls %q", calls)
	}
	if s := h.session(); s.SessionID == id || !strings.HasPrefix(s.SessionID, "thread-") || s.LastEventID != "ev3" {
		t.Fatalf("after fallback %+v (old %s)", s, id)
	}
}

// Wakes without an inbox thread, and custom runtimes, keep the plain argv.
func TestBridgeWakeSessionSkipsNonThreadAndCustomRuntimes(t *testing.T) {
	h, runtime := newWakeSessionHarness(t, "claude")
	item := map[string]any{"wakeup_id": "wake-plain", "target_actor_id": "actor", "delivery_status": "requested", "trigger_text": "ping"}
	if e := h.a.deliverRuntimeWake(context.Background(), h.cfg, h.dir, runtime, item, nil, 10*time.Second); e != nil {
		t.Fatal(e)
	}
	custom := runtime
	custom.Argv = append(append([]string{}, runtime.Argv...), "--model", "fixture")
	h.wake(custom)
	calls := h.invocations()
	if len(calls) != 2 || !strings.HasPrefix(calls[0], "ARGV -p\n") || !strings.HasPrefix(calls[1], "ARGV -p --model fixture\n") {
		t.Fatalf("calls %q", calls)
	}
	if _, ok := lookupWakeSession(filepath.Join(hostbridge.Root(h.home), wakeSessionFileName), wakeSessionEntry{WorkspaceID: "ws", ActorID: "actor", InboxThreadID: "thr-1"}); ok {
		t.Fatal("custom runtime recorded a session")
	}
}

func TestWakeSessionStorePrunesAndCaptures(t *testing.T) {
	path := filepath.Join(t.TempDir(), wakeSessionFileName)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < wakeSessionLimit+25; i++ {
		entry := wakeSessionEntry{WorkspaceID: "ws", ActorID: "actor", InboxThreadID: fmt.Sprintf("thr-%d", i), SessionID: fmt.Sprintf("s-%d", i), Adapter: "claude", UpdatedAt: base.Add(time.Duration(i) * time.Minute)}
		if e := updateWakeSessions(context.Background(), path, entry, true); e != nil {
			t.Fatal(e)
		}
	}
	f, e := readWakeSessions(path)
	if e != nil || len(f.Sessions) != wakeSessionLimit {
		t.Fatalf("pruned to %d: %v", len(f.Sessions), e)
	}
	if _, ok := lookupWakeSession(path, wakeSessionEntry{WorkspaceID: "ws", ActorID: "actor", InboxThreadID: "thr-0"}); ok {
		t.Fatal("oldest entry survived pruning")
	}
	if s, ok := lookupWakeSession(path, wakeSessionEntry{WorkspaceID: "ws", ActorID: "actor", InboxThreadID: "thr-224"}); !ok || s.SessionID != "s-224" {
		t.Fatalf("newest entry %+v", s)
	}
	if info, e := os.Stat(path); e != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("mode %v %v", info, e)
	}
	// Unsafe ids never reach argv.
	if e = updateWakeSessions(context.Background(), path, wakeSessionEntry{WorkspaceID: "ws", ActorID: "actor", InboxThreadID: "bad", SessionID: "--dangerous", UpdatedAt: base.Add(time.Hour * 24)}, true); e != nil {
		t.Fatal(e)
	}
	if _, ok := lookupWakeSession(path, wakeSessionEntry{WorkspaceID: "ws", ActorID: "actor", InboxThreadID: "bad"}); ok {
		t.Fatal("unsafe session id accepted")
	}
	for _, tc := range []struct{ out, want string }{
		{"{\"type\":\"thread.started\",\"thread_id\":\"019a-abc\"}\n", "019a-abc"},
		{"noise\n{\"id\":\"0\",\"msg\":{\"type\":\"session_configured\",\"session_id\":\"sess-1\"}}\n", "sess-1"},
		{"{\"type\":\"session.created\",\"session_id\":\"tail\"}", "tail"},
		{"{\"thread_id\":\"--flag\"}\n", ""},
	} {
		c := &wakeSessionCapture{}
		// Split writes across the line to exercise buffering.
		half := len(tc.out) / 2
		_, _ = c.Write([]byte(tc.out[:half]))
		_, _ = c.Write([]byte(tc.out[half:]))
		if got := c.SessionID(); got != tc.want {
			t.Errorf("capture %q = %q want %q", tc.out, got, tc.want)
		}
	}
	exit := func(stderr, stdout string) error {
		return &runtimeExitError{err: fmt.Errorf("exit 1"), tail: stderr, stderr: stderr, stdout: stdout}
	}
	scan := func(out string) *codexResumeScan {
		c := &codexResumeScan{}
		_, _ = c.Write([]byte(out))
		return c
	}
	for _, tc := range []struct {
		name, adapter string
		err           error
		codex         *codexResumeScan
		want          bool
	}{
		{"claude startup", "claude", exit("Error: No conversation found with session ID: x", ""), nil, true},
		{"claude generic phrase", "claude", exit("thread not found", ""), nil, false},
		{"claude agent output", "claude", exit("No conversation found with session ID: x", "I did some work"), nil, false},
		{"claude other failure", "claude", exit("rate limited", ""), nil, false},
		{"not an exit", "claude", fmt.Errorf("exec: not found"), nil, false},
		{"codex stderr startup", "codex", exit("Error: thread not found: x", ""), scan(""), true},
		{"codex error event", "codex", exit("", ""), scan(`{"type":"error","message":"no rollout found for thread id x"}` + "\n"), true},
		{"codex after turn", "codex", exit("thread not found", ""), scan(`{"type":"turn.started"}` + "\n"), false},
		{"codex after item", "codex", exit("thread not found", ""), scan(`{"type":"item.started","item":{}}` + "\n" + `{"type":"error","message":"thread not found"}` + "\n"), false},
		{"codex unrelated", "codex", exit("network down", ""), scan(""), false},
	} {
		if got := wakeSessionMissing(tc.adapter, tc.err, tc.codex); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

// A resumed turn that did work and then failed mentioning "thread not found"
// is reported as failed; it is never rerun as a fresh turn.
func TestBridgeWakeSessionNoRerunAfterAgentActivity(t *testing.T) {
	for _, adapter := range []string{"claude", "codex"} {
		t.Run(adapter, func(t *testing.T) {
			h, runtime := newWakeSessionHarness(t, adapter)
			h.wake(runtime)
			id := h.session().SessionID
			if e := os.WriteFile(h.active, nil, 0600); e != nil {
				t.Fatal(e)
			}
			h.entries.Store(2)
			calls := h.wake(runtime)
			if len(calls) != 1 || !strings.Contains(calls[0], id) {
				t.Fatalf("resume reran: %q", calls)
			}
			if h.fails.Load() != 1 {
				t.Fatalf("failed resume not reported: %d", h.fails.Load())
			}
			if s := h.session(); s.SessionID != id {
				t.Fatalf("session replaced %+v", s)
			}
		})
	}
}

// Sessions rotate to a fresh full-context turn after wakeSessionMaxResumes
// resumes or wakeSessionMaxAge.
func TestBridgeWakeSessionRotation(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		entry wakeSessionEntry
		want  bool
	}{
		{wakeSessionEntry{CreatedAt: now.Add(-time.Hour), ResumeCount: wakeSessionMaxResumes - 1}, false},
		{wakeSessionEntry{CreatedAt: now.Add(-time.Hour), ResumeCount: wakeSessionMaxResumes}, true},
		{wakeSessionEntry{CreatedAt: now.Add(-wakeSessionMaxAge + time.Minute)}, false},
		{wakeSessionEntry{CreatedAt: now.Add(-wakeSessionMaxAge)}, true},
		{wakeSessionEntry{}, true},
	} {
		if got := wakeSessionExpired(tc.entry, now); got != tc.want {
			t.Errorf("%+v: got %v", tc.entry, got)
		}
	}
	if wakeSessionMaxResumes != 12 || wakeSessionMaxAge != 24*time.Hour {
		t.Fatal("rotation caps changed; update cli/docs/host-bridge.md")
	}

	h, runtime := newWakeSessionHarness(t, "claude")
	clock := now
	h.a.now = func() time.Time { return clock }
	h.wake(runtime)
	first := h.session()
	if first.ResumeCount != 0 || !first.CreatedAt.Equal(now) {
		t.Fatalf("first %+v", first)
	}
	for i := 1; i <= wakeSessionMaxResumes; i++ {
		calls := h.wake(runtime)
		if len(calls) != 1 || argvField(t, calls[0], "--resume") != first.SessionID {
			t.Fatalf("resume %d: %q", i, calls)
		}
		if s := h.session(); s.ResumeCount != i || !s.CreatedAt.Equal(now) {
			t.Fatalf("resume %d stored %+v", i, s)
		}
	}
	calls := h.wake(runtime)
	if len(calls) != 1 || strings.Contains(calls[0], "--resume") || !strings.Contains(calls[0], "first question about the launch") {
		t.Fatalf("count rotation %q", calls)
	}
	second := h.session()
	if second.SessionID == first.SessionID || second.ResumeCount != 0 {
		t.Fatalf("after count rotation %+v", second)
	}
	clock = now.Add(wakeSessionMaxAge + time.Minute)
	calls = h.wake(runtime)
	if len(calls) != 1 || strings.Contains(calls[0], "--resume") || h.session().SessionID == second.SessionID {
		t.Fatalf("age rotation %q", calls)
	}
}

// The executing receipt names the runtime child and its process group while
// it runs; both are cleared once the outcome is recorded.
func TestBridgeWakeRecordsRuntimeProcess(t *testing.T) {
	h, runtime := newWakeSessionHarness(t, "claude")
	snapshot := filepath.Join(h.root, "snapshot")
	script := filepath.Join(h.root, "snap")
	body := "#!/bin/sh\ncat >/dev/null\nprintf '%s' \"$$\" > " + integrations.ShellQuote(snapshot+".pid") + "\ncat " + integrations.ShellQuote(h.dir) + "/runtime-receipts/*.json > " + integrations.ShellQuote(snapshot) + "\n"
	if e := os.WriteFile(script, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
	runtime.Argv = []string{script}
	item := map[string]any{"wakeup_id": "wake-snap", "target_actor_id": "actor", "delivery_status": "requested", "trigger_text": "ping"}
	if e := h.a.deliverRuntimeWake(context.Background(), h.cfg, h.dir, runtime, item, nil, 10*time.Second); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(snapshot)
	pidText, _ := os.ReadFile(snapshot + ".pid")
	var seen runtimeWakeReceipt
	if e != nil || json.Unmarshal(raw, &seen) != nil || seen.State != "executing" || fmt.Sprint(seen.RuntimePID) != string(pidText) {
		t.Fatalf("snapshot %s pid %s %v", raw, pidText, e)
	}
	if seen.RuntimePGID != bridgeRuntimeGroup(seen.RuntimePID) {
		t.Fatalf("pgid %+v", seen)
	}
	found, _ := stuckRuntimeReceipts(h.dir)
	if len(found) != 0 {
		t.Fatalf("receipt left stuck %+v", found)
	}
}

// When the started receipt cannot be persisted, the runtime is killed before
// it receives its prompt and the launch returns the recording error.
func TestBridgeRuntimeUnrecordedChildNeverGetsPrompt(t *testing.T) {
	if testing.Short() {
		t.Skip("real process integration")
	}
	root := t.TempDir()
	got := filepath.Join(root, "got")
	script := filepath.Join(root, "runtime")
	// Without the prompt the child blocks on stdin until it is killed; a
	// delivered prompt would be copied to got, followed by a marker.
	body := "#!/bin/sh\ncat > " + integrations.ShellQuote(got) + "\necho done >> " + integrations.ShellQuote(got) + "\nsleep 30\n"
	if e := os.WriteFile(script, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
	a := New()
	cfg := config.Resolved{As: "worker", BaseURL: "http://fixture.test", ConfigDir: root}
	recordErr := fmt.Errorf("disk full")
	var pid int
	start := time.Now()
	err := a.launchBridgeRuntimeObserved(context.Background(), cfg, hostbridge.Runtime{Argv: []string{script}, CWD: root}, "SECRET-PROMPT", nil, runtimeLaunchHooks{started: func(p int) error {
		pid = p
		return recordErr
	}})
	if !errors.Is(err, recordErr) {
		t.Fatalf("err %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("child was not terminated")
	}
	if pid == 0 || bridgeProcessAlive(pid) || bridgeProcessGroupAlive(bridgeRuntimeGroup(pid)) {
		t.Fatalf("runtime %d still alive", pid)
	}
	if raw, e := os.ReadFile(got); e == nil && strings.Contains(string(raw), "SECRET-PROMPT") {
		t.Fatalf("unrecorded child received the prompt: %q", raw)
	}

	// A successful record delivers the prompt as before.
	if e := os.WriteFile(script, []byte("#!/bin/sh\ncat > "+integrations.ShellQuote(got)+"\n"), 0700); e != nil {
		t.Fatal(e)
	}
	recorded := false
	if e := a.launchBridgeRuntimeObserved(context.Background(), cfg, hostbridge.Runtime{Argv: []string{script}, CWD: root}, "SECRET-PROMPT", nil, runtimeLaunchHooks{started: func(int) error { recorded = true; return nil }}); e != nil {
		t.Fatal(e)
	}
	if raw, _ := os.ReadFile(got); !recorded || string(raw) != "SECRET-PROMPT" {
		t.Fatalf("recorded=%v got %q", recorded, raw)
	}
}

// A runtime that exits 0 without reading a prompt larger than the pipe
// buffer was not delivered the wake, so the launch must fail.
func TestRuntimeTruncatedPromptIsNotDelivered(t *testing.T) {
	if testing.Short() {
		t.Skip("real process integration")
	}
	root := t.TempDir()
	script := filepath.Join(root, "runtime")
	if e := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0700); e != nil {
		t.Fatal(e)
	}
	a := New()
	cfg := config.Resolved{As: "worker", BaseURL: "http://fixture.test", ConfigDir: root}
	prompt := strings.Repeat("p", 256<<10)
	err := a.launchBridgeRuntimeObserved(context.Background(), cfg, hostbridge.Runtime{Argv: []string{script}, CWD: root}, prompt, nil, runtimeLaunchHooks{started: func(int) error { return nil }})
	if err == nil || !strings.Contains(err.Error(), "full prompt") {
		t.Fatalf("truncated prompt reported as delivered: %v", err)
	}
	// A runtime that reads its whole large prompt still succeeds.
	if e := os.WriteFile(script, []byte("#!/bin/sh\ncat >/dev/null\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := a.launchBridgeRuntimeObserved(context.Background(), cfg, hostbridge.Runtime{Argv: []string{script}, CWD: root}, prompt, nil, runtimeLaunchHooks{}); e != nil {
		t.Fatal(e)
	}
}

// Control phases send no input; a command that exits 0 at once must not be
// reported as a prompt-delivery failure.
func TestRuntimeEmptyInputFastExitSucceeds(t *testing.T) {
	if testing.Short() {
		t.Skip("real process integration")
	}
	root := t.TempDir()
	a := New()
	cfg := config.Resolved{As: "worker", BaseURL: "http://fixture.test", ConfigDir: root}
	bin, e := exec.LookPath("true")
	if e != nil {
		t.Skip("true not on PATH")
	}
	for i := 0; i < 50; i++ {
		if e := a.launchBridgeRuntimeObserved(context.Background(), cfg, hostbridge.Runtime{Argv: []string{bin}, CWD: root}, "", nil, runtimeLaunchHooks{started: func(int) error { return nil }}); e != nil {
			t.Fatalf("run %d: %v", i, e)
		}
	}
}
