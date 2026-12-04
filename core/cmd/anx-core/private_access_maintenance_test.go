package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"agent-nexus-core/internal/storage"
)

func TestPrivateAccessMaintenanceReadOnlyAndDropGate(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	invoke := func(action string) ([]byte, error) {
		t.Helper()
		args := []string{"drop-legacy-access-index"}
		if action != "" {
			args = append(args, action)
		}
		args = append(args, "--workspace", root)
		var output, diagnostics bytes.Buffer
		err := privateAccessMaintenanceCLI(ctx, args, &output, &diagnostics)
		return output.Bytes(), err
	}
	raw, err := invoke("status")
	if err != nil {
		t.Fatal(err)
	}
	var status storage.PrivateAccessDropStatus
	if err := json.Unmarshal(raw, &status); err != nil || status.Mode != "off" || len(status.BlockedBy) == 0 {
		t.Fatalf("status=%+v: %v", status, err)
	}
	if raw, err := invoke(""); len(raw) != 0 || err == nil || !strings.Contains(err.Error(), "explicit") {
		t.Fatalf("bare command produced %q, %v", raw, err)
	}
	raw, err = invoke("plan")
	if err != nil {
		t.Fatal(err)
	}
	var plan storage.PrivateAccessDropPlan
	if err := json.Unmarshal(raw, &plan); err != nil || plan.Backup != nil || plan.DatabaseBytes <= 0 {
		t.Fatalf("plan=%+v: %v", plan, err)
	}
	var retained int
	if err := ws.DB().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type='table' AND name='resource_access_admission_owners'`).Scan(&retained); err != nil || retained != 1 {
		t.Fatalf("legacy state changed: %v", err)
	}
	if _, err := invoke("drop"); err == nil || !strings.Contains(err.Error(), "stop core") {
		t.Fatalf("drop acquired an active workspace: %v", err)
	}
	if _, err := invoke("pin-recovery"); err == nil || !strings.Contains(err.Error(), "stop core") {
		t.Fatalf("pin-recovery acquired an active workspace: %v", err)
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke("drop"); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("drop proceeded with incomplete gates: %v", err)
	}
	if _, err := invoke("pin-recovery"); err == nil || !strings.Contains(err.Error(), "pin recovery before upgrading") {
		t.Fatalf("pin-recovery allowed retroactive pinning: %v", err)
	}
}
