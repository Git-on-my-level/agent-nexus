package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const retirementDigest = "0000000000000000000000000000000000000000000000000000000000000000"

// readyRetirementWorkspace returns the root of a stopped, settled independent
// workspace in incremental auto-vacuum mode, with legacy ledger rows, pinned
// pre-phase2 recovery evidence and a cold pre-drop bundle.
func readyRetirementWorkspace(t *testing.T, legacyRows int) string {
	t.Helper()
	ctx := context.Background()
	ws := retirementTestWorkspace(t)
	conn, err := ws.DB().Conn(ctx)
	scopeMust(t, err)
	for _, statement := range []string{`PRAGMA auto_vacuum=INCREMENTAL`, `VACUUM`} {
		_, err := conn.ExecContext(ctx, statement)
		scopeMust(t, err)
	}
	scopeMust(t, conn.Close())
	if legacyRows > 0 {
		// Bulk legacy history: edges of sources that no longer exist, as a
		// long-lived workspace accumulates. Each carries a distinct atom.
		independentExec(t, ws.DB(), `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
INSERT INTO resource_access_edges(source_kind,source_id,target_ref)
SELECT 'retired','legacy-'||i,'note:'||printf('%0200d',i) FROM n`, legacyRows)
	}
	tx, err := ws.DB().BeginTx(ctx, nil)
	scopeMust(t, err)
	scopeMust(t, insertRecoveryEvidence(ctx, tx, prePhase2RecoveryStep, recoveryPinRow{
		backup:    PrivateAccessBackup{ID: "pre-phase2", SHA256: retirementDigest, ManifestSHA256: retirementDigest, SnapshotSHA256: retirementDigest},
		createdAt: "2026-01-01T00:00:00Z", ledgerMax: 1,
	}))
	scopeMust(t, tx.Commit())
	root := ws.Layout().RootDir
	scopeMust(t, os.MkdirAll(PrePhase2RecoveryPath(root), 0o700))
	scopeMust(t, ws.CloseServing(ctx))
	raw, err := os.ReadFile(NewLayout(root).DatabasePath)
	scopeMust(t, err)
	staging := filepath.Join(t.TempDir(), "state.sqlite")
	scopeMust(t, os.WriteFile(staging, raw, 0o600))
	writePinBundleFile(t, root, PrivateAccessDropBundlePath(root), staging, true)
	return root
}

func retirementFileSize(t *testing.T, root string) int64 {
	t.Helper()
	info, err := os.Stat(NewLayout(root).DatabasePath)
	scopeMust(t, err)
	return info.Size()
}

// The drop is resumable, verifies the cold bundle without scratch, and
// returns the retired ledger's pages to the file system without VACUUM.
func TestPrivateAccessDropShrinksFileAndResumes(t *testing.T) {
	ctx := context.Background()
	root := readyRetirementWorkspace(t, 20000)
	before := retirementFileSize(t, root)
	_, calls := stubPinScratch(t, before, false)

	status, err := PlanPrivateAccessDrop(ctx, root, PrivateAccessDropBundlePath(root), true)
	scopeMust(t, err)
	if len(status.BlockedBy) != 0 || !status.BundleVerified || len(status.Plan) == 0 || !status.RecoveryPinned {
		t.Fatalf("plan = %+v", status)
	}
	config := defaultPrivateAccessDrain
	config.minBatch, config.walCap, config.vacuumPages = 64, 256<<10, 256
	interrupted := errors.New("interrupted")
	privateAccessDrainHook = func(step int) error {
		if step == 5 {
			return interrupted
		}
		return nil
	}
	_, err = runPrivateAccessDrop(ctx, root, PrivateAccessDropBundlePath(root), config)
	privateAccessDrainHook = nil
	if !errors.Is(err, interrupted) {
		t.Fatalf("interrupted drop: %v", err)
	}
	if *calls != 0 {
		t.Fatalf("cold bundle verification used scratch (%d free-space checks)", *calls)
	}
	// The bundle no longer matches the fenced workspace; a resume must not
	// need it again.
	scopeMust(t, os.RemoveAll(PrivateAccessDropBundlePath(root)))
	if _, err := InitializeServingWorkspace(ctx, root); err == nil || !strings.Contains(err.Error(), "rerun") {
		t.Fatalf("serving a half-retired workspace: %v", err)
	}
	result, err := runPrivateAccessDrop(ctx, root, "", config)
	scopeMust(t, err)
	after := retirementFileSize(t, root)
	if !result.Complete || result.RowsDeleted == 0 || result.Checkpoints == 0 || result.VacuumedPages == 0 {
		t.Fatalf("resumed drop = %+v", result)
	}
	if after >= before*3/4 || result.DatabaseAfter != after || result.FreelistBytes != 0 {
		t.Fatalf("state.sqlite did not shrink: before=%d after=%d result=%+v", before, after, result)
	}
	if info, err := os.Stat(NewLayout(root).DatabasePath + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("WAL not truncated: %d bytes", info.Size())
	}
	// Idempotent: a further run is a no-op that reports completion.
	again, err := runPrivateAccessDrop(ctx, root, "", config)
	scopeMust(t, err)
	if !again.Complete || again.RowsDeleted != 0 {
		t.Fatalf("repeat drop = %+v", again)
	}
	requireRetiredSchema(t, root)
}

func requireRetiredSchema(t *testing.T, root string) {
	t.Helper()
	db, err := OpenMaintenanceDatabase(root, false)
	scopeMust(t, err)
	defer db.Close()
	rows, err := db.Query(`SELECT type,name FROM sqlite_schema WHERE name LIKE 'resource\_access\_%' ESCAPE '\' OR sql LIKE '%resource\_access\_%' ESCAPE '\' ORDER BY name`)
	scopeMust(t, err)
	defer rows.Close()
	var left []string
	for rows.Next() {
		var kind, name string
		scopeMust(t, rows.Scan(&kind, &name))
		left = append(left, kind+" "+name)
	}
	scopeMust(t, rows.Err())
	for _, entry := range left {
		ok := slices.ContainsFunc([]string{"resource_access_atom_bodies", "resource_access_epoch"}, func(name string) bool {
			return strings.Contains(entry, name)
		})
		if !ok && !strings.HasPrefix(entry, "trigger ") {
			t.Errorf("legacy object remains: %s", entry)
		}
	}
	tx, err := db.Begin()
	scopeMust(t, err)
	defer tx.Rollback()
	scopeMust(t, requireNoPrivateAccessLegacyReferences(context.Background(), tx, true))
	var version int
	scopeMust(t, tx.QueryRow(`SELECT version FROM ra_private_migration`).Scan(&version))
	if version != privateAccessRetirementVersion {
		t.Fatalf("journal version %d", version)
	}
}

func TestPrivateAccessDropRefusesUnmetPrerequisites(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t) // compare mode, not prepared
	root := ws.Layout().RootDir
	scopeMust(t, ws.CloseServing(ctx))
	_, err := RunPrivateAccessDrop(ctx, root, PrivateAccessDropBundlePath(root))
	for _, want := range []string{"access-index prepare", "pre-phase2 recovery pin"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("drop of an unprepared workspace: %v (want %q)", err, want)
		}
	}
	db, err := OpenMaintenanceDatabase(root, false)
	scopeMust(t, err)
	defer db.Close()
	var journal bool
	scopeMust(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='ra_private_retirement')`).Scan(&journal))
	if journal {
		t.Fatal("a refused drop wrote the retirement journal")
	}
}

// An unclassified legacy dependency aborts the fence before any change.
func TestPrivateAccessDropAbortsOnUnclassifiedTrigger(t *testing.T) {
	ws := retirementTestWorkspace(t)
	independentExec(t, ws.DB(), `CREATE TRIGGER custom_legacy_reader AFTER INSERT ON threads BEGIN
DELETE FROM resource_access_tombstones WHERE id=NEW.id; END`)
	ctx := context.Background()
	tx, err := ws.DB().BeginTx(ctx, nil)
	scopeMust(t, err)
	defer tx.Rollback()
	if _, err := startPrivateAccessDropTx(ctx, tx, PrivateAccessBackup{ID: "x"}, 1); err == nil || !strings.Contains(err.Error(), "custom_legacy_reader") {
		t.Fatalf("unclassified trigger: %v", err)
	}
}

// A retired workspace opens for serving in settled mode and keeps both the
// independent projection and its replacement triggers working.
func TestPrivateAccessRetiredWorkspaceServes(t *testing.T) {
	ctx := context.Background()
	root := readyRetirementWorkspace(t, 0)
	if _, err := RunPrivateAccessDrop(ctx, root, PrivateAccessDropBundlePath(root)); err != nil {
		t.Fatal(err)
	}
	ws, err := InitializeServingWorkspace(ctx, root)
	scopeMust(t, err)
	defer ws.Close()
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	if !independentSettled(t, ws) {
		t.Fatal("retired workspace is not settled")
	}
	// Writes run every replacement and independent trigger.
	independentExec(t, ws.DB(), `INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
VALUES('after-drop','after-drop','custom','2026-02-01T00:00:00Z','owner','[]',json_object('note','see thread:private-thread'))`)
	independentExec(t, ws.DB(), `UPDATE events SET payload_json=json_object('note','event:after-drop') WHERE id='public'`)
	independentExec(t, ws.DB(), `DELETE FROM events WHERE id='chain'`)
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	closure := independentRows(t, ws.DB(), independentClosureSQL)
	for _, want := range []string{"event|after-drop|owner|0", "event|public|owner|0"} {
		if !slices.Contains(closure, want) {
			t.Fatalf("closure after drop lacks %s: %v", want, closure)
		}
	}
	scopeMust(t, ws.Close())
	requireRetiredSchema(t, root)
}
