package storage

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestPrivateAccessPre168RecoveryOpensWithHistoricalReader(t *testing.T) {
	binary := buildPrivateAccessHistoricalReader(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	run := func(action, root string) {
		t.Helper()
		if out, err := exec.CommandContext(ctx, binary, action, root).CombinedOutput(); err != nil {
			t.Fatalf("historical reader %s: %v\n%s", action, err, out)
		}
	}
	source := t.TempDir()
	run("seed", source)
	bundle := privateAccessRecoveryPointPath(source)
	testPrivateAccessWorkspaceBackup(t, source, bundle, false)
	before := privateAccessBackupTree(t, bundle)
	scopeMust(t, RunPrivateAccessPreDrop(ctx, source, "pin-recovery", "", DefaultPrivateAccessBackupMaxAge))
	upgraded, err := InitializeWorkspace(ctx, source)
	scopeMust(t, err)
	scopeMust(t, upgraded.Close())
	db, err := openPrivateAccessDropPlanDB(source)
	scopeMust(t, err)
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	scopeMust(t, err)
	defer tx.Rollback()
	proof, err := verifyPrivateAccessRecoveryPoint(ctx, source, tx)
	scopeMust(t, err)
	path := filepath.Join(bundle, "workspace", "state.sqlite")
	payload, err := os.ReadFile(path)
	scopeMust(t, err)
	restored := t.TempDir()
	restoredPath := NewLayout(restored).DatabasePath
	scopeMust(t, os.WriteFile(restoredPath, payload, 0600))
	digest, err := privateAccessFileDigest(ctx, restoredPath)
	scopeMust(t, err)
	if digest != proof.SHA256 {
		t.Fatal("restored SQLite payload differs from the verified recovery point")
	}
	run("read", restored)
	if !reflect.DeepEqual(before, privateAccessBackupTree(t, bundle)) {
		t.Fatal("restore changed the recovery bundle")
	}
}

func buildPrivateAccessHistoricalReader(t *testing.T) string {
	t.Helper()
	const release = "23e2803ca9506352f5dc7113664c7a346302cea7" // v0.13.86
	const checkout = "../../.."
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	t.Setenv("GIT_NO_LAZY_FETCH", "1")
	if out, err := exec.CommandContext(ctx, "git", "-C", checkout, "cat-file", "-e", release+"^{commit}").CombinedOutput(); err != nil {
		t.Fatalf("historical reader requires v0.13.86 commit %s in the local Git checkout. Use a checkout with full release history. Git reported %v\n%s", release, err, out)
	}
	scratch := t.TempDir()
	archive := filepath.Join(scratch, "historical.tar")
	if out, err := exec.CommandContext(ctx, "git", "-C", checkout, "archive", "--output="+archive, release,
		"core", "contracts/gen/go", "contracts/markdownhygiene", "contracts/visualreport", "tests/channels").CombinedOutput(); err != nil {
		t.Fatalf("archive v0.13.86 from the local checkout: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(ctx, "tar", "-xf", archive, "-C", scratch).CombinedOutput(); err != nil {
		t.Fatalf("extract historical reader source: %v\n%s", err, out)
	}
	program, err := os.ReadFile("testdata/private_access_phase1_recovery.go.txt")
	scopeMust(t, err)
	core := filepath.Join(scratch, "core")
	const fixture = "cmd/private-access-recovery-fixture"
	dir := filepath.Join(core, fixture)
	scopeMust(t, os.MkdirAll(dir, 0700))
	scopeMust(t, os.WriteFile(filepath.Join(dir, "main.go"), program, 0600))
	binary := filepath.Join(scratch, "historical-reader")
	cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", binary, "./"+fixture)
	cmd.Dir = core
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build historical reader: %v\n%s", err, out)
	}
	return binary
}
