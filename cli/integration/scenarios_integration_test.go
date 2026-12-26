//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type binarySet struct {
	cliPath  string
	corePath string
	err      error
}

var (
	buildOnce sync.Once
	binaries  binarySet
	// coreBindMu serializes ephemeral port reservation + anx-core bind + readyz.
	// Parallel tests otherwise risk reusing the same port between listener close
	// and core Listen (TOCTOU), which can mis-route CLI calls or fail binds.
	coreBindMu sync.Mutex
)

type liveCoreHarness struct {
	t              *testing.T
	baseURL        string
	cliBin         string
	homeDir        string
	logPath        string
	logFile        *os.File
	server         *exec.Cmd
	workspace      string
	bootstrapToken string
	adminToken     string
	humanTokens    map[string]string
}

type cliResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Payload  map[string]any
}

func TestThreadEventHandoffScenario(t *testing.T) {
	t.Parallel()

	h := newLiveCoreHarness(t)
	runID := runToken()

	h.enrollHost(t, "coordinator")

	topic := h.runCLIExpectOK(t, "coordinator", map[string]any{
		"topic": map[string]any{
			"title":         "Harness Incident " + runID,
			"type":          "incident",
			"summary":       "Topic created by CLI integration coverage.",
			"owner_refs":    []any{},
			"document_refs": []any{},
			"board_refs":    []any{},
			"related_refs":  []any{},
			"provenance":    map[string]any{"sources": []any{"inferred"}},
		},
	}, "topics", "create")

	threadID := mustStringPath(t, topic.Payload, "result.topic.thread_id")
	topicID := mustStringPath(t, topic.Payload, "result.topic.id")

	subject := h.runCLIExpectOK(t, "coordinator", map[string]any{"title": "Decision subject", "phase": "ready"}, "work", "create", "--from-file", "-")
	subjectRef := mustStringPath(t, subject.Payload, "result.work.ref")
	requesterID := h.actorID(t, "coordinator")

	h.runCLIExpectOK(t, "coordinator", map[string]any{
		"event": map[string]any{
			"type":      "human_attention_requested",
			"thread_id": threadID,
			"refs":      []string{"thread:" + threadID},
			"summary":   "Need worker acknowledgement for integration run " + runID,
			"payload": map[string]any{
				"kind":               "ask",
				"title":              "Need worker acknowledgement for integration run " + runID,
				"subject_ref":        subjectRef,
				"requester_actor_id": requesterID,
				"response_proposals": []any{"Acknowledge the request."},
				"run_id":             runID,
				"source":             "integration_test",
			},
			"provenance": map[string]any{
				"sources": []string{"inferred"},
			},
		},
	}, "debug", "events", "create")

	workerTopic := h.runCLIExpectOK(t, "worker", nil, "topics", "get", "--topic-id", topicID)
	if !strings.Contains(workerTopic.Stdout, "Harness Incident") || !strings.Contains(workerTopic.Stdout, runID) {
		t.Fatalf("expected worker topic read to include run title, got: %s", workerTopic.Stdout)
	}
	workerThread := h.runCLIExpectOK(t, "worker", nil, "debug", "threads", "get", "--thread-id", threadID)

	ack := h.runCLIExpectOK(t, "worker", map[string]any{
		"event": map[string]any{
			"type":      "message_posted",
			"thread_id": threadID,
			"refs":      []string{"thread:" + threadID},
			"summary":   "Worker acknowledged harness thread " + threadID,
			"payload": map[string]any{
				"run_id": runID,
				"source": "integration_test",
			},
			"provenance": map[string]any{
				"sources": []string{"inferred"},
			},
		},
	}, "debug", "events", "create")

	workerEventID := mustStringPath(t, ack.Payload, "result.event.id")
	coordEvent := h.runCLIExpectOK(t, "coordinator", nil, "debug", "events", "get", "--event-id", workerEventID)
	if !strings.Contains(coordEvent.Stdout, "Worker acknowledged harness thread") {
		t.Fatalf("expected coordinator event read to include worker acknowledgement, got: %s", coordEvent.Stdout)
	}

	if got := mustStringPath(t, workerThread.Payload, "result.thread.thread_id"); got != threadID {
		t.Fatalf("thread id mismatch: got %q want %q", got, threadID)
	}
}

func TestDocumentLifecycleConflictScenario(t *testing.T) {
	t.Parallel()

	h := newLiveCoreHarness(t)
	runID := runToken()

	h.enrollHost(t, "coordinator")

	topic := h.runCLIExpectOK(t, "coordinator", map[string]any{
		"topic": map[string]any{
			"title":         "Harness Docs Lifecycle " + runID,
			"type":          "incident",
			"summary":       "Coordinator started docs lifecycle integration run " + runID + ".",
			"owner_refs":    []any{},
			"document_refs": []any{},
			"board_refs":    []any{},
			"related_refs":  []any{},
			"provenance":    map[string]any{"sources": []any{"inferred"}},
		},
	}, "topics", "create")
	threadID := mustStringPath(t, topic.Payload, "result.topic.thread_id")
	topicID := mustStringPath(t, topic.Payload, "result.topic.id")

	doc := h.runCLIExpectOK(t, "coordinator", map[string]any{
		"document": map[string]any{
			"id": "policy-" + runID,
		},
		"refs":         []string{"thread:" + threadID},
		"content":      "Baseline run " + runID + " policy draft (v1).",
		"content_type": "text",
		"provenance": map[string]any{
			"sources": []string{"inferred"},
		},
	}, "docs", "create")
	documentID := mustStringPath(t, doc.Payload, "result.document.id")
	initialRevisionID := mustStringPath(t, doc.Payload, "result.revision.revision_id")

	subject := h.runCLIExpectOK(t, "coordinator", map[string]any{"title": "Decision subject", "phase": "ready"}, "work", "create", "--from-file", "-")
	subjectRef := mustStringPath(t, subject.Payload, "result.work.ref")
	requesterID := h.actorID(t, "coordinator")

	decision := h.runCLIExpectOK(t, "coordinator", map[string]any{
		"event": map[string]any{
			"type":      "human_attention_requested",
			"thread_id": threadID,
			"refs":      []string{"thread:" + threadID, "document:" + documentID},
			"summary":   "Coordinator requested draft + review for run " + runID,
			"payload": map[string]any{
				"kind":                "review",
				"title":               "Coordinator requested draft + review for run " + runID,
				"subject_ref":         subjectRef,
				"requester_actor_id":  requesterID,
				"response_proposals":  []any{"Accept the draft and review task."},
				"run_id":              runID,
				"document_id":         documentID,
				"initial_revision_id": initialRevisionID,
			},
			"provenance": map[string]any{
				"sources": []string{"inferred"},
			},
		},
	}, "debug", "events", "create")
	decisionEventID := mustStringPath(t, decision.Payload, "result.event.id")

	h.runCLIExpectOK(t, "coordinator", map[string]any{
		"patch": map[string]any{
			"summary": "Worker owns draft " + documentID + " revisioning for run " + runID + ". Next: worker drafts updated revision; reviewer validates and records review outcome.",
		},
	}, "topics", "patch", "--topic-id", topicID)

	h.runCLIExpectOK(t, "worker", nil, "debug", "threads", "context", "--thread-id", threadID)
	h.runCLIExpectOK(t, "worker", nil, "debug", "events", "get", "--event-id", decisionEventID)

	ack := h.runCLIExpectOK(t, "worker", map[string]any{
		"event": map[string]any{
			"type":      "message_posted",
			"thread_id": threadID,
			"refs":      []string{"thread:" + threadID, "event:" + decisionEventID},
			"summary":   "Worker accepted run " + runID + " draft task",
			"payload": map[string]any{
				"run_id":      runID,
				"document_id": documentID,
			},
			"provenance": map[string]any{
				"sources": []string{"inferred"},
			},
		},
	}, "debug", "events", "create")
	ackEventID := mustStringPath(t, ack.Payload, "result.event.id")

	workerUpdate := h.runCLIExpectOK(t, "worker", map[string]any{
		"if_base_revision": initialRevisionID,
		"content":          "Worker-produced revision for run " + runID + " (v2).",
		"content_type":     "text",
		"refs":             []string{"thread:" + threadID, "event:" + decisionEventID},
	}, "docs", "revise", "--apply", "--document-id", documentID)
	workerRevisionID := mustStringPath(t, workerUpdate.Payload, "result.revision.revision_id")

	completion := h.runCLIExpectOK(t, "worker", map[string]any{
		"event": map[string]any{
			"type":      "message_posted",
			"thread_id": threadID,
			"refs":      []string{"thread:" + threadID, "document:" + documentID, "event:" + ackEventID},
			"summary":   "Worker posted draft revision for run " + runID,
			"payload": map[string]any{
				"run_id":      runID,
				"document_id": documentID,
				"revision_id": workerRevisionID,
			},
			"provenance": map[string]any{
				"sources": []string{"inferred"},
			},
		},
	}, "debug", "events", "create")
	completionEventID := mustStringPath(t, completion.Payload, "result.event.id")

	h.runCLIExpectOK(t, "reviewer", nil, "debug", "threads", "context", "--thread-id", threadID)
	preConflict := h.runCLIExpectOK(t, "reviewer", nil, "docs", "get", "--document-id", documentID)
	if got := mustStringPath(t, preConflict.Payload, "result.revision.revision_id"); got != workerRevisionID {
		t.Fatalf("expected worker revision to be head before stale update, got %q want %q", got, workerRevisionID)
	}

	stale := h.runCLI(t, "reviewer", map[string]any{
		"if_base_revision": initialRevisionID,
		"content":          "Reviewer stale overwrite attempt for run " + runID + ".",
		"content_type":     "text",
		"refs":             []string{"thread:" + threadID, "event:" + completionEventID},
	}, "docs", "revise", "--apply", "--document-id", documentID)
	if stale.ExitCode == 0 {
		t.Fatalf("expected stale update to fail, got success payload=%s", stale.Stdout)
	}
	if got := mustStringPath(t, stale.Payload, "error.code"); got != "conflict" {
		t.Fatalf("unexpected stale update error code: got %q want conflict", got)
	}
	if got := mustIntPath(t, stale.Payload, "error.details.status"); got != 409 {
		t.Fatalf("unexpected stale update status: got %d want 409", got)
	}
	if msg := mustStringPath(t, stale.Payload, "error.message"); !strings.Contains(msg, "document has been updated") {
		t.Fatalf("unexpected stale update error message: %q", msg)
	}

	postConflict := h.runCLIExpectOK(t, "reviewer", nil, "docs", "get", "--document-id", documentID)
	if got := mustStringPath(t, postConflict.Payload, "result.revision.revision_id"); got != workerRevisionID {
		t.Fatalf("stale overwrite advanced revision head: got %q want %q", got, workerRevisionID)
	}

	review := h.runCLIExpectOK(t, "reviewer", map[string]any{
		"event": map[string]any{
			"type":      "message_posted",
			"thread_id": threadID,
			"refs":      []string{"thread:" + threadID, "document:" + documentID, "event:" + completionEventID},
			"summary":   "Reviewer completed review for run " + runID + " (conflict-safe check passed).",
			"payload": map[string]any{
				"run_id":               runID,
				"document_id":          documentID,
				"observed_revision_id": workerRevisionID,
			},
			"provenance": map[string]any{
				"sources": []string{"inferred"},
			},
		},
	}, "debug", "events", "create")
	reviewEventID := mustStringPath(t, review.Payload, "result.event.id")

	h.runCLIExpectOK(t, "reviewer", map[string]any{
		"patch": map[string]any{
			"summary": "Reviewer reviewed run " + runID + " and recorded outcome event. Coordinator may close the thread.",
		},
	}, "topics", "patch", "--topic-id", topicID)

	coordTopic := h.runCLIExpectOK(t, "coordinator", nil, "topics", "get", "--topic-id", topicID)
	if !strings.Contains(coordTopic.Stdout, "Harness Docs Lifecycle") || !strings.Contains(coordTopic.Stdout, runID) {
		t.Fatalf("expected topic read to include run title, got: %s", coordTopic.Stdout)
	}

	coordCompletion := h.runCLIExpectOK(t, "coordinator", nil, "debug", "events", "get", "--event-id", completionEventID)
	if !strings.Contains(coordCompletion.Stdout, "message_posted") || !strings.Contains(coordCompletion.Stdout, runID) {
		t.Fatalf("expected completion event output to include message_posted and run id, got: %s", coordCompletion.Stdout)
	}

	coordDoc := h.runCLIExpectOK(t, "coordinator", nil, "docs", "get", "--document-id", documentID)
	if got := mustStringPath(t, coordDoc.Payload, "result.revision.revision_id"); got != workerRevisionID {
		t.Fatalf("coordinator saw unexpected doc head: got %q want %q", got, workerRevisionID)
	}

	history := h.runCLIExpectOK(t, "reviewer", nil, "docs", "history", "--document-id", documentID)
	if !strings.Contains(history.Stdout, initialRevisionID) || !strings.Contains(history.Stdout, workerRevisionID) {
		t.Fatalf("expected document history to contain baseline and worker revisions, got: %s", history.Stdout)
	}

	coordReview := h.runCLIExpectOK(t, "coordinator", nil, "debug", "events", "get", "--event-id", reviewEventID)
	if !strings.Contains(coordReview.Stdout, "message_posted") || !strings.Contains(coordReview.Stdout, "conflict-safe") || !strings.Contains(coordReview.Stdout, runID) {
		t.Fatalf("expected review event output to include review details, got: %s", coordReview.Stdout)
	}
}

func TestProvenanceWalkScenario(t *testing.T) {
	t.Parallel()

	h := newLiveCoreHarness(t)
	runID := runToken()

	h.enrollHost(t, "investigator")

	artifact := h.runCLIExpectOK(t, "investigator", map[string]any{
		"artifact": map[string]any{
			"kind":    "attachment",
			"refs":    []string{"url:https://example.com/provenance/" + runID},
			"summary": "Provenance seed artifact " + runID,
		},
		"content": map[string]any{
			"run_id": runID,
			"type":   "provenance-seed",
		},
		"content_type": "structured",
	}, "artifacts", "create")
	artifactRef := mustStringPath(t, artifact.Payload, "result.artifact.ref")

	topic := h.runCLIExpectOK(t, "investigator", map[string]any{
		"topic": map[string]any{
			"title":         "Provenance Walk Harness " + runID,
			"type":          "incident",
			"summary":       "Validate event -> thread + event -> artifact traversal via refs.",
			"owner_refs":    []any{},
			"document_refs": []any{},
			"board_refs":    []any{},
			"related_refs":  []any{artifactRef},
			"provenance":    map[string]any{"sources": []any{artifactRef}},
		},
	}, "topics", "create")
	threadID := mustStringPath(t, topic.Payload, "result.topic.thread_id")
	topicHandle := mustStringPath(t, topic.Payload, "result.topic.handle")
	threadRef := "thread:" + topicHandle

	subject := h.runCLIExpectOK(t, "investigator", map[string]any{"title": "Decision subject", "phase": "ready"}, "work", "create", "--from-file", "-")
	subjectRef := mustStringPath(t, subject.Payload, "result.work.ref")
	requesterID := h.actorID(t, "investigator")

	event := h.runCLIExpectOK(t, "investigator", map[string]any{
		"event": map[string]any{
			"type":      "human_attention_requested",
			"thread_id": threadID,
			"refs":      []string{threadRef, artifactRef},
			"summary":   "Trace thread provenance for run " + runID,
			"payload": map[string]any{
				"kind":               "ask",
				"title":              "Trace thread provenance for run " + runID,
				"subject_ref":        subjectRef,
				"requester_actor_id": requesterID,
				"response_proposals": []any{"Trace the provenance graph."},
				"run_id":             runID,
			},
			"provenance": map[string]any{
				"sources": []string{"inferred"},
			},
		},
	}, "debug", "events", "create")
	eventID := mustStringPath(t, event.Payload, "result.event.id")

	walk := h.runCLIExpectOK(t, "investigator", nil,
		"provenance", "walk",
		"--from", "event:"+eventID,
		"--depth", "2",
	)
	if got := mustStringPath(t, walk.Payload, "command"); got != "provenance walk" {
		t.Fatalf("unexpected command name: got %q want provenance walk", got)
	}
	if got := mustStringPath(t, walk.Payload, "result.from"); got != "event:"+eventID {
		t.Fatalf("unexpected walk root: got %q want %q", got, "event:"+eventID)
	}

	data, _ := walk.Payload["result"].(map[string]any)
	if data == nil {
		t.Fatalf("missing data payload: %#v", walk.Payload)
	}
	nodes, _ := data["nodes"].([]any)
	if !integrationContainsNodeRef(nodes, "event:"+eventID) {
		t.Fatalf("expected event node in walk output, payload=%#v", walk.Payload)
	}
	if !integrationContainsNodeRef(nodes, threadRef) {
		t.Fatalf("expected thread node in walk output, payload=%#v", walk.Payload)
	}
	if !integrationContainsNodeRef(nodes, artifactRef) {
		t.Fatalf("expected artifact node in walk output, payload=%#v", walk.Payload)
	}

	edges, _ := data["edges"].([]any)
	if !integrationHasEdge(edges, "event:"+eventID, threadRef, "refs") {
		t.Fatalf("expected event->thread edge, payload=%#v", walk.Payload)
	}
	if !integrationHasEdge(edges, "event:"+eventID, artifactRef, "refs") {
		t.Fatalf("expected event->artifact refs edge, payload=%#v", walk.Payload)
	}
}

func newLiveCoreHarness(t *testing.T) *liveCoreHarness {
	t.Helper()
	return newLiveCoreHarnessEnv(t, nil)
}

func newPasskeyLiveCoreHarness(t *testing.T) *liveCoreHarness {
	t.Helper()
	return newLiveCoreHarnessEnv(t, []string{
		"ANX_HOSTED_DEV_MODE=1",
		"ANX_ENABLE_DEV_ACTOR_MODE=1",
		"ANX_ALLOW_PASSKEY_DEV_BYPASS=1",
	})
}

func newLiveCoreHarnessEnv(t *testing.T, extraEnv []string) *liveCoreHarness {
	t.Helper()

	root := repoRoot(t)
	cliBin, coreBin := buildBinaries(t)
	tempDir := t.TempDir()
	workspace := filepath.Join(tempDir, "workspace")
	// Empty workspace: copying `core/.anx-workspace` would bring a `state.sqlite` whose
	// auth/bootstrap rows are keyed to a different operator token than our per-run
	// ANX_BOOTSTRAP_TOKEN, causing `invalid_token` on register.
	if mkErr := os.MkdirAll(workspace, 0o755); mkErr != nil {
		t.Fatalf("create workspace %s: %v", workspace, mkErr)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".anx-dev-insecure-auth"), nil, 0o600); err != nil {
		t.Fatalf("write passkey bypass marker: %v", err)
	}

	homeDir := filepath.Join(tempDir, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatalf("create home dir: %v", err)
	}

	logPath := filepath.Join(tempDir, "core.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatalf("create core log file: %v", err)
	}

	bootstrapToken := "it-bs-" + runToken()
	coreBindMu.Lock()
	defer coreBindMu.Unlock()
	port := allocatePort(t)
	if assigned := strings.TrimSpace(os.Getenv("ANX_INTEGRATION_PORT")); assigned != "" {
		parsed, parseErr := strconv.Atoi(assigned)
		if parseErr != nil || parsed < 1 || parsed > 65535 {
			t.Fatalf("invalid ANX_INTEGRATION_PORT %q", assigned)
		}
		port = parsed
		if conn, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond); dialErr == nil {
			_ = conn.Close()
			port = allocatePort(t)
		}
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	cmd := exec.Command(coreBin,
		"--listen-addr", fmt.Sprintf("127.0.0.1:%d", port),
		"--workspace-root", workspace,
		"--schema-path", filepath.Join(root, "contracts", "anx-schema.yaml"),
		"--meta-commands-path", filepath.Join(root, "contracts", "gen", "meta", "commands.json"),
	)
	// Background projection maintenance contends with API SQLite transactions; on
	// slow CI busy_timeout(20s) can expire and surface as 500s on mutating requests.
	// These scenarios do not rely on derived topic projections, so use manual mode.
	cmd.Env = append(os.Environ(),
		"ANX_BOOTSTRAP_TOKEN="+bootstrapToken,
		"ANX_PROJECTION_MODE=manual",
		"ANX_ALLOW_PASSKEY_DEV_BYPASS=1",
		"ANX_HOSTED_DEV_MODE=1",
		"ANX_ENABLE_DEV_ACTOR_MODE=1",
	)
	cmd.Env = append(cmd.Env, extraEnv...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		t.Fatalf("start anx-core: %v", err)
	}

	h := &liveCoreHarness{
		t:              t,
		baseURL:        baseURL,
		cliBin:         cliBin,
		homeDir:        homeDir,
		logPath:        logPath,
		logFile:        logFile,
		server:         cmd,
		workspace:      workspace,
		bootstrapToken: bootstrapToken,
		humanTokens:    map[string]string{},
	}

	t.Cleanup(func() {
		if h.server.Process != nil {
			_ = h.server.Process.Signal(syscall.SIGTERM)
			done := make(chan struct{})
			go func() {
				_, _ = h.server.Process.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				_ = h.server.Process.Kill()
			}
		}
		_ = h.logFile.Close()
		if t.Failed() {
			if data, err := os.ReadFile(h.logPath); err == nil {
				t.Logf("core log:\n%s", data)
			}
		}
	})

	waitForHealthy(t, baseURL, logPath)
	return h
}

func (h *liveCoreHarness) enrollHost(t *testing.T, agent string) {
	t.Helper()
	if h.adminToken != "" {
		return
	}
	admin := h.postCore(t, "/auth/passkey/dev/register", "", map[string]any{"display_name": "CLI integration admin", "bootstrap_token": h.bootstrapToken})
	h.adminToken = mustStringPath(t, admin, "tokens.access_token")
	grant := h.postCore(t, "/auth/hosts/enrollment-tokens", h.adminToken, map[string]any{"label": "CLI integration host", "expires_at": time.Now().Add(20 * time.Minute).UTC().Format(time.RFC3339)})
	// URL-safe random tokens can start with "-"; bind the value so the usage
	// preflight cannot mistake it for another flag.
	h.runCLIExpectOK(t, agent, nil, "host", "enroll", "--name", "integration-host", "--token="+mustStringPath(t, grant, "token"))
}

func (h *liveCoreHarness) createHumanInviteToken(t *testing.T) string {
	t.Helper()
	res := h.postCore(t, "/auth/invites", h.adminToken, map[string]any{"kind": "human"})
	return mustStringPath(t, res, "token")
}

func (h *liveCoreHarness) postCore(t *testing.T, path, token string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", h.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode >= 400 {
		logs, _ := os.ReadFile(h.logPath)
		t.Fatalf("POST %s: %d %s\ncore: %s", path, resp.StatusCode, data, logs)
	}
	var result map[string]any
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func (h *liveCoreHarness) actorID(t *testing.T, agent string) string {
	t.Helper()
	res := h.runCLIExpectOK(t, agent, nil, "auth", "whoami")
	return mustStringPath(t, res.Payload, "result.agent.actor_id")
}

func (h *liveCoreHarness) registerHumanPasskey(t *testing.T, agent, displayName, inviteToken string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"display_name": displayName, "invite_token": inviteToken})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(h.baseURL+"/auth/passkey/dev/register", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("passkey register: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("passkey register status %d: %s", resp.StatusCode, raw)
	}
	var payload struct {
		Agent struct {
			AgentID string `json:"agent_id"`
		} `json:"agent"`
		Tokens struct {
			AccessToken string `json:"access_token"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("decode passkey register: %v", err)
	}
	if payload.Agent.AgentID == "" || payload.Tokens.AccessToken == "" {
		t.Fatalf("passkey register missing fields: %s", raw)
	}
	h.humanTokens[agent] = payload.Tokens.AccessToken
}

func (h *liveCoreHarness) runCLIExpectOK(t *testing.T, agent string, stdin any, args ...string) cliResult {
	t.Helper()
	res := h.runCLI(t, agent, stdin, args...)
	if res.ExitCode != 0 {
		t.Fatalf("command failed unexpectedly (exit=%d): %s\nstderr: %s", res.ExitCode, res.Stdout, res.Stderr)
	}
	if ok, _ := res.Payload["ok"].(bool); !ok {
		t.Fatalf("expected ok=true payload, got: %s", res.Stdout)
	}
	return res
}

func (h *liveCoreHarness) runCLI(t *testing.T, agent string, stdin any, args ...string) cliResult {
	t.Helper()

	allArgs := make([]string, 0, len(args)+6)
	allArgs = append(allArgs, "--json", "--verbose", "--base-url", h.baseURL)
	if h.humanTokens[agent] == "" {
		// Scenario names are intentional principals. Ordinary commands refuse
		// an explicit name this host has not used unless registration is requested.
		allArgs = append(allArgs, "--as", agent, "--create-persona")
	}
	allArgs = append(allArgs, args...)

	cmd := exec.Command(h.cliBin, allArgs...)
	cmd.Env = append(os.Environ(),
		"HOME="+h.homeDir,
		"XDG_CONFIG_HOME="+filepath.Join(h.homeDir, ".config"),
		"ANX_ACCESS_TOKEN="+h.humanTokens[agent],
		"AGENTCTL_EXECUTION_ID=",
		"AGENTCTL_ADAPTER=",
		"AGENTCTL_HOST_ID=",
		"ANX_SKILLS_AUTO_SYNC=0",
	)

	var stdinReader io.Reader
	if stdin != nil {
		raw, err := json.Marshal(stdin)
		if err != nil {
			t.Fatalf("marshal stdin payload: %v", err)
		}
		stdinReader = bytes.NewReader(raw)
	}
	if stdinReader != nil {
		cmd.Stdin = stdinReader
	}

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	runErr := cmd.Run()
	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}

	res := cliResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
		Payload:  mustParseOutput(t, stdout.String(), stderr.String()),
	}
	return res
}

func buildBinaries(t *testing.T) (string, string) {
	t.Helper()

	buildOnce.Do(func() {
		root := repoRoot(t)
		tempDir, err := os.MkdirTemp("", "anx-cli-integration-bin-*")
		if err != nil {
			binaries.err = fmt.Errorf("create build temp dir: %w", err)
			return
		}

		cliPath := filepath.Join(tempDir, "anx")
		corePath := filepath.Join(tempDir, "anx-core")

		if err := buildGoBinary(filepath.Join(root, "cli"), "./cmd/anx", cliPath); err != nil {
			binaries.err = err
			return
		}
		if supplied := strings.TrimSpace(os.Getenv("ANX_INTEGRATION_CORE_BINARY")); supplied != "" {
			// Explicit cross-lane integration artifact. The default always builds
			// this checkout's real core; never substitute an HTTP fixture server.
			absolute, err := filepath.Abs(supplied)
			if err != nil {
				binaries.err = err
				return
			}
			corePath = absolute
		} else if err := buildGoBinary(filepath.Join(root, "core"), "./cmd/anx-core", corePath); err != nil {
			binaries.err = err
			return
		}

		binaries.cliPath = cliPath
		binaries.corePath = corePath
	})

	if binaries.err != nil {
		t.Fatalf("build integration binaries: %v", binaries.err)
	}
	return binaries.cliPath, binaries.corePath
}

func buildGoBinary(dir string, pkg string, out string) error {
	cmd := exec.Command("go", "build", "-o", out, pkg)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build %s: %w: %s", pkg, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func allocatePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate port: %v", err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func waitForHealthy(t *testing.T, baseURL string, logPath string) {
	t.Helper()
	client := &http.Client{Timeout: 500 * time.Millisecond}
	// Fresh workspaces run all migrations before readiness. Allow bounded startup
	// headroom when concurrent builds or CI workers delay the new process.
	deadline := time.Now().Add(60 * time.Second)
	healthURL := baseURL + "/readyz"
	for time.Now().Before(deadline) {
		resp, err := client.Get(healthURL)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	raw, _ := os.ReadFile(logPath)
	t.Fatalf("anx-core did not become healthy at %s\nlog:\n%s", healthURL, string(raw))
}

// mustParseOutput returns the envelope on stdout. A failed command writes one
// error line to stderr and nothing to stdout; it is returned under "error".
func mustParseOutput(t *testing.T, stdout, stderr string) map[string]any {
	t.Helper()
	if strings.TrimSpace(stdout) != "" {
		return mustParseJSON(t, stdout)
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	return map[string]any{"ok": false, "error": mustParseJSON(t, lines[len(lines)-1])}
}

func mustParseJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &payload); err != nil {
		t.Fatalf("decode JSON output: %v raw=%s", err, raw)
	}
	return payload
}

func mustStringPath(t *testing.T, payload map[string]any, path string) string {
	t.Helper()
	value, ok := getPathValue(payload, path)
	if !ok {
		t.Fatalf("json path %q not found in payload %#v", path, payload)
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" {
		t.Fatalf("json path %q was empty", path)
	}
	return text
}

func mustIntPath(t *testing.T, payload map[string]any, path string) int {
	t.Helper()
	value, ok := getPathValue(payload, path)
	if !ok {
		t.Fatalf("json path %q not found in payload %#v", path, payload)
	}
	switch typed := value.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	default:
		t.Fatalf("json path %q was not numeric: %#v", path, value)
		return 0
	}
}

func getPathValue(payload map[string]any, path string) (any, bool) {
	if v, ok := descendJSONPath(payload, path); ok {
		return v, true
	}
	// CLI --json envelopes flatten API `body` into `data` (see flattenEnvelopeData).
	if strings.HasPrefix(path, "result.") {
		alt := "result." + strings.TrimPrefix(path, "result.")
		if v, ok := descendJSONPath(payload, alt); ok {
			return v, true
		}
	}
	return nil, false
}

func descendJSONPath(payload map[string]any, path string) (any, bool) {
	current := any(payload)
	for _, segment := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		value, exists := object[segment]
		if !exists {
			return nil, false
		}
		current = value
	}
	return current, true
}

func integrationContainsNodeRef(nodes []any, ref string) bool {
	target := strings.TrimSpace(ref)
	for _, raw := range nodes {
		node, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if strings.TrimSpace(fmt.Sprint(node["ref"])) == target {
			return true
		}
	}
	return false
}

func integrationHasEdge(edges []any, from string, to string, relation string) bool {
	expectedFrom := strings.TrimSpace(from)
	expectedTo := strings.TrimSpace(to)
	expectedRelation := strings.TrimSpace(relation)
	for _, raw := range edges {
		edge, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if strings.TrimSpace(fmt.Sprint(edge["from"])) != expectedFrom {
			continue
		}
		if strings.TrimSpace(fmt.Sprint(edge["to"])) != expectedTo {
			continue
		}
		if strings.TrimSpace(fmt.Sprint(edge["relation"])) != expectedRelation {
			continue
		}
		return true
	}
	return false
}

func runToken() string {
	return time.Now().UTC().Format("20060102T150405.000000000")
}

// Legacy SQL fixtures must use core's registered SQLite reference functions.
var fixtureBuildOnce sync.Once
var fixtureBinary string
var fixtureBuildError error

func runLegacySQLFixture(t *testing.T, h *liveCoreHarness, statement string) ([]byte, error) {
	t.Helper()
	fixtureBuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "anx-sql-fixture-bin-*")
		if err != nil {
			fixtureBuildError = err
			return
		}
		fixtureBinary = filepath.Join(dir, "fixture")
		cmd := exec.Command("go", "build", "-tags=integration", "-o", fixtureBinary, "./cmd/test-sql-fixture")
		cmd.Dir = filepath.Join(repoRoot(t), "core")
		if output, err := cmd.CombinedOutput(); err != nil {
			fixtureBuildError = fmt.Errorf("build SQL fixture: %w: %s", err, output)
		}
	})
	if fixtureBuildError != nil {
		return nil, fixtureBuildError
	}
	cmd := exec.Command(fixtureBinary, filepath.Join(h.workspace, "state.sqlite"))
	cmd.Stdin = strings.NewReader(statement)
	return cmd.CombinedOutput()
}
