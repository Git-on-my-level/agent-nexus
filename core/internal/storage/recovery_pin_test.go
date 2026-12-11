package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"modernc.org/sqlite"
)

// establishedPinWorkspace builds a workspace at the last migration before
// Phase 2 (173) that recorded the Release A private-access index, as every
// workspace served by a pre-Phase 2 anx-core has.
func establishedPinWorkspace(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	scopeMust(t, err)
	root := filepath.Join(base, "workspace")
	scopeMust(t, os.MkdirAll(root, 0o755))
	db := mainHistoryDatabase(t, root, compressionVersion-1)
	scopeMust(t, initializePrivateAccessIndex(context.Background(), db))
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	scopeMust(t, db.Close())
	return root
}

func setPhase2Gate(t *testing.T, enabled bool) {
	t.Helper()
	previous := storageCompressionPhase2Gate
	storageCompressionPhase2Gate = func() bool { return enabled }
	t.Cleanup(func() { storageCompressionPhase2Gate = previous })
}

func pinStatus(t *testing.T, root string, phase2 bool) RecoveryPinStatus {
	t.Helper()
	db, err := OpenMaintenanceDatabase(root, false)
	scopeMust(t, err)
	defer db.Close()
	status, err := readRecoveryPinStatus(context.Background(), db, phase2)
	scopeMust(t, err)
	return status
}

func execPinDB(t *testing.T, root string, statements ...string) {
	t.Helper()
	db, err := OpenMaintenanceDatabase(root, true)
	scopeMust(t, err)
	defer db.Close()
	for _, statement := range statements {
		_, err := db.Exec(statement)
		scopeMust(t, err)
	}
}

// advanceLedger records an intervening migration, as a build that applied
// another migration (for example 173 before 174) would.
func advanceLedger(t *testing.T, root string, version int) {
	t.Helper()
	db, err := OpenMaintenanceDatabase(root, false)
	scopeMust(t, err)
	ledger, err := activeMigrationLedger(context.Background(), db)
	scopeMust(t, err)
	scopeMust(t, db.Close())
	if version == compressionVersion {
		version++ // an intervening migration, not Phase 2 itself
	}
	execPinDB(t, root, fmt.Sprintf(`INSERT INTO %s(version,applied_at) VALUES(%d,'now')`, ledger, version))
}

func enforcePin(t *testing.T, root string, phase2 bool) error {
	t.Helper()
	db, err := OpenMaintenanceDatabase(root, true)
	scopeMust(t, err)
	defer db.Close()
	return enforcePrePhase2RecoveryPin(context.Background(), db, phase2)
}

func pinRecovery(t *testing.T, root string, restored bool) (RecoveryPinResult, error) {
	t.Helper()
	return PinPrePhase2Recovery(context.Background(), root, restored)
}

func TestRecoveryPinStatusInertWhilePhase2Disabled(t *testing.T) {
	root := establishedPinWorkspace(t)
	status := pinStatus(t, root, false)
	// F2: Even while Phase 2 is disabled, pin-status reports what an enabled
	// build would require (so hosted updater dry-runs can see unpinned
	// workspaces), while phase2_enabled=false and startup remains inert.
	if status.Phase2Enabled || !status.Required || status.Pinned || status.Exempt || status.Reason != "unpinned" || status.LedgerMax == 0 {
		t.Fatalf("inert status = %+v", status)
	}
	scopeMust(t, enforcePin(t, root, false))
	if pinStatus(t, root, false).Claimed {
		t.Fatal("an inert gate recorded a claim")
	}
	// A disabled build must not block startup of an unpinned workspace.
	setPhase2Gate(t, false)
	ws, err := InitializeServingWorkspace(context.Background(), root)
	scopeMust(t, err)
	scopeMust(t, ws.Close())
}

func TestRecoveryPinStatusExemptsWorkspacesWithoutReleaseAIndex(t *testing.T) {
	t.Run("empty workspace without index", func(t *testing.T) {
		root := establishedPinWorkspace(t)
		execPinDB(t, root, `DROP TABLE ra_private_migration`)
		status := pinStatus(t, root, true)
		if !status.Exempt || status.Required || status.Reason != "release-a-index-absent" {
			t.Fatalf("status = %+v", status)
		}
		scopeMust(t, enforcePin(t, root, true))
	})
	t.Run("populated pre-Release-A backup requires pin", func(t *testing.T) {
		root := establishedPinWorkspace(t)
		execPinDB(t, root, `DROP TABLE ra_private_migration; INSERT INTO threads(id,updated_at,updated_by,body_json) VALUES('t-legacy','2026-01-01T00:00:00Z','owner','{}')`)
		status := pinStatus(t, root, true)
		if status.Exempt || !status.Required || status.Reason != "unpinned" {
			t.Fatalf("populated pre-Release-A status = %+v", status)
		}
		if err := enforcePin(t, root, true); !errors.Is(err, errPrePhase2RecoveryUnpinned) {
			t.Fatalf("populated pre-Release-A enforce: %v", err)
		}
	})
	t.Run("interrupted first boot", func(t *testing.T) {
		root := t.TempDir()
		db := mainHistoryDatabase(t, root, 100)
		scopeMust(t, db.Close())
		status := pinStatus(t, root, true)
		if !status.Exempt || status.Required || status.LedgerMax != 100 {
			t.Fatalf("status = %+v", status)
		}
		scopeMust(t, enforcePin(t, root, true))
	})
	t.Run("empty database", func(t *testing.T) {
		root := t.TempDir()
		db, err := sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath))
		scopeMust(t, err)
		scopeMust(t, db.Ping())
		scopeMust(t, db.Close())
		status := pinStatus(t, root, true)
		if !status.Exempt || status.Required || status.LedgerMax != 0 {
			t.Fatalf("status = %+v", status)
		}
	})
}

func TestRecoveryPinRequiredPinnedStaleAndClaimed(t *testing.T) {
	root := establishedPinWorkspace(t)
	status := pinStatus(t, root, true)
	if !status.Required || status.Pinned || status.Exempt || status.Reason != "unpinned" {
		t.Fatalf("unpinned status = %+v", status)
	}
	if err := enforcePin(t, root, true); !errors.Is(err, errPrePhase2RecoveryUnpinned) {
		t.Fatalf("unpinned enforce: %v", err)
	}

	writePinBundle(t, root, root, PrePhase2RecoveryPath(root))
	result, err := pinRecovery(t, root, false)
	scopeMust(t, err)
	status = pinStatus(t, root, true)
	if !status.Required || !status.Pinned || status.Stale || status.Reason != "pinned" ||
		status.PinnedLedgerMax == nil || *status.PinnedLedgerMax != status.LedgerMax || result.LedgerMax != status.LedgerMax ||
		status.BackupID != result.Backup.ID {
		t.Fatalf("pinned status = %+v result = %+v", status, result)
	}
	// Pinning twice with the same bundle is idempotent: the evidence table is
	// not part of the snapshot the bundle is compared against.
	_, err = pinRecovery(t, root, false)
	scopeMust(t, err)

	// A migration applied after pinning makes the pin stale.
	advanceLedger(t, root, int(status.LedgerMax)+1)
	status = pinStatus(t, root, true)
	if !status.Stale || status.Pinned || status.Reason != "stale-pin" {
		t.Fatalf("stale status = %+v", status)
	}
	if err := enforcePin(t, root, true); !errors.Is(err, errPrePhase2RecoveryStale) {
		t.Fatalf("stale enforce: %v", err)
	}
	if inert := pinStatus(t, root, false); inert.Phase2Enabled || !inert.Required || !inert.Stale || inert.Reason != "stale-pin" {
		t.Fatalf("inert stale status = %+v", inert)
	}

	// Re-pin with a fresh bundle, then make the first gated start claim it.
	scopeMust(t, os.RemoveAll(PrePhase2RecoveryPath(root)))
	writePinBundle(t, root, root, PrePhase2RecoveryPath(root))
	_, err = pinRecovery(t, root, false)
	scopeMust(t, err)
	scopeMust(t, enforcePin(t, root, true))
	status = pinStatus(t, root, true)
	if !status.Claimed || !status.Pinned || status.Reason != "claimed" {
		t.Fatalf("claimed status = %+v", status)
	}
	// A crash after an intervening migration (173 before 174) must not
	// strand the workspace: the claim survives ledger growth.
	advanceLedger(t, root, int(status.LedgerMax)+1)
	status = pinStatus(t, root, true)
	if !status.Claimed || !status.Pinned || status.Stale {
		t.Fatalf("claimed restart status = %+v", status)
	}
	scopeMust(t, enforcePin(t, root, true))
	if _, err := pinRecovery(t, root, false); err == nil || !strings.Contains(err.Error(), "already claimed") {
		t.Fatalf("re-pin after claim: %v", err)
	}
}

func TestServingStartupEnforcesRecoveryPinWhenPhase2Enabled(t *testing.T) {
	ctx := context.Background()
	root := establishedPinWorkspace(t)
	setPhase2Gate(t, true)

	if ws, err := InitializeServingWorkspace(ctx, root); !errors.Is(err, errPrePhase2RecoveryUnpinned) {
		if ws != nil {
			ws.Close()
		}
		t.Fatalf("unpinned serving start: %v", err)
	}
	// The refused start applied nothing: the workspace is still pre-Phase 2.
	if status := pinStatus(t, root, true); status.LedgerMax != compressionVersion-1 || status.Reason != "unpinned" {
		t.Fatalf("refused serving start changed the workspace: %+v", status)
	}

	writePinBundle(t, root, root, PrePhase2RecoveryPath(root))
	_, err := pinRecovery(t, root, false)
	scopeMust(t, err)
	for range 2 {
		ws, err := InitializeServingWorkspace(ctx, root)
		scopeMust(t, err)
		scopeMust(t, ws.Close())
	}
	if status, err := ReadRecoveryPinStatus(ctx, root); err != nil || !status.Claimed || status.RecoveryPath != PrePhase2RecoveryPath(root) {
		t.Fatalf("status after gated start = %+v, %v", status, err)
	}
}

func TestPinRecoveryRestoredAcceptsMatchingDigestFromAnotherDirectory(t *testing.T) {
	source := establishedPinWorkspace(t)
	// A bundle taken from source, restored into another deployment.
	base, err := filepath.EvalSymlinks(t.TempDir())
	scopeMust(t, err)
	restored := filepath.Join(base, "workspace")
	scopeMust(t, os.MkdirAll(restored, 0o755))
	staging := filepath.Join(t.TempDir(), "state.sqlite")
	copyPinFixtureSQLite(t, source, staging)
	payload, err := os.ReadFile(staging)
	scopeMust(t, err)
	scopeMust(t, os.WriteFile(NewLayout(restored).DatabasePath, payload, 0o600))
	writePinBundleFrom(t, source, PrePhase2RecoveryPath(restored), staging)

	if _, err := pinRecovery(t, restored, false); err == nil || !strings.Contains(err.Error(), "different workspace directory") {
		t.Fatalf("foreign bundle without --restored: %v", err)
	}
	result, err := pinRecovery(t, restored, true)
	scopeMust(t, err)
	if !result.Restored || result.Backup.SourceRoot != source {
		t.Fatalf("restored pin = %+v", result)
	}
	if status := pinStatus(t, restored, true); !status.Pinned {
		t.Fatalf("restored status = %+v", status)
	}

	// A restored workspace whose content no longer matches the bundle is
	// rejected even with --restored.
	execPinDB(t, restored, `DELETE FROM `+recoveryEvidenceTable,
		`INSERT INTO ask_subject_cards(actor_id,card_id) VALUES('drifted','card')`)
	if _, err := pinRecovery(t, restored, true); err == nil || !strings.Contains(err.Error(), "does not match the live workspace snapshot") {
		t.Fatalf("digest mismatch with --restored: %v", err)
	}
	if status := pinStatus(t, restored, true); status.Pinned {
		t.Fatalf("rejected pin recorded evidence: %+v", status)
	}
}

func TestPinRecoveryRejectsPhase2Workspace(t *testing.T) {
	root := establishedPinWorkspace(t)
	writePinBundle(t, root, root, PrePhase2RecoveryPath(root))
	execPinDB(t, root, `CREATE TABLE storage_compression_state(class TEXT PRIMARY KEY)`)
	// The schema table without the ledger row is already Phase 2 to
	// pin-recovery. Startup must agree, or the gate waits for a pin that
	// cannot be recorded.
	status := pinStatus(t, root, true)
	if status.Required || status.Reason != "phase2-applied" {
		t.Fatalf("partial phase 2 status = %+v", status)
	}
	if err := enforcePin(t, root, true); err != nil {
		t.Fatalf("partial phase 2 blocks startup: %v", err)
	}
	if _, err := pinRecovery(t, root, false); err == nil || !strings.Contains(err.Error(), "pin recovery before upgrading") {
		t.Fatalf("pin on a Phase 2 workspace: %v", err)
	}
}

func writePinBundle(t *testing.T, live, manifestRoot, bundle string) {
	t.Helper()
	staging := filepath.Join(t.TempDir(), "state.sqlite")
	copyPinFixtureSQLite(t, live, staging)
	writePinBundleFrom(t, manifestRoot, bundle, staging)
}

func copyPinFixtureSQLite(t *testing.T, root, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", sqliteReadOnlyDSN(NewLayout(root).DatabasePath))
	scopeMust(t, err)
	defer db.Close()
	conn, err := db.Conn(context.Background())
	scopeMust(t, err)
	defer conn.Close()
	scopeMust(t, conn.Raw(func(raw any) (err error) {
		backup, err := raw.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		}).NewBackup(path)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, backup.Finish()) }()
		for {
			more, err := backup.Step(1024)
			if err != nil || !more {
				return err
			}
		}
	}))
}

// writePinBundleFrom writes the hosted backup layout: manifest.env,
// SHA256SUMS and workspace/state.sqlite.
func writePinBundleFrom(t *testing.T, manifestRoot, bundle, staging string) {
	t.Helper()
	writePinBundleFile(t, manifestRoot, bundle, staging, false)
}

// writePinBundleFile writes the bundle with workspace/state.sqlite.zst when
// compress is set, as hosted backups do.
func writePinBundleFile(t *testing.T, manifestRoot, bundle, staging string, compress bool) {
	t.Helper()
	scopeMust(t, os.MkdirAll(filepath.Join(bundle, "workspace"), 0o700))
	db, err := openImmutablePrivateAccessDB(staging)
	scopeMust(t, err)
	queries := []string{"PRAGMA schema_version", "PRAGMA user_version", "SELECT count(*) FROM artifacts",
		"SELECT count(*) FROM agents", "SELECT count(*) FROM auth_invites", "SELECT count(*) FROM documents",
		"SELECT count(*) FROM document_revisions"}
	values := make([]any, len(queries))
	for i, query := range queries {
		var v int64
		scopeMust(t, db.QueryRow(query).Scan(&v))
		values[i] = v
	}
	scopeMust(t, db.Close())
	raw, err := os.ReadFile(staging)
	scopeMust(t, err)
	name := "workspace/state.sqlite"
	if compress {
		name += ".zst"
		scopeMust(t, os.WriteFile(filepath.Join(bundle, name), zstdPinPayload(t, raw), 0o600))
	} else {
		scopeMust(t, os.WriteFile(filepath.Join(bundle, name), raw, 0o600))
	}
	record := fmt.Sprintf("SOURCE_WORKSPACE_ROOT='%s'\nCREATED_AT=%s\nSQLITE_BACKUP_PATH=%s\nSQLITE_BACKUP_SHA256=%x\n",
		manifestRoot, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano), name, sha256.Sum256(raw))
	record += fmt.Sprintf("SQLITE_SCHEMA_VERSION=%d\nSQLITE_USER_VERSION=%d\nARTIFACT_COUNT=%d\nAGENT_COUNT=%d\n"+
		"INVITE_COUNT=%d\nDOCUMENT_COUNT=%d\nDOCUMENT_REVISION_COUNT=%d\n", values...)
	scopeMust(t, os.WriteFile(filepath.Join(bundle, "manifest.env"), []byte(record), 0o600))
	writePinBundleSums(t, bundle)
}

func writePinBundleSums(t *testing.T, bundle string) {
	t.Helper()
	var sums strings.Builder
	entries, err := filepath.Glob(filepath.Join(bundle, "workspace", "state.sqlite*"))
	scopeMust(t, err)
	if len(entries) != 1 {
		t.Fatalf("bundle payloads = %v", entries)
	}
	for _, entry := range []string{"manifest.env", "workspace/" + filepath.Base(entries[0])} {
		raw, err := os.ReadFile(filepath.Join(bundle, entry))
		scopeMust(t, err)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(raw), entry)
	}
	scopeMust(t, os.WriteFile(filepath.Join(bundle, "SHA256SUMS"), []byte(sums.String()), 0o600))
}

func zstdPinPayload(t *testing.T, raw []byte) []byte {
	t.Helper()
	writer, err := zstd.NewWriter(nil)
	scopeMust(t, err)
	defer writer.Close()
	return writer.EncodeAll(raw, nil)
}

// coldPinBundle writes a .zst bundle from the stopped live file itself, as a
// cold backup of a stopped workspace is, and returns the decoded size.
func coldPinBundle(t *testing.T, root string) int64 {
	t.Helper()
	live := NewLayout(root).DatabasePath
	for _, suffix := range []string{"-wal", "-journal"} {
		if info, err := os.Stat(live + suffix); err == nil && info.Size() > 0 {
			t.Fatalf("fixture workspace is not cold: %s has %d bytes", suffix, info.Size())
		}
	}
	raw, err := os.ReadFile(live)
	scopeMust(t, err)
	staging := filepath.Join(t.TempDir(), "state.sqlite")
	scopeMust(t, os.WriteFile(staging, raw, 0o600))
	writePinBundleFile(t, root, PrePhase2RecoveryPath(root), staging, true)
	return int64(len(raw))
}

// stubPinScratch points scratch verification at an empty directory whose
// reported free space is just below decoded+margin unless room is set.
func stubPinScratch(t *testing.T, decoded int64, room bool) (string, *int) {
	t.Helper()
	scratch, err := filepath.EvalSymlinks(t.TempDir())
	scopeMust(t, err)
	t.Setenv(privateAccessBackupTempEnv, scratch)
	calls := 0
	previous := privateAccessBackupFreeBytes
	privateAccessBackupFreeBytes = func(string) (int64, error) {
		calls++
		if room {
			return privateAccessBackupMargin + decoded, nil
		}
		return privateAccessBackupMargin + decoded - 1, nil
	}
	t.Cleanup(func() { privateAccessBackupFreeBytes = previous })
	return scratch, &calls
}

func scratchEntries(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	scopeMust(t, filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			names = append(names, path)
		}
		return nil
	}))
	return names
}

func TestPinRecoveryStreamsColdZstdBundleWithoutScratch(t *testing.T) {
	root := establishedPinWorkspace(t)
	decoded := coldPinBundle(t, root)
	scratch, calls := stubPinScratch(t, decoded, false)
	result, err := pinRecovery(t, root, false)
	scopeMust(t, err)
	if *calls != 0 {
		t.Fatalf("streaming verification measured scratch space %d times", *calls)
	}
	if entries := scratchEntries(t, scratch); len(entries) != 0 {
		t.Fatalf("streaming verification wrote scratch files: %v", entries)
	}
	status := pinStatus(t, root, true)
	if !status.Pinned || status.BackupID != result.Backup.ID || result.Backup.SnapshotSHA256 == "" {
		t.Fatalf("streamed pin status = %+v result = %+v", status, result)
	}
}

func TestPinRecoveryStreamingRejectsCorruptBundles(t *testing.T) {
	bundleFile := func(root, name string) string {
		return filepath.Join(PrePhase2RecoveryPath(root), filepath.FromSlash(name))
	}
	for _, tc := range []struct {
		name, want string
		corrupt    func(t *testing.T, root string)
	}{
		{"compressed byte without new sums", "checksum mismatch", func(t *testing.T, root string) {
			flipPinByte(t, bundleFile(root, "workspace/state.sqlite.zst"))
		}},
		{"compressed byte with new sums", "", func(t *testing.T, root string) {
			flipPinByte(t, bundleFile(root, "workspace/state.sqlite.zst"))
			writePinBundleSums(t, PrePhase2RecoveryPath(root))
		}},
		{"manifest digest", "payload checksum mismatch", func(t *testing.T, root string) {
			path := bundleFile(root, "manifest.env")
			raw, err := os.ReadFile(path)
			scopeMust(t, err)
			lines := strings.Split(string(raw), "\n")
			for i, line := range lines {
				if strings.HasPrefix(line, "SQLITE_BACKUP_SHA256=") {
					lines[i] = "SQLITE_BACKUP_SHA256=" + strings.Repeat("0", 64)
				}
			}
			scopeMust(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600))
			writePinBundleSums(t, PrePhase2RecoveryPath(root))
		}},
		{"manifest count", "does not match ARTIFACT_COUNT", func(t *testing.T, root string) {
			path := bundleFile(root, "manifest.env")
			raw, err := os.ReadFile(path)
			scopeMust(t, err)
			scopeMust(t, os.WriteFile(path, []byte(strings.Replace(string(raw), "ARTIFACT_COUNT=0", "ARTIFACT_COUNT=7", 1)), 0o600))
			writePinBundleSums(t, PrePhase2RecoveryPath(root))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := establishedPinWorkspace(t)
			decoded := coldPinBundle(t, root)
			scratch, _ := stubPinScratch(t, decoded, false)
			tc.corrupt(t, root)
			_, err := pinRecovery(t, root, false)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("corrupt bundle pin: %v, want %q", err, tc.want)
			}
			if status := pinStatus(t, root, true); status.Pinned {
				t.Fatalf("corrupt bundle recorded a pin: %+v", status)
			}
			// A corrupt frame can fall back to the materialized decode, whose
			// private scratch directory keeps only its lock file.
			for _, entry := range scratchEntries(t, scratch) {
				if filepath.Base(entry) != ".lock" {
					t.Fatalf("rejected verification left scratch files: %v", entry)
				}
			}
		})
	}
}

func TestPinRecoveryFallsBackToScratchWhenBundleDiffersFromLive(t *testing.T) {
	root := establishedPinWorkspace(t)
	// An online backup is the same content with different bytes (SQLite
	// rewrites the header), so it cannot be streamed against the live file.
	staging := filepath.Join(t.TempDir(), "state.sqlite")
	copyPinFixtureSQLite(t, root, staging)
	online, err := os.ReadFile(staging)
	scopeMust(t, err)
	live, err := os.ReadFile(NewLayout(root).DatabasePath)
	scopeMust(t, err)
	if string(online) == string(live) {
		t.Fatal("fixture online backup is byte-identical to the live file")
	}
	writePinBundleFile(t, root, PrePhase2RecoveryPath(root), staging, true)

	_, calls := stubPinScratch(t, int64(len(online)), false)
	if _, err := pinRecovery(t, root, false); err == nil || !strings.Contains(err.Error(), "insufficient scratch space") {
		t.Fatalf("fallback without scratch room: %v", err)
	}
	if *calls == 0 {
		t.Fatal("fallback did not enforce the scratch free-space guard")
	}
	scratch, calls := stubPinScratch(t, int64(len(online)), true)
	_, err = pinRecovery(t, root, false)
	scopeMust(t, err)
	if *calls == 0 || !pinStatus(t, root, true).Pinned {
		t.Fatalf("materialized fallback calls=%d status=%+v", *calls, pinStatus(t, root, true))
	}
	for _, entry := range scratchEntries(t, scratch) {
		if filepath.Base(entry) == privateAccessBackupTempDB {
			t.Fatalf("materialized fallback left its decoded database: %s", entry)
		}
	}
}

func flipPinByte(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	scopeMust(t, err)
	raw[len(raw)/2] ^= 0xff
	scopeMust(t, os.WriteFile(path, raw, 0o600))
}
