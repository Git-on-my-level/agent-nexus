package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/errnorm"
)

func TestHostBridgeReconnectLogging(t *testing.T) {
	a := newTestApp(t)
	var out bytes.Buffer
	a.Stderr = &out
	a.now = func() time.Time { return time.Date(2026, 10, 18, 10, 20, 30, 0, time.FixedZone("fixture", 7*3600)) }
	w, agent := hostbridge.Workspace{ID: "ws"}, hostbridge.Agent{ActorID: "actor"}
	for _, job := range []string{"answers", "wake"} {
		for _, err := range []error{nil, context.DeadlineExceeded, fmt.Errorf("read sse line: %w", context.DeadlineExceeded)} {
			if err = bridgeWakeResult(err); err != nil {
				a.logBridgeJobError(job, w, agent, err)
			}
		}
	}
	if out.Len() != 0 {
		t.Fatal("normal reconnect logged", out.String())
	}
	for _, err := range []error{fmt.Errorf("read sse line: %w", io.ErrUnexpectedEOF), fmt.Errorf("wake stream status 503")} {
		if err = bridgeWakeResult(err); err == nil {
			t.Fatal("real stream error suppressed")
		}
		a.logBridgeJobError("answers", w, agent, err)
	}
	// A non-SSE job's deadline is still logged.
	a.logBridgeJobError("git", w, agent, context.DeadlineExceeded)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatal(out.String())
	}
	for _, line := range lines {
		stamp, _, ok := strings.Cut(line, " ")
		if _, err := time.Parse(time.RFC3339, stamp); !ok || err != nil || stamp != "2026-10-18T03:20:30Z" {
			t.Fatal(line, err)
		}
		if !strings.Contains(line, "code=internal_error") || !strings.Contains(line, "detail=") {
			t.Fatal(line)
		}
	}
}

func TestHostBridgeDoctorErrorSanitization(t *testing.T) {
	const secret = "secret callback command"
	for _, err := range []error{
		&json.SyntaxError{Offset: 42},
		&json.UnmarshalTypeError{Value: secret, Field: secret, Type: reflect.TypeOf("")},
		&os.PathError{Op: "open", Path: secret, Err: os.ErrPermission},
		fmt.Errorf("refusing non-regular file %s", secret),
	} {
		text := safeBridgeInspectionError(err)
		if text == "" || strings.Contains(text, secret) {
			t.Fatal(text)
		}
	}
}

func TestHostBridgeOpenStreamTimeoutNotSuppressedAndHeartbeatLogged(t *testing.T) {
	openErr := fmt.Errorf("%w: %w", errWakeStreamOpen, context.DeadlineExceeded)
	if got := bridgeWakeResult(openErr); got == nil {
		t.Fatal("OpenStream deadline exceeded was suppressed as healthy reconnect")
	}
	if got := bridgeWakeResult(fmt.Errorf("read sse line: %w", context.DeadlineExceeded)); got != nil {
		t.Fatalf("healthy SSE read expiry was not suppressed: %v", got)
	}

	if !isRetryableBridgeHeartbeatError(errnorm.Wrap(errnorm.KindNetwork, "request_failed", "host request failed", context.DeadlineExceeded)) {
		t.Fatal("expected network timeout heartbeat error to be retryable")
	}
	if isRetryableBridgeHeartbeatError(errnorm.Wrap(errnorm.KindNetwork, "request_failed", "host request failed", context.Canceled)) {
		t.Fatal("canceled heartbeat error must not retry")
	}
	if isRetryableBridgeHeartbeatError(errnorm.Usage("forbidden", "denied")) {
		t.Fatal("non-network heartbeat error must not retry")
	}

	a := newTestApp(t)
	var out bytes.Buffer
	a.Stderr = &out
	a.now = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) }
	w := hostbridge.Workspace{ID: "ws_1", HostID: "host_1"}
	a.logBridgeHeartbeatError(w, errnorm.Wrap(errnorm.KindNetwork, "request_failed", "host request failed", context.DeadlineExceeded))
	line := out.String()
	for _, want := range []string{"2026-12-09T15:00:00Z", "job=heartbeat", `workspace="ws_1"`, `host="host_1"`, "code=request_failed", "detail="} {
		if !strings.Contains(line, want) {
			t.Fatalf("heartbeat log missing %q: %s", want, line)
		}
	}
}

func TestLockedWriterSerializesConcurrentBridgeLogs(t *testing.T) {
	var out bytes.Buffer
	var mu sync.Mutex
	w := hostbridge.Workspace{ID: "ws_1", HostID: "host_1"}
	agent := hostbridge.Agent{ActorID: "actor_1"}

	base := newTestApp(t)
	base.Stderr = &out
	base.now = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) }

	child := *base
	child.Stderr = &lockedWriter{mu: &mu, w: base.Stderr}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			mu.Lock()
			base.logBridgeJobError("git", w, agent, context.DeadlineExceeded)
			mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			child.logBridgeRuntimeFailure("wake-1", "runtime_failed", context.DeadlineExceeded)
		}
	}()
	wg.Wait()

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 100 {
		t.Fatalf("expected 100 serialized log lines, got %d", len(lines))
	}
}
