package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestTearBridgeReconnect(t *testing.T) {
	if root := os.Getenv("ANX_TEST_TEAR_CONFIG"); root != "" {
		a, out := workspaceTestApp(t, root, root, map[string]string{"ANX_CONFIG_DIR": root})
		a.Stderr = os.Stderr
		code := a.Run([]string{"--base-url", os.Getenv("ANX_TEST_TEAR_URL"), "--as", "worker", "bridge", "run"})
		t.Fatalf("bridge exited early (%d): %s", code, out)
	}

	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	var streams atomic.Int32
	f := newWakeRuntimeFixture(t, func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/auth/token":
			fmt.Fprint(w, `{"agent":{"id":"worker","actor_id":"actor-worker","handle":"worker.fixture"},"tokens":{"access_token":"fixture","expires_in":3600}}`)
		case "/stream/agent-wakeups":
			w.Header().Set("Content-Type", "text/event-stream")
			n := streams.Add(1)
			want := map[int32]string{1: "", 2: "safe", 3: "replayed"}[n]
			if got := r.Header.Get("Last-Event-ID"); got != want {
				t.Errorf("stream %d resumed at %q, want %q", n, got, want)
			}
			switch n {
			case 1:
				// EOF halfway through the receipt must not consume its ID.
				fmt.Fprint(w, "id: safe\nevent: checkpoint\n\nid: replayed\nevent: notification_receipt\ndata: {")
			case 2:
				fmt.Fprint(w, "id: replayed\nevent: notification_receipt\ndata: {\"receipt\":{\"target_actor_id\":\"other\"}}\n\n")
			default:
				stop()
			}
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
		return true
	})
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTearBridgeReconnect$")
	cmd.Env = []string{"HOME=" + f.cfg.ConfigDir, "TMPDIR=" + f.cfg.ConfigDir, "ANX_TEST_TEAR_CONFIG=" + f.cfg.ConfigDir, "ANX_TEST_TEAR_URL=" + f.cfg.BaseURL}
	output, err := cmd.CombinedOutput()
	if streams.Load() != 3 || ctx.Err() != context.Canceled {
		t.Fatalf("streams=%d: %v %s", streams.Load(), err, output)
	}
	cursor := filepath.Join(f.dir, "cursor")
	if got, err := os.ReadFile(cursor); err != nil || string(got) != "replayed" {
		t.Fatalf("durable cursor %q: %v", got, err)
	}
	if _, err := os.Stat(cursor + ".quarantine"); !os.IsNotExist(err) {
		t.Fatalf("quarantine survived replay: %v", err)
	}
}

func TestTearReceiptHistory(t *testing.T) {
	f := newReconcileFixture(t)
	dir := filepath.Join(f.dirs["ws-a/worker"], "runtime-receipts")
	size := 10_001
	if testing.Short() {
		size = 3
	}
	history := make(map[string]string, size)
	for i := 0; i < size; i++ {
		path := filepath.Join(dir, fmt.Sprintf("%05d.json", i))
		data := fmt.Sprintf(`{"state":"acknowledged","instance":"old","wake":"done-%d"}`, i)
		history[path] = data
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := f.receipt("ws-a/worker", "interrupted", runtimeWakeReceipt{State: "uncertain"})
	torn := filepath.Join(dir, "torn.json")
	if err := os.WriteFile(torn, []byte(`{"state":`), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--as", "worker", "--workspace", "ws-a", "--yes", "--outcome", "completed"}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f.run(1, args...)
	var failure struct{ Error struct{ Code string } }
	if err := json.Unmarshal(f.read(), &failure); err != nil || failure.Error.Code != "receipt_unreadable" {
		t.Fatalf("unexpected CLI error: %s", f.read())
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(before) {
		t.Fatalf("changed receipt on failed scan: %q %v", got, err)
	}
	if err := os.Remove(torn); err != nil {
		t.Fatal(err)
	}
	if result := f.run(0, args...); result["reconciled"] != float64(1) {
		t.Fatal(result)
	}
	if result := f.run(0, args...); result["reconciled"] != float64(0) {
		t.Fatal(result)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var receipt struct{ State, Wake string }
	if err := json.Unmarshal(data, &receipt); err != nil || receipt.State != "delivered" || receipt.Wake != "interrupted" {
		t.Fatalf("settled receipt: %q %v", data, err)
	}
	for name, want := range history {
		if got, err := os.ReadFile(name); err != nil || string(got) != want {
			t.Fatalf("history changed at %s: %q %v", name, got, err)
		}
	}
}
