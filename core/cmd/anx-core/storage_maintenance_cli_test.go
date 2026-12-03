package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/storage"
)

func TestStorageMaintenanceAccessIndex(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "workspace #1")
	workspace, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()
	if err := workspace.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANX_WORKSPACE_ROOT", root)
	t.Setenv("ANX_ACCESS_TOKEN", "")
	db := workspace.DB()

	run := func(wantCode int, wantError string, args ...string) auth.PrivateAccessIndexState {
		t.Helper()
		var out, stderr bytes.Buffer
		code := runStorageMaintenanceCLI(append([]string{"access-index"}, args...), &out, &stderr)
		if code != wantCode || !strings.Contains(stderr.String(), wantError) {
			t.Fatalf("%v exit=%d stdout=%s stderr=%s", args, code, &out, &stderr)
		}
		var result struct {
			auth.PrivateAccessIndexState
			CompareNote string `json:"compare_note"`
		}
		if code != 0 {
			if out.Len() != 0 {
				t.Fatalf("failure emitted stdout: %s", &out)
			}
			return result.PrivateAccessIndexState
		}
		if err := json.Unmarshal(out.Bytes(), &result); err != nil || !strings.Contains(result.CompareNote, "in-process only") ||
			bytes.Contains(out.Bytes(), []byte(`"compare":`)) {
			t.Fatalf("invalid host status: %s (%v)", &out, err)
		}
		return result.PrivateAccessIndexState
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	epoch := func() int64 {
		t.Helper()
		var version int64
		if err := db.QueryRowContext(ctx, `SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		return version
	}

	initial := run(0, "", "status")
	if initial.Mode != "off" || initial.Ready != (auth.PrivateAccessIndexReadiness{}) ||
		initial.PendingGeneration == nil || initial.Scan == nil || initial.Scan.Phase != 0 || initial.ProvenancePhase != 0 {
		t.Fatalf("unexpected initial status: %+v", initial)
	}
	run(2, "specify off, compare, or on", "set-mode", "ON")
	firstEpoch := epoch()
	run(1, "compare requires ready.roots and ready.closure", "set-mode", "compare")
	run(1, "on requires", "set-mode", "on")
	run(0, "", "set-mode", "off")
	exec(`UPDATE ra_private_pending_scan SET phase=1 WHERE singleton=1`)
	run(1, "compare requires ready.roots and ready.closure", "set-mode", "compare")
	if epoch() != firstEpoch {
		t.Fatal("rejected and unchanged modes advanced the authorization epoch")
	}

	exec(`UPDATE ra_private_pending_scan SET phase=2, batches_completed=7 WHERE singleton=1`)
	exec(`UPDATE ra_private_migration SET phase=1`)
	t.Setenv("ANX_WORKSPACE_ROOT", t.TempDir())
	readTx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer readTx.Rollback()
	readSnapshotMode := func() string {
		t.Helper()
		var mode string
		if err := readTx.QueryRowContext(ctx, `SELECT mode FROM ra_private_control WHERE singleton=1`).Scan(&mode); err != nil {
			t.Fatal(err)
		}
		return mode
	}
	if readSnapshotMode() != "off" {
		t.Fatal("unexpected initial reader snapshot")
	}
	compare := run(0, "", "set-mode", "compare", "--workspace", root)
	if compare.Mode != "compare" || !compare.Ready.Roots || !compare.Ready.Closure || compare.Ready.Scan ||
		compare.Ready.Provenance || compare.Scan == nil || compare.Scan.Phase != 2 || compare.Scan.BatchesCompleted != 7 ||
		compare.Scan.ProvenancePhase != 1 || compare.ProvenancePhase != 1 || readSnapshotMode() != "off" {
		t.Fatalf("unexpected compare status or WAL snapshot: %+v, scan=%+v", compare, compare.Scan)
	}
	if err := readTx.Commit(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANX_WORKSPACE_ROOT", root)
	run(0, "", "set-mode", "compare")
	changedEpoch := epoch()
	if changedEpoch != firstEpoch+1 {
		t.Fatalf("real change and repeated mode advanced the epoch from %d to %d", firstEpoch, changedEpoch)
	}
	var count int
	var source, previous, mode string
	if err := db.QueryRowContext(ctx, `SELECT count(*),max(json_extract(metadata_json,'$.source')),
max(json_extract(metadata_json,'$.previous_mode')),max(json_extract(metadata_json,'$.mode'))
FROM auth_audit_events WHERE event_type='private_access_index_mode_changed'`).Scan(&count, &source, &previous, &mode); err != nil {
		t.Fatal(err)
	}
	if count != 1 || source != "storage-maintenance" || previous != "off" || mode != "compare" {
		t.Fatalf("unexpected audit count=%d source=%q previous=%q mode=%q", count, source, previous, mode)
	}

	exec(`UPDATE ra_private_migration SET phase=3`)
	run(1, "on requires", "set-mode", "on")
	exec(`UPDATE ra_private_migration SET phase=2`)
	exec(`DELETE FROM ra_private_pending_scan`)
	run(1, "on requires", "set-mode", "on")
	drained := run(0, "", "status")
	if !drained.Ready.Scan || drained.Ready.Provenance || drained.Scan != nil || drained.PendingGeneration != nil || drained.ProvenancePhase != 2 {
		t.Fatalf("unexpected status while only provenance is pending: %+v", drained)
	}
	exec(`UPDATE ra_private_migration SET phase=3`)
	exec(`CREATE TRIGGER fail_mode_audit BEFORE INSERT ON auth_audit_events
WHEN NEW.event_type='private_access_index_mode_changed' BEGIN SELECT RAISE(ABORT,'audit fixture'); END`)
	run(1, "audit fixture", "set-mode", "on")
	if got := run(0, "", "status"); got.Mode != "compare" || epoch() != changedEpoch {
		t.Fatalf("failed audit committed a mode change: %+v", got)
	}
	exec(`DROP TRIGGER fail_mode_audit`)
	on := run(0, "", "set-mode", "on")
	if on.Mode != "on" || !on.Ready.Roots || !on.Ready.Closure || !on.Ready.Scan || !on.Ready.Provenance {
		t.Fatalf("unexpected on status: %+v", on)
	}
	exec(`INSERT INTO ra_private_pending_scan(singleton, phase) VALUES(1,0)`)
	if off := run(0, "", "set-mode", "off"); off.Mode != "off" {
		t.Fatalf("rollback mode = %q", off.Mode)
	}
}

func TestStorageMaintenanceRequiresExistingDatabase(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"access-index", "status", "--workspace", root},
		{"access-index", "set-mode", "off", "--workspace", root},
	} {
		var out, stderr bytes.Buffer
		if code := runStorageMaintenanceCLI(args, &out, &stderr); code != 1 || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("%v exit=%d stdout=%s stderr=%s", args, code, &out, &stderr)
		}
		if _, err := os.Stat(storage.NewLayout(root).DatabasePath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("maintenance created a database: %v", err)
		}
	}
}
