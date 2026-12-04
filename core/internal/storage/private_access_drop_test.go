package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

func TestPrivateAccessDropResumesAndPreservesRecoveryPoints(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	root := ws.Layout().RootDir
	_, err := ws.DB().Exec(`CREATE TABLE workspace_backup_runs(id TEXT PRIMARY KEY,status TEXT);
CREATE TABLE recovery_snapshots(id TEXT PRIMARY KEY,body BLOB);
INSERT INTO workspace_backup_runs VALUES('backup','succeeded');
INSERT INTO recovery_snapshots VALUES('snapshot',X'001011FF');
INSERT INTO resource_access_series_refs
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<520)
SELECT 'retired','{}',hex(randomblob(512)) FROM n;`)
	scopeMust(t, err)
	bundle := filepath.Join(root, "backups", "current")
	testPrivateAccessWorkspaceBackup(t, root, bundle, false)
	older := filepath.Join(root, "backups", "older")
	scopeMust(t, os.Mkdir(older, 0700))
	scopeMust(t, os.WriteFile(filepath.Join(older, "payload"), []byte("keep this recovery point"), 0600))
	before := privateAccessBackupTree(t, filepath.Dir(bundle))
	scopeMust(t, ws.Close())

	db, err := sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(ctx, nil)
	scopeMust(t, err)
	defer tx.Rollback()
	proof, err := verifyPrivateAccessBackupAgainst(ctx, root, bundle, time.Now(), DefaultPrivateAccessBackupMaxAge, tx)
	scopeMust(t, err)
	var plan PrivateAccessDropPlan
	scopeMust(t, plan.collectBytes(ctx, tx))
	// Use the real derived series table. The full inventory includes serving
	// dependencies the runbook explicitly leaves behind its cutover gate.
	plan.LegacyObjects = []PrivateAccessObject{{Name: "resource_access_series_refs", Type: "table"}}
	scopeMust(t, startPrivateAccessDropTx(ctx, tx, proof, 0, plan))
	scopeMust(t, tx.Commit())
	var present bool
	scopeMust(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='resource_access_series_refs')`).Scan(&present))
	if !present {
		t.Fatal("first commit must fence before removing tables")
	}
	if err := applyAuthorityMigrations(ctx, db); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("startup did not identify the interrupted retirement: %v", err)
	}
	probe, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	scopeMust(t, err)
	_, compactErr := verifyCompactionRetirement(ctx, probe)
	scopeMust(t, probe.Rollback())
	if compactErr == nil || !strings.Contains(compactErr.Error(), "complete private access retirement") {
		t.Fatalf("compaction accepted an interrupted retirement: %v", compactErr)
	}
	if job, err := newCompressionJob(ctx, db, "", t.Logf); err == nil {
		job.close()
		t.Fatal("online compression accepted an interrupted retirement")
	}
	for {
		phase, err := privateAccessDropStep(ctx, db)
		scopeMust(t, err)
		if phase == "triggers_removed" {
			break
		}
	}
	phase, err := privateAccessDropStep(ctx, db)
	scopeMust(t, err)
	var remaining int
	scopeMust(t, db.QueryRow(`SELECT count(*) FROM resource_access_series_refs`).Scan(&remaining))
	if phase != "triggers_removed" || remaining != 520-privateAccessDropRowsPerStep {
		t.Fatalf("drain did not commit one bounded page: phase=%s, remaining=%d", phase, remaining)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := privateAccessDropStep(canceled, db); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled drop step returned %v", err)
	}
	scopeMust(t, db.Close())
	if _, err := RunPrivateAccessDrop(ctx, root, "", DefaultPrivateAccessBackupMaxAge); err == nil || !strings.Contains(err.Error(), "legacy serving and startup dependencies") {
		t.Fatalf("retirement resumed past its closed consumer gate: %v", err)
	}
	db, err = sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	verifyResume := func() error {
		tx, err := db.BeginTx(ctx, nil)
		scopeMust(t, err)
		defer tx.Rollback()
		if err := verifyPrivateAccessDropResume(ctx, tx, root, "", DefaultPrivateAccessBackupMaxAge); err != nil {
			return err
		}
		return tx.Commit()
	}
	checkEvidence := func() {
		t.Helper()
		var agrees bool
		scopeMust(t, db.QueryRow(`SELECT j.backup_id=e.backup_id AND j.backup_manifest_sha256=e.backup_manifest_sha256
AND length(j.backup_manifest_sha256)=64 AND j.backup_sha256=e.backup_sha256 AND j.snapshot_sha256=e.snapshot_sha256
FROM ra_private_retirement j CROSS JOIN ra_private_cutover_evidence e WHERE e.step='drop'`).Scan(&agrees))
		if !agrees {
			t.Fatal("retirement journal did not pin the accepted backup evidence")
		}
	}
	checkEvidence()
	parked := bundle + "-parked"
	scopeMust(t, os.Rename(bundle, parked))
	if err := verifyResume(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retirement resumed without its recorded bundle: %v", err)
	}
	scopeMust(t, os.Rename(parked, bundle))
	checksums := filepath.Join(bundle, "SHA256SUMS")
	valid, err := os.ReadFile(checksums)
	scopeMust(t, err)
	scopeMust(t, os.WriteFile(checksums, []byte("invalid"), 0600))
	if err := verifyResume(); err == nil || !strings.Contains(err.Error(), "invalid backup checksum entry") {
		t.Fatalf("retirement resumed with a damaged bundle: %v", err)
	}
	scopeMust(t, os.WriteFile(checksums, valid, 0600))
	manifestPath := filepath.Join(bundle, "manifest.env")
	manifest, err := os.ReadFile(manifestPath)
	scopeMust(t, err)
	scopeMust(t, os.WriteFile(manifestPath, append(append([]byte(nil), manifest...), []byte("EXTRA='changed'\n")...), 0600))
	writePrivateAccessFixtureChecksums(t, bundle, "workspace/state.sqlite")
	if err := verifyResume(); err == nil || !strings.Contains(err.Error(), "differs from the recorded backup evidence") {
		t.Fatalf("retirement resumed with a valid but different manifest: %v", err)
	}
	scopeMust(t, os.WriteFile(manifestPath, manifest, 0600))
	scopeMust(t, os.WriteFile(checksums, valid, 0600))
	// Recreate the shape of an earlier draft without changing its saved payload
	// or snapshot evidence. Resume adds the missing columns and pins the manifest.
	_, err = db.Exec(`ALTER TABLE ra_private_cutover_evidence DROP COLUMN backup_manifest_sha256;
ALTER TABLE ra_private_retirement DROP COLUMN backup_manifest_sha256;
ALTER TABLE ra_private_retirement DROP COLUMN backup_sha256;
ALTER TABLE ra_private_retirement DROP COLUMN backup_id;
ALTER TABLE ra_private_retirement DROP COLUMN snapshot_sha256;`)
	scopeMust(t, err)
	scopeMust(t, verifyResume())
	checkEvidence()
	saved := remaining
	scopeMust(t, db.QueryRow(`SELECT count(*) FROM resource_access_series_refs`).Scan(&remaining))
	if saved != remaining {
		t.Fatalf("failed resume committed a drop step: %d -> %d rows", saved, remaining)
	}
	phase, err = privateAccessDropStep(ctx, db)
	scopeMust(t, err)
	if phase != "triggers_removed" {
		t.Fatalf("fixture did not finish its table step: %s", phase)
	}
	scopeMust(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='resource_access_series_refs')`).Scan(&present))
	if present {
		t.Fatal("drop did not remove the journaled legacy table")
	}
	var pending int
	scopeMust(t, db.QueryRow(`SELECT count(*) FROM ra_private_retirement_steps WHERE finished_at IS NULL`).Scan(&pending))
	var recovery string
	scopeMust(t, db.QueryRow(`SELECT status||':'||(SELECT hex(body) FROM recovery_snapshots WHERE id='snapshot')
FROM workspace_backup_runs WHERE id='backup'`).Scan(&recovery))
	if pending != 0 || recovery != "succeeded:001011FF" {
		t.Fatalf("journal or recovery changed: pending=%d recovery=%s", pending, recovery)
	}
	if !reflect.DeepEqual(before, privateAccessBackupTree(t, filepath.Dir(bundle))) {
		t.Fatal("drop or reclaim changed a recovery bundle")
	}
}

func TestPrivateAccessDropInventoryRetiresDerivedTables(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scratch := ws.Layout().RootDir
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	drainPrivateAccessMatcher(t, ws, false)
	_, err := ws.DB().Exec(`UPDATE ra_private_control SET mode='on'`)
	scopeMust(t, err)
	_, err = ws.DB().Exec(`
CREATE TABLE resource_access_admission_old_preview(id INTEGER PRIMARY KEY);
CREATE TABLE event_aliases(id INTEGER PRIMARY KEY);
CREATE VIEW admission_event_aliases AS SELECT * FROM event_aliases;
CREATE INDEX legacy_event_alias_explicit ON event_aliases(id);
CREATE TRIGGER legacy_event_alias_writer AFTER INSERT ON event_aliases BEGIN SELECT NEW.id; END;
CREATE TABLE user_access_notes(id INTEGER PRIMARY KEY, body TEXT);
CREATE INDEX user_access_notes_body ON user_access_notes(body);
CREATE TRIGGER user_access_notes_append AFTER INSERT ON user_access_notes BEGIN SELECT NEW.body; END;
INSERT INTO user_access_notes VALUES(1,'preserve');`)
	scopeMust(t, err)
	manifest := `["` + strings.Repeat("compressible note ", 200) + `"]`
	_, err = ws.DB().Exec(`INSERT INTO artifacts(id,kind,created_at,created_by,content_type,content_hash,content_refs_json)
VALUES('kept-artifact','note','2026-01-01T00:00:00Z','owner','text/plain','kept-hash',?)`, manifest)
	scopeMust(t, err)
	bundle := filepath.Join(t.TempDir(), "recovery")
	testPrivateAccessWorkspaceBackup(t, scratch, bundle, false)
	tx, err := ws.DB().BeginTx(ctx, nil)
	scopeMust(t, err)
	defer tx.Rollback()
	backup, err := verifyPrivateAccessBackupAgainst(ctx, scratch, bundle, time.Now(), DefaultPrivateAccessBackupMaxAge, tx)
	scopeMust(t, err)
	var plan PrivateAccessDropPlan
	scopeMust(t, plan.collectBytes(ctx, tx))
	scopeMust(t, startPrivateAccessDropTx(ctx, tx, backup, 0, plan))
	scopeMust(t, tx.Commit())
	_, err = ws.DB().Exec(`CREATE TABLE admission_late_preview(id INTEGER PRIMARY KEY)`)
	scopeMust(t, err)
	if result, err := continuePrivateAccessDrop(ctx, ws.DB()); err == nil || result.Complete || !strings.Contains(err.Error(), "admission_late_preview") {
		t.Fatalf("drop reported completion with a late object: %+v, %v", result, err)
	}
	_, err = ws.DB().Exec(`DROP TABLE admission_late_preview`)
	scopeMust(t, err)
	result, err := continuePrivateAccessDrop(ctx, ws.DB())
	scopeMust(t, err)
	if !result.Complete {
		t.Fatalf("small inventory did not finish: %+v", result)
	}
	if result.DatabaseAfter <= 0 || result.DatabaseAfter > result.DatabaseBefore || result.UserDataShare <= 0 {
		t.Fatalf("invalid retirement byte accounting: %+v", result)
	}
	_, err = ws.DB().Exec(`CREATE TRIGGER late_dependency AFTER INSERT ON user_access_notes
BEGIN SELECT id FROM event_aliases; END`)
	scopeMust(t, err)
	if result, err := continuePrivateAccessDrop(ctx, ws.DB()); err == nil || result.Complete || !strings.Contains(err.Error(), "late_dependency") {
		t.Fatalf("completed drop accepted a late dependency: %+v, %v", result, err)
	}
	if err := applyAuthorityMigrations(ctx, ws.DB()); err == nil || !strings.Contains(err.Error(), "late_dependency") {
		t.Fatalf("startup did not identify the extra dependency in a completed retirement: %v", err)
	}
	_, err = ws.DB().Exec(`DROP TRIGGER late_dependency`)
	scopeMust(t, err)
	scopeMust(t, ws.initializeCompactAccessMetadata(ctx))
	scopeMust(t, ws.InitializeCompactAccessShadow(ctx))
	for _, job := range []struct {
		name string
		run  func(context.Context) (bool, error)
	}{
		{"compact shadow", ws.MaintainCompactAccessBatch},
		{"document history", ws.MaintainDocumentAccessHistoryBatch},
		{"card manifest", ws.MaintainCardManifestBatch},
	} {
		if done, err := job.run(ctx); !done || err != nil {
			t.Fatalf("retired workspace %s job: done=%t err=%v", job.name, done, err)
		}
	}
	scopeMust(t, requireEmptyPrivateAccessLegacyCatalog(ctx, ws.DB()))
	var remaining, note string
	scopeMust(t, ws.DB().QueryRow(`SELECT group_concat(name) FROM
(SELECT name FROM sqlite_schema WHERE type IN ('table','view') AND name GLOB 'resource_access_*' ORDER BY name)`).Scan(&remaining))
	if remaining != "resource_access_epoch,resource_access_series_unknown,resource_access_tombstones" {
		t.Fatalf("unretired derived objects or missing durable inputs: %s", remaining)
	}
	scopeMust(t, ws.DB().QueryRow(`SELECT body FROM user_access_notes WHERE id=1`).Scan(&note))
	var preserved int
	scopeMust(t, ws.DB().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name IN
('user_access_notes','user_access_notes_body','user_access_notes_append','resource_handle_aliases','ref_edges')`).Scan(&preserved))
	if note != "preserve" || preserved != 5 {
		t.Fatalf("retirement changed user objects: note=%q, schema objects=%d", note, preserved)
	}
	t.Run("online compression", func(t *testing.T) {
		requireStorageCompressionPhase2(t)
		t.Setenv("ANX_STORAGE_COMPRESSION", "on")
		job, err := newCompressionJob(ctx, ws.DB(), "", t.Logf)
		scopeMust(t, err)
		defer job.close()
		if len(job.tables) != 1 || job.tables[0].table != "artifacts" {
			t.Fatalf("retired job scheduled the wrong classes: %+v", job.tables)
		}
		for range 3 {
			done, err := job.step(ctx)
			scopeMust(t, err)
			if done {
				break
			}
		}
		var kind, decoded string
		scopeMust(t, ws.DB().QueryRow(`SELECT typeof(content_refs_json),`+
			resourceaccess.ManifestSQL("content_refs_json")+` FROM artifacts WHERE id='kept-artifact'`).Scan(&kind, &decoded))
		if kind != "blob" || decoded != manifest {
			t.Fatal("online compression failed to preserve the retired workspace's manifest")
		}
	})
	scopeMust(t, ws.Close())
	offlineRoot := t.TempDir()
	output := NewLayout(offlineRoot).DatabasePath
	compacted, err := CompactSQLiteOffline(ctx, NewLayout(scratch).DatabasePath, output, CompactOptions{RequireStableAccess: true})
	scopeMust(t, err)
	if compacted.AutoVacuum != 2 {
		t.Fatalf("retired workspace compacted with mode %d", compacted.AutoVacuum)
	}
	t.Run("offline compression", func(t *testing.T) {
		requireStorageCompressionPhase2(t)
		t.Setenv("ANX_STORAGE_COMPRESSION", "on")
		if _, err := CompressStorageOffline(ctx, offlineRoot, t.TempDir(), false); err != nil {
			t.Fatal(err)
		}
		db, err := openPrivateAccessDropPlanDB(offlineRoot)
		scopeMust(t, err)
		defer db.Close()
		scopeMust(t, requireEmptyPrivateAccessLegacyCatalog(ctx, db))
	})
}
