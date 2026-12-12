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

	"agent-nexus-cli/internal/integrations"
)

func TestRuntimeReceiptHistory(t *testing.T) {
	for _, n := range []int{10, 1000, 10001} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			f := newWakeRuntimeFixture(t, func(w http.ResponseWriter, r *http.Request) bool { t.Error("replayed", r.URL.Path); return false })
			dir := filepath.Join(f.dir, "runtime-receipts")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			for i := 0; i <= n; i++ {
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
				if err = checkRuntimeReceipts(f.dir); err != nil {
					t.Fatal(err)
				}
				files, err := os.ReadDir(dir)
				if err != nil || len(files) != 1 {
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
