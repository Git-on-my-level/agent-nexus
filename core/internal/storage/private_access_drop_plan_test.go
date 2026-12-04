package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func TestPrivateAccessParityBeforePrepareInCompare(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	_, err := ws.DB().Exec(`UPDATE ra_private_control SET mode='compare';
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}')`)
	scopeMust(t, err)
	drainPrivateAccessMatcher(t, ws, true)
	root := ws.Layout().RootDir
	scopeMust(t, ws.Close())
	scopeMust(t, RunPrivateAccessPreDrop(ctx, root, "verify-parity", "", DefaultPrivateAccessBackupMaxAge))
	status, err := ReadPrivateAccessDropStatus(ctx, root)
	scopeMust(t, err)
	if !status.Preflight || status.Independent || status.LegacyParity || status.Mode != "compare" {
		t.Fatalf("unexpected preflight result: %+v", status)
	}
	raw, err := sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	defer raw.Close()
	_, err = raw.Exec(`UPDATE threads SET body_json='{"pm_actor_id":"another"}' WHERE id='private'`)
	scopeMust(t, err)
	status, err = ReadPrivateAccessDropStatus(ctx, root)
	scopeMust(t, err)
	if status.Preflight {
		t.Fatal("preparation parity survived an authorization change")
	}
}

func TestPrivateAccessDropPlanPreservesRecoveryPoints(t *testing.T) {
	ctx := context.Background()
	t.Setenv(privateAccessBackupTempEnv, t.TempDir())
	workspace := scopeFixture(t)
	scopeMust(t, workspace.InitializePrivateAccessIndex(ctx))
	root := workspace.Layout().RootDir
	_, err := workspace.DB().Exec(`CREATE TABLE workspace_backup_runs(id TEXT PRIMARY KEY, status TEXT);
INSERT INTO workspace_backup_runs VALUES('keep','succeeded')`)
	scopeMust(t, err)
	bundle := filepath.Join(root, "backups", "fixture")
	testPrivateAccessWorkspaceBackup(t, root, bundle, true)
	before := privateAccessBackupTree(t, bundle)
	plan, err := PlanPrivateAccessDrop(ctx, root, "", DefaultPrivateAccessBackupMaxAge)
	scopeMust(t, err)
	if plan.Backup == nil || plan.Backup.ID != "fixture" || plan.Backup.SnapshotSHA256 == "" || plan.LegacyParity || len(plan.BlockedBy) == 0 ||
		plan.DatabaseBytes <= 0 || len(plan.LegacyObjects) == 0 {
		t.Fatalf("unexpected draft plan %+v", plan)
	}
	if after := privateAccessBackupTree(t, bundle); !reflect.DeepEqual(before, after) {
		t.Fatalf("recovery bundle changed during maintenance planning: before %v, after %v", before, after)
	}
	var record string
	scopeMust(t, workspace.DB().QueryRow(`SELECT status FROM workspace_backup_runs WHERE id='keep'`).Scan(&record))
	if record != "succeeded" {
		t.Fatalf("recorded recovery point changed: %q", record)
	}
}

func TestPrivateAccessDropStructuralParityLeavesPurgeBlocked(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	db := ws.DB()
	_, err := db.Exec(`UPDATE ra_private_control SET mode='on'`)
	scopeMust(t, err)

	for _, tc := range []struct{ relation, table, values string }{
		{"root", "ra_private_roots", "'thread','test-parity',0,'owner'"},
		{"closure", "ra_private_closure", "'thread','test-parity',0,'owner'"},
		{"selector", "ra_private_spellings", "'thread','test-parity','selector','thread:test-parity',1,X'00',X'00'"},
	} {
		t.Run(tc.relation, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			scopeMust(t, err)
			defer tx.Rollback()
			_, err = tx.Exec("INSERT INTO " + tc.table + " VALUES(" + tc.values + ")")
			scopeMust(t, err)
			if err := verifyPrivateAccessParityRelations(ctx, tx); err == nil || !strings.Contains(err.Error(), tc.relation+" parity mismatch") {
				t.Fatalf("certification accepted mismatched %s relation: %v", tc.relation, err)
			}
		})
	}
	scopeMust(t, ws.VerifyPrivateAccessLegacyParity(ctx))
	status, err := readPrivateAccessDropStatus(ctx, db)
	scopeMust(t, err)
	if !status.LegacyParity || len(status.BlockedBy) != 0 {
		t.Fatalf("three matching relations did not satisfy structural gate: %+v", status)
	}
	root := ws.Layout().RootDir
	scopeMust(t, ws.Close())
	_, err = RunPrivateAccessDrop(ctx, root, "", DefaultPrivateAccessBackupMaxAge)
	if err == nil || !strings.Contains(err.Error(), "Purge and handle reservation: smoke case missing") {
		t.Fatalf("structural parity did not leave the purge gate closed: %v", err)
	}
	raw, err := openPrivateAccessDropPlanDB(root)
	scopeMust(t, err)
	defer raw.Close()
	var started bool
	scopeMust(t, raw.QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_retirement)`).Scan(&started))
	if started {
		t.Fatal("drop wrote its retirement journal without purge coverage")
	}
}

func TestPrivateAccessPinRejectsWorkspaceWithReleaseASchemaBefore168(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	historical := mainHistoryDatabase(t, root, compressionVersion-1)
	scopeMust(t, historical.Close())
	bundle := privateAccessRecoveryPointPath(root)
	testPrivateAccessWorkspaceBackup(t, root, bundle, false)
	before := privateAccessBackupTree(t, bundle)

	db, err := sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	defer db.Close()
	scopeMust(t, initializePrivateAccessIndex(ctx, db))
	scopeMust(t, db.Close())

	err = RunPrivateAccessPreDrop(ctx, root, "pin-recovery", "", DefaultPrivateAccessBackupMaxAge)
	if err == nil || !strings.Contains(err.Error(), "workspace includes Phase 2") {
		t.Fatalf("pin did not identify the workspace with Release A schema: %v", err)
	}
	if !reflect.DeepEqual(before, privateAccessBackupTree(t, bundle)) {
		t.Fatal("failed pin changed the recovery bundle")
	}
}

func TestPrivateAccessPrepareRequiresCurrentBackupAndRecordsEvidence(t *testing.T) {
	ctx := context.Background()
	t.Setenv(privateAccessBackupTempEnv, t.TempDir())
	root := t.TempDir()
	const age = DefaultPrivateAccessBackupMaxAge
	pre168 := mainHistoryDatabase(t, root, 119)
	_, err := pre168.Exec(`CREATE TABLE recovery_fixture(id INTEGER PRIMARY KEY, body TEXT);
INSERT INTO recovery_fixture VALUES(1,'original')`)
	scopeMust(t, err)
	scopeMust(t, pre168.Close())
	recovery := privateAccessRecoveryPointPath(root)
	foreign := t.TempDir()
	db := mainHistoryDatabase(t, foreign, 119)
	_, err = db.Exec(`CREATE TABLE recovery_fixture(id INTEGER PRIMARY KEY, body TEXT);
INSERT INTO recovery_fixture VALUES(1,'unrelated')`)
	scopeMust(t, err)
	scopeMust(t, db.Close())
	writePrivateAccessBackupFixture(t, root, recovery, NewLayout(foreign).DatabasePath, time.Now().Add(-3*age), false)
	foreignBundle := filepath.Join(root, "recovery", "foreign-fixture")
	if err := RunPrivateAccessPreDrop(ctx, root, "pin-recovery", "", age); err == nil || !strings.Contains(err.Error(), "does not match the live workspace snapshot") {
		t.Fatalf("pin accepted an unrelated historical database: %v", err)
	}
	scopeMust(t, os.Rename(recovery, foreignBundle))
	testPrivateAccessWorkspaceBackup(t, root, recovery, true)
	recoveryBefore := privateAccessBackupTree(t, recovery)
	scopeMust(t, RunPrivateAccessPreDrop(ctx, root, "pin-recovery", "", age))
	scopeMust(t, RunPrivateAccessPreDrop(ctx, root, "pin-recovery", "", age))

	ws, err := InitializeWorkspace(ctx, root)
	scopeMust(t, err)
	t.Cleanup(func() { ws.Close() })
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	_, err = ws.DB().Exec(`UPDATE ra_private_control SET mode='compare'`)
	scopeMust(t, err)
	scopeMust(t, ws.Close())
	scopeMust(t, RunPrivateAccessPreDrop(ctx, root, "verify-parity", "", age))
	old := filepath.Join(t.TempDir(), "old")
	testPrivateAccessWorkspaceBackup(t, root, old, false)
	raw, err := sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	_, err = raw.Exec(`UPDATE recovery_fixture SET body='changed' WHERE id=1`)
	scopeMust(t, err)
	scopeMust(t, raw.Close())
	if err := RunPrivateAccessPreDrop(ctx, root, "prepare", old, age); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("prepare accepted stale same-count backup: %v", err)
	}
	status, err := ReadPrivateAccessDropStatus(ctx, root)
	scopeMust(t, err)
	if status.Independent {
		t.Fatal("failed prepare changed the writer")
	}
	current := filepath.Join(t.TempDir(), "current")
	testPrivateAccessWorkspaceBackup(t, root, current, false)
	before := privateAccessBackupTree(t, current)
	goodBundle := filepath.Join(root, "recovery", "pinned-fixture")
	scopeMust(t, os.Rename(recovery, goodBundle))
	if err := RunPrivateAccessPreDrop(ctx, root, "prepare", current, age); err == nil || !strings.Contains(err.Error(), "verified pre-168 recovery point") {
		t.Fatalf("prepare accepted a current backup without a pre-168 recovery point: %v", err)
	}
	plan, err := PlanPrivateAccessDrop(ctx, root, current, age)
	scopeMust(t, err)
	if plan.RecoveryPoint != nil || !strings.Contains(strings.Join(plan.BlockedBy, ";"), "verified pre-168 recovery point") {
		t.Fatalf("plan missed the absent historical backup: %+v", plan)
	}
	err = verifyPre168PrivateAccessFormat(ctx, filepath.Join(current, "workspace", "state.sqlite"))
	if err == nil || !strings.Contains(err.Error(), "migration 168 or later") {
		t.Fatalf("historical-backup check accepted a Phase 2 payload: %v", err)
	}
	scopeMust(t, os.Rename(foreignBundle, recovery))
	plan, err = PlanPrivateAccessDrop(ctx, root, current, age)
	scopeMust(t, err)
	if plan.RecoveryPoint != nil || !strings.Contains(strings.Join(plan.BlockedBy, ";"), "does not match the workspace's pinned backup") {
		t.Fatalf("plan accepted the unrelated historical backup: %+v", plan)
	}
	if err := RunPrivateAccessPreDrop(ctx, root, "prepare", current, age); err == nil || !strings.Contains(err.Error(), "does not match the workspace's pinned backup") {
		t.Fatalf("prepare accepted the unrelated historical backup: %v", err)
	}
	if err := RunPrivateAccessPreDrop(ctx, root, "pin-recovery", "", age); err == nil || !strings.Contains(err.Error(), "does not match the workspace's pinned backup") {
		t.Fatalf("pin replaced the existing historical evidence: %v", err)
	}
	scopeMust(t, os.Rename(recovery, foreignBundle))
	scopeMust(t, os.Rename(goodBundle, recovery))
	plan, err = PlanPrivateAccessDrop(ctx, root, current, age)
	scopeMust(t, err)
	if plan.RecoveryPoint == nil || len(plan.RecoveryPoint.ManifestSHA256) != 64 {
		t.Fatalf("plan did not verify the historical backup: %+v", plan)
	}
	scopeMust(t, RunPrivateAccessPreDrop(ctx, root, "prepare", current, age))
	raw, err = sql.Open("sqlite", sqliteReadOnlyDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	defer raw.Close()
	var proof, audit, recoveryAudit string
	scopeMust(t, raw.QueryRow(`SELECT backup_sha256 FROM ra_private_cutover_evidence WHERE step='prepare'`).Scan(&proof))
	scopeMust(t, raw.QueryRow(`SELECT json_extract(metadata_json,'$.sha256'),json_extract(metadata_json,'$.pre_168_recovery_point.sha256')
FROM auth_audit_events WHERE event_type='private_access_index_prepare'`).Scan(&audit, &recoveryAudit))
	if len(proof) != 64 || proof != audit {
		t.Fatalf("journal and audit disagree: %q and %q", proof, audit)
	}
	if recoveryAudit != plan.RecoveryPoint.SHA256 || !reflect.DeepEqual(recoveryBefore, privateAccessBackupTree(t, recovery)) {
		t.Fatal("prepare changed the historical backup or failed to record its evidence")
	}
	if !reflect.DeepEqual(before, privateAccessBackupTree(t, current)) {
		t.Fatal("prepare modified the recovery bundle")
	}
}

func TestPrivateAccessBackupRejectsStaleForeignAndCountMismatch(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	scopeMust(t, os.WriteFile(NewLayout(root).DatabasePath, []byte("live fixture"), 0600))
	now := time.Now().UTC().Truncate(time.Second)
	for _, tc := range []struct {
		name, want string
		age        time.Duration
		foreign    bool
		count      bool
		journal    bool
	}{
		{"valid", "", time.Minute, false, false, false},
		{"stale", "stale", 25 * time.Hour, false, false, false},
		{"foreign", "different workspace", time.Minute, true, false, false},
		{"count", "ARTIFACT_COUNT", time.Minute, false, true, false},
		{"journal", "-journal", time.Minute, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bundle := t.TempDir()
			recordedRoot := root
			if tc.foreign {
				recordedRoot = t.TempDir()
			}
			testPrivateAccessBackup(t, recordedRoot, bundle, now.Add(-tc.age), false)
			if tc.count {
				path := filepath.Join(bundle, "manifest.env")
				raw, err := os.ReadFile(path)
				scopeMust(t, err)
				scopeMust(t, os.WriteFile(path, []byte(strings.Replace(string(raw), "ARTIFACT_COUNT=0", "ARTIFACT_COUNT=1", 1)), 0600))
				writePrivateAccessFixtureChecksums(t, bundle, "workspace/state.sqlite")
			}
			if tc.journal {
				journal := "workspace/state.sqlite-journal"
				scopeMust(t, os.WriteFile(filepath.Join(bundle, journal), []byte("pending rollback journal"), 0600))
				writePrivateAccessFixtureChecksums(t, bundle, "workspace/state.sqlite", journal)
			}
			before := privateAccessBackupTree(t, bundle)
			_, err := verifyPrivateAccessBackup(ctx, root, bundle, now, DefaultPrivateAccessBackupMaxAge)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("verification received %v, want %q", err, tc.want)
			}
			if !reflect.DeepEqual(before, privateAccessBackupTree(t, bundle)) {
				t.Fatal("backup verification modified the bundle")
			}
		})
	}
}

func testPrivateAccessBackup(t *testing.T, root, bundle string, when time.Time, packed bool) {
	t.Helper()
	staging := filepath.Join(t.TempDir(), "fixture.sqlite")
	db, err := sql.Open("sqlite", staging)
	scopeMust(t, err)
	for _, name := range []string{"artifacts", "agents", "auth_invites", "documents", "document_revisions"} {
		_, err := db.Exec("CREATE TABLE " + name + "(id TEXT PRIMARY KEY)")
		scopeMust(t, err)
	}
	scopeMust(t, db.Close())
	writePrivateAccessBackupFixture(t, root, bundle, staging, when, packed)
}

func testPrivateAccessWorkspaceBackup(t *testing.T, root, bundle string, packed bool) {
	t.Helper()
	staging := filepath.Join(t.TempDir(), "fixture.sqlite")
	db, err := sql.Open("sqlite", sqliteReadOnlyDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	scopeMust(t, copyPrivateAccessSQLite(context.Background(), db, staging))
	scopeMust(t, db.Close())
	writePrivateAccessBackupFixture(t, root, bundle, staging, time.Now().Add(-time.Minute), packed)
}

func writePrivateAccessBackupFixture(t *testing.T, root, bundle, staging string, when time.Time, packed bool) {
	t.Helper()
	scopeMust(t, os.MkdirAll(filepath.Join(bundle, "workspace"), 0700))
	db, err := openImmutablePrivateAccessDB(staging)
	scopeMust(t, err)
	fields := []string{"PRAGMA schema_version", "PRAGMA user_version", "SELECT count(*) FROM artifacts",
		"SELECT count(*) FROM agents", "SELECT count(*) FROM auth_invites", "SELECT count(*) FROM documents",
		"SELECT count(*) FROM document_revisions"}
	values := make([]int64, len(fields))
	for i, query := range fields {
		scopeMust(t, db.QueryRow(query).Scan(&values[i]))
	}
	scopeMust(t, db.Close())
	raw, err := os.ReadFile(staging)
	scopeMust(t, err)
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	name := "workspace/state.sqlite"
	if packed {
		writer, err := zstd.NewWriter(nil)
		scopeMust(t, err)
		raw = writer.EncodeAll(raw, nil)
		writer.Close()
		name += ".zst"
	}
	scopeMust(t, os.WriteFile(filepath.Join(bundle, name), raw, 0600))
	record := fmt.Sprintf("SOURCE_WORKSPACE_ROOT='%s'\nCREATED_AT=%s\nSQLITE_BACKUP_PATH=%s\n"+
		"SQLITE_BACKUP_SHA256=%s\nSQLITE_SCHEMA_VERSION=%d\nSQLITE_USER_VERSION=%d\n"+
		"ARTIFACT_COUNT=%d\nAGENT_COUNT=%d\nINVITE_COUNT=%d\nDOCUMENT_COUNT=%d\nDOCUMENT_REVISION_COUNT=%d\n",
		root, when.UTC().Format(time.RFC3339Nano), name, digest,
		values[0], values[1], values[2], values[3], values[4], values[5], values[6])
	scopeMust(t, os.WriteFile(filepath.Join(bundle, "manifest.env"), []byte(record), 0600))
	writePrivateAccessFixtureChecksums(t, bundle, name)
}

func writePrivateAccessFixtureChecksums(t *testing.T, bundle string, names ...string) {
	t.Helper()
	var lines []string
	for _, entry := range append([]string{"manifest.env"}, names...) {
		raw, err := os.ReadFile(filepath.Join(bundle, entry))
		scopeMust(t, err)
		lines = append(lines, fmt.Sprintf("%x  %s\n", sha256.Sum256(raw), entry))
	}
	scopeMust(t, os.WriteFile(filepath.Join(bundle, "SHA256SUMS"), []byte(strings.Join(lines, "")), 0600))
}

func privateAccessBackupTree(t *testing.T, bundle string) map[string]string {
	t.Helper()
	files := map[string]string{}
	scopeMust(t, filepath.WalkDir(bundle, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err == nil {
			files[path] = fmt.Sprintf("%x", sha256.Sum256(raw))
		}
		return err
	}))
	return files
}
