package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-core/internal/storage"
)

func TestStorageMaintenanceVerifyParityNeedsScratch(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "workspace")
	workspace, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()
	if err := workspace.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	for _, step := range []func(context.Context) (bool, error){workspace.MaintainPrivateAccessProvenanceBatch, workspace.MaintainPrivateAccessBatch} {
		for i := 0; ; i++ {
			done, err := step(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				break
			}
			if i > 10000 {
				t.Fatal("private access maintenance did not finish")
			}
		}
	}
	t.Setenv("ANX_WORKSPACE_ROOT", root)
	t.Setenv(storage.PrivateAccessParityScratchEnv, "")
	run := func(want int, args ...string) (string, string) {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := runStorageMaintenanceCLI(append([]string{"access-index", "verify-parity"}, args...), &out, &stderr); code != want {
			t.Fatalf("%v exit=%d stdout=%s stderr=%s", args, code, &out, &stderr)
		}
		return out.String(), stderr.String()
	}
	if _, stderr := run(1); !strings.Contains(stderr, "--scratch-dir") {
		t.Fatalf("missing scratch dir message: %s", stderr)
	}
	scratch := t.TempDir()
	out, _ := run(0, "--scratch-dir", scratch)
	var result storage.PrivateAccessParity
	if err := json.Unmarshal([]byte(out), &result); err != nil || !result.Matches {
		t.Fatalf("parity %s: %v", out, err)
	}
	t.Setenv(storage.PrivateAccessParityScratchEnv, scratch)
	run(0)
	if entries, _ := os.ReadDir(scratch); len(entries) != 0 {
		t.Fatalf("scratch files left behind: %v", entries)
	}
}
