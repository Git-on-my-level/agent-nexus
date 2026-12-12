package app

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agent-nexus-cli/internal/integrations"
)

func TestRuntimeReceiptHistory(t *testing.T) {
	for _, n := range []int{10, 10001} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			f := newWakeRuntimeFixture(t, func(w http.ResponseWriter, r *http.Request) bool { t.Error("replayed", r.URL.Path); return false })
			dir := filepath.Join(f.dir, "runtime-receipts")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			for i := 0; i <= n; i++ {
				if i == 10000 || i == 10001 {
					if err := checkRuntimeReceipts(f.dir); err != nil {
						t.Fatalf("history %d: %v", i, err)
					}
				}
				r := runtimeWakeReceipt{Wake: fmt.Sprint(i), State: "acknowledged", Instance: "old"}
				if i == n {
					r.State = "uncertain"
				}
				path := filepath.Join(dir, integrations.Digest(f.cfg.BaseURL+"\x00"+f.cfg.ActorID+"\x00"+r.Wake)+".json")
				if err := os.WriteFile(path, integrations.JSON(r), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for pass := 0; pass < 2; pass++ {
				found, err := stuckRuntimeReceipts(f.dir)
				if err != nil || len(found) != 1 || found[0].receipt.Wake != fmt.Sprint(n) {
					t.Fatalf("%v %v", found, err)
				}
				if err = checkRuntimeReceipts(f.dir); err == nil {
					t.Fatal("uncertain legacy receipt admitted")
				}
				files, err := os.ReadDir(dir)
				if err != nil || len(files) != n+1 {
					t.Fatalf("%d receipts: %v", len(files), err)
				}
				for _, i := range []int{0, n - 1} {
					item := map[string]any{"wakeup_id": fmt.Sprint(i), "delivery_status": "requested", "target_actor_id": f.cfg.ActorID}
					if err = f.a.deliverRuntimeWake(context.Background(), f.cfg, f.dir, f.runtime, item, nil, 0); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestWakeStreamDecodeQuarantine(t *testing.T) {
	calls := 0
	f := newWakeRuntimeFixture(t, func(w http.ResponseWriter, r *http.Request) bool {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			fmt.Fprint(w, "id: safe\nevent: checkpoint\n\n")
		} else if r.Header.Get("Last-Event-ID") != "safe" {
			t.Error("cursor skipped")
		}
		fmt.Fprint(w, "id: private-id\nevent: notification_receipt\ndata: private-data\n\nid: later\nevent: checkpoint\n\n")
		return true
	})
	var log bytes.Buffer
	f.a.Stderr = &log
	err := f.a.consumeAskWakes(context.Background(), f.cfg, f.dir, 1, 0)
	cursor, _ := os.ReadFile(filepath.Join(f.dir, "cursor"))
	if err == nil || !strings.Contains(err.Error(), "quarantined") || calls != 3 || string(cursor) != "safe" || !strings.Contains(log.String(), "decode failed") || strings.Contains(log.String()+err.Error(), "private") {
		t.Fatalf("%v %d %q %s", err, calls, cursor, log.String())
	}
}

func TestRuntimeAdmissionRestartAndLegacyPublication(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lockResumeRoots([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	ctx := context.Background()
	admission := make(runtimeAdmission)
	check := func(want bool) {
		t.Helper()
		if err := admission.check(ctx, dir); (err == nil) != want {
			t.Fatalf("admission got %v, want success=%v", err, want)
		}
	}
	check(true)
	check(true)
	if other, err := lockAskBridge(filepath.Join(dir, "consumer.lock")); err == nil {
		other()
		t.Fatal("legacy dispatcher acquired active namespace")
	}
	path := filepath.Join(dir, "runtime-receipts", "legacy.json")
	write := func(state string) {
		t.Helper()
		if err := integrations.PrivateWrite(path, integrations.JSON(runtimeWakeReceipt{Wake: "legacy", Instance: "old", State: state})); err != nil {
			t.Fatal(err)
		}
	}
	write("uncertain")
	check(false)
	write("acknowledged")
	check(true)
	unlock()
	unlock = nil
	// Legacy dispatchers do not use the new writer lock. No cached result
	// may survive a change in ownership, even with a matching directory time.
	stamp := admission[dir].receipts.ModTime()
	write("executing")
	if err = os.Chtimes(filepath.Dir(path), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	unlock, err = lockResumeRoots([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	admission = make(runtimeAdmission)
	check(false)
	write("acknowledged")
	check(true)
	if err = os.Rename(filepath.Dir(path), filepath.Join(dir, "detached")); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err = os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestRuntimeAdmissionCompactedHistory(t *testing.T) {
	for _, name := range []string{"terminal.lock", "runtime-terminal"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
				t.Fatal(err)
			}
			if err := checkRuntimeReceipts(dir); err == nil {
				t.Fatal("trusted missing or incomplete shards")
			}
			if _, err := stuckRuntimeReceipts(dir); err == nil {
				t.Fatal("reported incomplete history as settled")
			}
		})
	}
}

func receiptHistory(t testing.TB, n int) string {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "runtime-receipts")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		path := filepath.Join(root, fmt.Sprintf("%d.json", i))
		raw := fmt.Sprintf(`{"state":"acknowledged","wake":"w%d","instance":"test"}`, i)
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRuntimeReceiptRecovery(t *testing.T) {
	dir := receiptHistory(t, 257)
	now := time.Now()
	write := func(name, state string) {
		path := filepath.Join(dir, "runtime-receipts", name+".json")
		raw := fmt.Sprintf(`{"state":%s,"wake":"%s","instance":"test"}`, state, name)
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}
	}
	write("z", `"executing"`)
	write("a", `"uncertain"`)
	found, err := stuckRuntimeReceipts(dir)
	if err != nil || len(found) != 2 || found[0].receipt.Wake != "a" || found[1].receipt.Wake != "z" {
		t.Fatalf("stuck=%v err=%v", found, err)
	}
	write("a", `"delivered"`)
	if settleRuntimeReceipt(context.Background(), found[0], "failed", now) == nil || readReceipt(t, found[0].path).State != "delivered" {
		t.Fatal("stale settlement overwrote newer result")
	}
	write("z", `"acknowledged"`)
	for _, state := range []string{`"pending"`, `"unknown"`, "null", "{"} {
		write("a", state)
		if _, err := stuckRuntimeReceipts(dir); err == nil || checkRuntimeReceipts(dir) == nil {
			t.Fatalf("accepted invalid state %s", state)
		}
	}
}

// Run explicitly with -benchtime=1x. Both measurements use the same
// untouched 100,000 private JSON files and the actual admission path.
func BenchmarkRuntimeReceipts100K(b *testing.B) {
	dir := receiptHistory(b, 100000)
	unlock, err := lockResumeRoots([]string{dir})
	if err != nil {
		b.Fatal(err)
	}
	defer unlock()
	ctx := context.Background()
	admission := make(runtimeAdmission)
	b.ResetTimer()
	start := time.Now()
	if err = admission.check(ctx, dir); err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(time.Since(start).Nanoseconds()), "cold-ns")
	const reconnects = 1000
	start = time.Now()
	for i := 0; i < reconnects; i++ {
		if err = admission.check(ctx, dir); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(time.Since(start).Nanoseconds())/reconnects, "ns/reconnect")
}

func TestRuntimeReceiptMixedVersionSettlement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime-receipts", "handoff.json")
	r := runtimeWakeReceipt{State: "executing", Wake: "handoff-old", Instance: "old", PID: os.Getpid()}
	if err := integrations.PrivateWrite(path, integrations.JSON(r)); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockResumeRoots([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	s := stuckRuntimeReceipt{receipt: r, path: path}
	err = settleRuntimeReceipt(context.Background(), s, "discard", time.Now())
	unlock()
	if err == nil || readReceipt(t, path) != r {
		t.Fatal("settled over live legacy dispatcher")
	}
	if err := settleRuntimeReceipt(context.Background(), s, "discard", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := settleRuntimeReceipt(context.Background(), s, "failed", time.Now()); err == nil || readReceipt(t, path).State != "acknowledged" {
		t.Fatal("stale settlement changed the outcome")
	}
}

func TestRuntimeAdmissionRetainsNewAcknowledgement(t *testing.T) {
	h, r := newWakeSessionHarness(t, "claude")
	release, err := lockResumeRoots([]string{h.dir})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx := context.Background()
	item := map[string]any{"wakeup_id": "retained", "target_actor_id": "actor", "delivery_status": "requested", "trigger_text": "ping"}
	for pass := 0; pass < 2; pass++ {
		admission := make(runtimeAdmission)
		if err := admission.check(ctx, h.dir); err != nil {
			t.Fatal(err)
		}
		if err := h.a.deliverFencedRuntimeWake(ctx, h.cfg, h.dir, r, item, nil, 10*time.Second, admission); err != nil {
			t.Fatal(err)
		}
		if err := admission.check(ctx, h.dir); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.invocations()) != 1 {
		t.Fatal("replayed acknowledged runtime")
	}
	root := filepath.Join(h.dir, "runtime-receipts")
	if err := os.Rename(root, root+"-detached"); err != nil {
		t.Fatal(err)
	}
	if err := make(runtimeAdmission).check(ctx, h.dir); err == nil {
		t.Fatal("missing receipt history treated as a new namespace")
	}
}

func TestRuntimeAdmissionFinishesAcrossConcurrentSettlement(t *testing.T) {
	h, r := newWakeSessionHarness(t, "claude")
	release, err := lockResumeRoots([]string{h.dir})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx := context.Background()
	other := filepath.Join(h.dir, "runtime-receipts", "other.json")
	handoff := runtimeWakeReceipt{Wake: "handoff-other", Instance: "old", State: "uncertain"}
	if err = integrations.PrivateWrite(other, integrations.JSON(handoff)); err != nil {
		t.Fatal(err)
	}
	handoff.State = "acknowledged"
	settled := filepath.Join(h.dir, "settlement.tmp")
	if err = integrations.PrivateWrite(settled, integrations.JSON(handoff)); err != nil {
		t.Fatal(err)
	}
	// Simulate the atomic publication made by a concurrent reconcile, after
	// this runtime has received its prompt but before it reports completion.
	script := filepath.Join(h.root, "settle")
	body := "#!/bin/sh\ncat >/dev/null\nmv " + integrations.ShellQuote(settled) + " " + integrations.ShellQuote(other) + "\n"
	if err = os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	r.Argv = []string{script}
	a := make(runtimeAdmission)
	if err = a.check(ctx, h.dir); err != nil {
		t.Fatal(err)
	}
	item := map[string]any{"wakeup_id": "ordinary", "target_actor_id": "actor", "delivery_status": "requested", "trigger_text": "ping"}
	if err = h.a.deliverFencedRuntimeWake(ctx, h.cfg, h.dir, r, item, nil, 10*time.Second, a); err != nil {
		t.Fatal(err)
	}
	if readReceipt(t, other).State != "acknowledged" {
		t.Fatal("concurrent publication did not run")
	}
	path := filepath.Join(h.dir, "runtime-receipts", integrations.Digest(h.cfg.BaseURL+"\x00"+h.cfg.ActorID+"\x00ordinary")+".json")
	if got := readReceipt(t, path); got.State != "acknowledged" {
		t.Fatalf("lost runtime outcome: %+v", got)
	}
}
