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

func TestStorageMaintenanceRecoveryPinCLI(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "workspace")
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string, string) {
		t.Helper()
		var out, stderr bytes.Buffer
		code := runStorageMaintenanceCLI(append(args, "--workspace", root), &out, &stderr)
		return code, out.String(), stderr.String()
	}

	code, out, stderr := run("pin-status", "--json")
	if code != 0 {
		t.Fatalf("pin-status exit=%d stderr=%s", code, stderr)
	}
	var status map[string]any
	if err := json.Unmarshal([]byte(out), &status); err != nil || strings.Count(out, "\n") != 1 {
		t.Fatalf("pin-status --json is not one JSON document: %q (%v)", out, err)
	}
	for _, key := range []string{"required", "pinned", "exempt", "claimed", "stale", "reason", "ledger_max", "phase2_enabled"} {
		if _, ok := status[key]; !ok {
			t.Fatalf("pin-status --json lacks %q: %s", key, out)
		}
	}
	// Phase 2 is off on main (phase2_enabled=false), while required/reason
	// report what a Phase-2-enabled build will require for hosted dry-runs.
	if status["phase2_enabled"] != false || status["required"] != true || status["exempt"] != false || status["reason"] != "unpinned" {
		t.Fatalf("inert status: %s", out)
	}
	if code, out, _ := run("pin-status"); code != 0 || !strings.Contains(out, "required=true") {
		t.Fatalf("pin-status text exit=%d out=%s", code, out)
	}

	// No bundle at <deployment_root>/recovery/pre-phase2: nothing is pinned.
	code, out, stderr = run("pin-recovery", "--restored")
	if code != 1 || out != "" || !strings.Contains(stderr, "verify pre-phase2 recovery point") {
		t.Fatalf("pin-recovery without a bundle exit=%d out=%q stderr=%s", code, out, stderr)
	}
	if code, _, _ := run("pin-status", "--restored"); code != 2 {
		t.Fatalf("pin-status accepted --restored: exit=%d", code)
	}
	if code, _, _ := run("pin-recovery", "--json"); code != 2 {
		t.Fatalf("pin-recovery accepted --json: exit=%d", code)
	}
	if code, out, _ := run("pin-status", "--json"); code != 0 || !strings.Contains(out, `"pinned":false`) {
		t.Fatalf("failed pin changed status: %s", out)
	}
}
