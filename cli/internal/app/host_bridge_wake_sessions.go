package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/integrations"
)

// Per-thread runtime sessions let a Claude or Codex preset continue the
// conversation it already had about an inbox thread instead of re-reading the
// whole thread on every wake. The map is a local cache only: losing it, or a
// runtime forgetting a session, falls back to a fresh turn with full context.
const (
	wakeSessionFileName = "wake-sessions.json"
	wakeSessionLimit    = 200
	wakeSessionScanMax  = 64 << 10
	// A resumed session carries its whole transcript into every turn, so
	// its token cost grows with each resume. Rotate to a fresh full-context
	// turn after wakeSessionMaxResumes resumes or wakeSessionMaxAge.
	wakeSessionMaxResumes = 12
	wakeSessionMaxAge     = 24 * time.Hour
)

// Session IDs reach argv, so only plain identifiers are accepted.
var wakeSessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// Startup errors from a runtime that no longer knows a session. They are
// matched only before any agent activity (see wakeSessionMissing), so a
// fresh retry can never repeat work a resumed agent already did.
var (
	claudeSessionMissingMarkers = []string{"no conversation found with session id"}
	codexSessionMissingMarkers  = []string{"no saved session", "no rollout found", "session not found", "thread not found", "conversation not found"}
)

type wakeSessionEntry struct {
	WorkspaceID   string    `json:"workspace_id"`
	ActorID       string    `json:"actor_id"`
	InboxThreadID string    `json:"inbox_thread_id"`
	SessionID     string    `json:"session_id"`
	Adapter       string    `json:"adapter"`
	UpdatedAt     time.Time `json:"updated_at"`
	// LastEventID covers the contiguous context shown to this session.
	// Later entries can repeat when a prompt omitted intervening updates.
	LastEventID string `json:"last_event_id,omitempty"`
	// CreatedAt is the session's first turn; ResumeCount counts resumes.
	CreatedAt   time.Time `json:"created_at"`
	ResumeCount int       `json:"resume_count"`
}

// wakeSessionExpired reports a session due for rotation to a fresh turn.
// An entry without a creation time is treated as expired.
func wakeSessionExpired(s wakeSessionEntry, now time.Time) bool {
	return s.ResumeCount >= wakeSessionMaxResumes || s.CreatedAt.IsZero() || now.Sub(s.CreatedAt) >= wakeSessionMaxAge
}

type wakeSessionFile struct {
	Version  int                `json:"schema_version"`
	Sessions []wakeSessionEntry `json:"sessions"`
}

func (e wakeSessionEntry) same(o wakeSessionEntry) bool {
	return e.WorkspaceID == o.WorkspaceID && e.ActorID == o.ActorID && e.InboxThreadID == o.InboxThreadID
}

func readWakeSessions(path string) (wakeSessionFile, error) {
	f := wakeSessionFile{Version: 1}
	raw, e := integrations.PrivateRead(path)
	if errors.Is(e, os.ErrNotExist) {
		return f, nil
	}
	if e != nil {
		return f, e
	}
	if e = json.Unmarshal(raw, &f); e != nil || f.Version != 1 {
		// A corrupt cache is discarded rather than blocking wakes.
		return wakeSessionFile{Version: 1}, nil
	}
	return f, nil
}

func lookupWakeSession(path string, key wakeSessionEntry) (wakeSessionEntry, bool) {
	f, e := readWakeSessions(path)
	if e != nil {
		return wakeSessionEntry{}, false
	}
	for _, s := range f.Sessions {
		if s.same(key) && wakeSessionIDPattern.MatchString(s.SessionID) {
			return s, true
		}
	}
	return wakeSessionEntry{}, false
}

// updateWakeSessions replaces (or, with put=false, removes) the entry for
// key under a file lock, keeping only the newest wakeSessionLimit entries.
func updateWakeSessions(ctx context.Context, path string, key wakeSessionEntry, put bool) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	unlock, e := integrations.Lock(ctx, path+".lock")
	if e != nil {
		return e
	}
	defer unlock()
	f, e := readWakeSessions(path)
	if e != nil {
		return e
	}
	kept := make([]wakeSessionEntry, 0, len(f.Sessions)+1)
	for _, s := range f.Sessions {
		if !s.same(key) {
			kept = append(kept, s)
		}
	}
	if put {
		kept = append(kept, key)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].UpdatedAt.After(kept[j].UpdatedAt) })
	if len(kept) > wakeSessionLimit {
		kept = kept[:wakeSessionLimit]
	}
	f.Version, f.Sessions = 1, kept
	return integrations.PrivateWrite(path, integrations.JSON(f))
}

// wakeSessionAdapter names a runtime that supports session resume: an
// unmodified claude or codex preset. Custom argv is never rewritten.
func wakeSessionAdapter(r hostbridge.Runtime) string {
	if r.Adapter != "claude" && r.Adapter != "codex" {
		return ""
	}
	preset, ok := hostbridge.LookupAdapterPreset(r.Adapter)
	if !ok || len(r.Argv) != len(preset.Args)+1 {
		return ""
	}
	for i, arg := range preset.Args {
		if r.Argv[i+1] != arg {
			return ""
		}
	}
	return r.Adapter
}

// wakeSessionArgv rewrites a preset argv. Claude pins a new session with
// --session-id or continues one with --resume; Codex emits JSON events (to
// learn its thread id) and continues with exec resume. The prompt stays on
// stdin in every form.
func wakeSessionArgv(argv []string, adapter, sessionID string, resume bool) []string {
	bin := argv[0]
	switch adapter {
	case "claude":
		if resume {
			return []string{bin, "-p", "--resume", sessionID}
		}
		return []string{bin, "-p", "--session-id", sessionID}
	case "codex":
		if resume {
			return []string{bin, "exec", "--skip-git-repo-check", "--json", "resume", sessionID, "-"}
		}
		return []string{bin, "exec", "--skip-git-repo-check", "--json", "-"}
	}
	return argv
}

func newWakeSessionUUID() (string, error) {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// wakeSessionMissing reports a resume the runtime rejected at startup
// because it does not know the session. Any sign the agent ran (Claude
// stdout, Codex turn/item events) means no retry, whatever it printed.
func wakeSessionMissing(adapter string, err error, activity *codexResumeScan) bool {
	var out *runtimeExitError
	if !errors.As(err, &out) {
		return false
	}
	switch adapter {
	case "claude":
		return strings.TrimSpace(out.stdout) == "" && containsAny(out.stderr, claudeSessionMissingMarkers)
	case "codex":
		if activity == nil || activity.active {
			return false
		}
		return activity.sessionError || containsAny(out.stderr, codexSessionMissingMarkers)
	}
	return false
}

func containsAny(text string, markers []string) bool {
	text = strings.ToLower(text)
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// codexResumeScan watches a resumed Codex JSON event stream for agent
// activity (a started turn or any item) and for a startup error event that
// names a missing session. It never fails the runtime's write.
type codexResumeScan struct {
	lines                      wakeLineScanner
	active, sessionError, done bool
}

func (c *codexResumeScan) Write(p []byte) (int, error) {
	if !c.done {
		c.lines.feed(p, c.scan)
	}
	return len(p), nil
}

func (c *codexResumeScan) scan(line []byte) bool {
	var event map[string]any
	if json.Unmarshal(bytes.TrimSpace(line), &event) != nil {
		return false
	}
	kind := firstNonEmpty(anyString(event["type"]), anyString(asMap(event["msg"])["type"]))
	switch {
	case kind == "turn.started" || strings.HasPrefix(kind, "item.") || kind == "task_started" || kind == "agent_message":
		c.active, c.done = true, true
		return true
	case kind == "error" || kind == "turn.failed":
		text := firstNonEmpty(anyString(event["message"]), anyString(asMap(event["error"])["message"]), anyString(asMap(event["msg"])["message"]))
		c.sessionError = c.sessionError || containsAny(text, codexSessionMissingMarkers)
	}
	return false
}

// wakeLineScanner splits a bounded stream into lines; fn returns true to stop.
type wakeLineScanner struct {
	buf   []byte
	lines int
	stop  bool
}

func (l *wakeLineScanner) feed(p []byte, fn func([]byte) bool) {
	if l.stop {
		return
	}
	l.buf = append(l.buf, p...)
	for !l.stop {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			break
		}
		line := l.buf[:i]
		l.buf = l.buf[i+1:]
		if l.lines++; l.lines > 256 || fn(line) {
			l.stop, l.buf = true, nil
		}
	}
	if len(l.buf) > wakeSessionScanMax {
		l.stop, l.buf = true, nil
	}
}

// wakeSessionCapture scans a Codex JSON event stream for its thread id. It
// keeps a bounded line buffer and never fails the runtime's write.
type wakeSessionCapture struct {
	lines wakeLineScanner
	id    string
}

func (c *wakeSessionCapture) Write(p []byte) (int, error) {
	c.lines.feed(p, c.scan)
	return len(p), nil
}

func (c *wakeSessionCapture) scan(line []byte) bool {
	var event map[string]any
	if json.Unmarshal(bytes.TrimSpace(line), &event) != nil {
		return false
	}
	for _, scope := range []map[string]any{event, asMap(event["msg"])} {
		for _, field := range []string{"thread_id", "session_id"} {
			if id := anyString(scope[field]); wakeSessionIDPattern.MatchString(id) {
				c.id = id
				return true
			}
		}
	}
	return false
}

// SessionID returns the captured id; a trailing unterminated line counts.
func (c *wakeSessionCapture) SessionID() string {
	if c.id == "" && !c.lines.stop && len(c.lines.buf) > 0 {
		c.scan(c.lines.buf)
	}
	return c.id
}

// wakeTurn is one non-addressed wake's runtime invocation. With a store it
// may resume the thread's recorded session.
type wakeTurn struct {
	plain, prompt, last string
	item                map[string]any
	store, adapter      string
	key                 wakeSessionEntry
	resume              *wakeSessionEntry
	started             func(pid int) error
}

func (a *App) freshWakePrompt(ctx context.Context, cfg config.Resolved, item map[string]any, plain string) (string, string) {
	// Enrichment never fails a wake; any error keeps the plain prompt.
	if inline, last, err := a.buildWakeContext(ctx, cfg, item, ""); err == nil && inline != "" {
		return inline, last
	}
	return plain, ""
}

// prepareWakeTurn chooses the prompt: an incremental one (entries after the
// session's last seen event) when a session exists for this thread and
// adapter, otherwise the full inlined thread context.
func (a *App) prepareWakeTurn(ctx context.Context, cfg config.Resolved, workspaceID string, r hostbridge.Runtime, item map[string]any, plain string) *wakeTurn {
	t := &wakeTurn{plain: plain, item: item}
	thread := strings.TrimSpace(anyString(item["inbox_thread_id"]))
	if adapter := wakeSessionAdapter(r); adapter != "" && thread != "" {
		if root, e := a.hostBridgeRoot(); e == nil {
			t.store, t.adapter = filepath.Join(root, wakeSessionFileName), adapter
			t.key = wakeSessionEntry{WorkspaceID: firstNonEmpty(workspaceID, cfg.BaseURL), ActorID: cfg.ActorID, InboxThreadID: thread}
			s, ok := lookupWakeSession(t.store, t.key)
			if ok && wakeSessionExpired(s, a.clockNow()) {
				// Rotate: the next turn starts a fresh session with full context.
				_ = updateWakeSessions(ctx, t.store, t.key, false)
				ok = false
			}
			if ok && s.Adapter == adapter {
				t.resume = &s
				t.prompt, t.last = plain, s.LastEventID
				if inline, last, err := a.buildWakeContext(ctx, cfg, item, s.LastEventID); err == nil && inline != "" {
					t.prompt, t.last = inline, firstNonEmpty(last, s.LastEventID)
				}
				return t
			}
		}
	}
	t.prompt, t.last = a.freshWakePrompt(ctx, cfg, item, plain)
	return t
}

// runWakeTurn launches the turn. A resume the runtime rejects as an unknown
// session clears the stale entry and runs once more as a fresh turn with the
// full context; any other failure is returned unchanged.
func (a *App) runWakeTurn(ctx context.Context, cfg config.Resolved, r hostbridge.Runtime, t *wakeTurn, packet map[string]any) error {
	if t.store == "" {
		return a.launchBridgeRuntimeObserved(ctx, cfg, r, t.prompt, packet, runtimeLaunchHooks{started: t.started})
	}
	if t.resume != nil {
		resumed := r
		resumed.Argv = wakeSessionArgv(r.Argv, t.adapter, t.resume.SessionID, true)
		hooks := runtimeLaunchHooks{started: t.started}
		var activity *codexResumeScan
		if t.adapter == "codex" {
			activity = &codexResumeScan{}
			hooks.observe = activity
		}
		err := a.launchBridgeRuntimeObserved(ctx, cfg, resumed, t.prompt, packet, hooks)
		if err == nil {
			a.saveWakeSession(ctx, t, t.resume.SessionID)
			return nil
		}
		if ctx.Err() != nil || !wakeSessionMissing(t.adapter, err, activity) {
			return err
		}
		_ = updateWakeSessions(ctx, t.store, t.key, false)
		t.resume = nil
		t.prompt, t.last = a.freshWakePrompt(ctx, cfg, t.item, t.plain)
	}
	fresh := r
	var capture *wakeSessionCapture
	id := ""
	switch t.adapter {
	case "claude":
		var e error
		if id, e = newWakeSessionUUID(); e != nil {
			return e
		}
	case "codex":
		capture = &wakeSessionCapture{}
	}
	fresh.Argv = wakeSessionArgv(r.Argv, t.adapter, id, false)
	hooks := runtimeLaunchHooks{started: t.started}
	if capture != nil {
		hooks.observe = capture
	}
	if err := a.launchBridgeRuntimeObserved(ctx, cfg, fresh, t.prompt, packet, hooks); err != nil {
		return err
	}
	if capture != nil {
		id = capture.SessionID()
	}
	if id != "" {
		a.saveWakeSession(ctx, t, id)
	}
	return nil
}

// A failed cache write never fails a wake that already ran.
func (a *App) saveWakeSession(ctx context.Context, t *wakeTurn, id string) {
	now := a.clockNow().UTC()
	entry := t.key
	entry.SessionID, entry.Adapter, entry.UpdatedAt, entry.LastEventID = id, t.adapter, now, t.last
	entry.CreatedAt, entry.ResumeCount = now, 0
	if t.resume != nil && t.resume.SessionID == id {
		entry.CreatedAt, entry.ResumeCount = t.resume.CreatedAt, t.resume.ResumeCount+1
	}
	if e := updateWakeSessions(ctx, t.store, entry, true); e != nil {
		fmt.Fprintf(a.Stderr, "%s anx bridge: job=wake session cache not saved: %s\n", a.clockNow().UTC().Format(time.RFC3339), sanitizeRuntimeOutput(e.Error()))
	}
}
