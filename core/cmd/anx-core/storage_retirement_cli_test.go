package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-core/internal/storage"
)

func TestStorageMaintenanceAccessIndexRetirementCommands(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "workspace")
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	drain := func(steps ...func(context.Context) (bool, error)) {
		t.Helper()
		for _, step := range steps {
			for i := 0; ; i++ {
				done, err := step(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if done {
					break
				}
				if i > 10000 {
					t.Fatal("maintenance did not finish")
				}
			}
		}
	}
	drain(ws.MaintainPrivateAccessProvenanceBatch, ws.MaintainPrivateAccessBatch)
	run := func(want int, args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := runStorageMaintenanceCLI(append([]string{"access-index"}, append(args, "--workspace", root)...), &out, &stderr); code != want {
			t.Fatalf("%v exit=%d stdout=%s stderr=%s", args, code, &out, &stderr)
		}
		return out.String() + stderr.String()
	}
	run(0, "set-mode", "compare")
	run(0, "prepare")
	drain(ws.MaintainPrivateAccessBatch)
	run(0, "set-mode", "on")
	out := run(3, "plan")
	var plan storage.PrivateAccessRetirementStatus
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatalf("plan %s: %v", out, err)
	}
	if !plan.Settled || len(plan.Plan) == 0 || len(plan.BlockedBy) != 1 || !strings.Contains(plan.BlockedBy[0], "pre-phase2 recovery pin") {
		t.Fatalf("plan = %+v", plan)
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	if out := run(1, "drop"); !strings.Contains(out, "pre-phase2 recovery pin") || !strings.Contains(out, "rerun the same command") {
		t.Fatalf("blocked drop: %s", out)
	}

	// A retired workspace reports it and refuses the legacy reader.
	ws, err = storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.RetirePrivateAccessLegacyForTest(ctx, ws); err != nil {
		t.Fatal(err)
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	if out := run(0, "status"); !strings.Contains(out, `"retired":true`) || !strings.Contains(out, `"retirement_phase":"complete"`) {
		t.Fatalf("retired status: %s", out)
	}
	if out := run(1, "set-mode", "off"); !strings.Contains(out, "retired") {
		t.Fatalf("set-mode off on a retired workspace: %s", out)
	}
	run(0, "drop")
	if out := run(1, "verify-parity", "--scratch-dir", t.TempDir()); !strings.Contains(out, "already retired") {
		t.Fatalf("verify-parity after retirement: %s", out)
	}
}
