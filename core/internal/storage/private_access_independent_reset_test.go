package storage

import (
	"context"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
)

func independentEpoch(t *testing.T, ws *Workspace) int64 {
	t.Helper()
	var epoch int64
	if err := ws.DB().QueryRow(`SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&epoch); err != nil {
		t.Fatal(err)
	}
	return epoch
}

func independentSettled(t *testing.T, ws *Workspace) bool {
	t.Helper()
	// The one shared definition readers prove before using the projection.
	var mode string
	var settled bool
	if err := ws.DB().QueryRow(resourceaccess.PrivateReadProofSQL).Scan(&mode, &settled); err != nil {
		t.Fatal(err)
	}
	return settled
}

// H1: one-row pages walk the WITHOUT ROWID manifest table by primary key.
func TestPrivateAccessIndependentPagesWithoutRowIDByPrimaryKey(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t)
	if err := ws.PreparePrivateAccessIndependent(ctx); err != nil {
		t.Fatal(err)
	}
	var manifestPages int
	for i := 0; ; i++ {
		tx, err := ws.DB().BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		done, err := scanPrivateAccessIndependent(ctx, tx, 1)
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		var name, cursor any
		if err := tx.QueryRow(`SELECT input_name,cursor1 FROM ra_private_independent`).Scan(&name, &cursor); err != nil {
			t.Fatal(err)
		}
		if name == "card_update_manifest_nodes" && cursor != nil {
			if _, text := cursor.(string); !text {
				t.Fatalf("manifest cursor is not its text primary key: %T %v", cursor, cursor)
			}
			manifestPages++
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		if i > 100000 {
			t.Fatal("scan did not finish")
		}
	}
	if manifestPages < 2 {
		t.Fatalf("manifest nodes were not paged by key: %d pages", manifestPages)
	}
	requireIndependentParity(t, ws)
}

func TestPrivateAccessPageKeyFailsClosedOnCompositeKey(t *testing.T) {
	ws := scopeFixture(t)
	tx, err := ws.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for table, want := range map[string]string{"events": "rowid", "card_update_manifest_nodes": `"id"`} {
		if key, err := privateAccessPageKey(context.Background(), tx, table); err != nil || key != want {
			t.Fatalf("%s pages by %q, %v; want %q", table, key, err, want)
		}
	}
	if _, err := tx.Exec(`CREATE TABLE composite_input(a,b,PRIMARY KEY(a,b)) WITHOUT ROWID`); err != nil {
		t.Fatal(err)
	}
	if _, err := privateAccessPageKey(context.Background(), tx, "composite_input"); err == nil ||
		!strings.Contains(err.Error(), "single-column primary key") {
		t.Fatalf("composite WITHOUT ROWID key was accepted: %v", err)
	}
}

// H3: a matcher installed by another build is rebuilt atomically, and its
// readers stay unsettled until the conservative rescan proves parity again.
func TestPrivateAccessIndependentFingerprintMismatchRebuilds(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	independentExec(t, ws.DB(), `UPDATE ra_private_control SET mode='on'`)
	if !independentSettled(t, ws) {
		t.Fatal("independent writer did not settle")
	}
	var fingerprint string
	if err := ws.DB().QueryRow(`SELECT matcher_fingerprint FROM ra_private_independent`).Scan(&fingerprint); err != nil || len(fingerprint) != 64 {
		t.Fatalf("fingerprint %q, %v", fingerprint, err)
	}
	// Simulate an older matcher: one program missing, a stale fingerprint
	// and a cursor this binary never wrote.
	independentExec(t, ws.DB(), `DROP TRIGGER ra_private_match_events_insert;
UPDATE ra_private_independent SET matcher_fingerprint='older-build',stage=2,input_name='retired_input',cursor1=7`)
	before := independentEpoch(t, ws)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	var restored, pending bool
	var stage int
	var name any
	var stored string
	if err := ws.DB().QueryRow(`SELECT
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='ra_private_match_events_insert'),
EXISTS(SELECT 1 FROM ra_private_pending_scan),i.stage,i.input_name,i.matcher_fingerprint
FROM ra_private_independent i`).Scan(&restored, &pending, &stage, &name, &stored); err != nil {
		t.Fatal(err)
	}
	if !restored || !pending || stage != 0 || name != nil || stored != fingerprint {
		t.Fatalf("rebuild left restored=%t pending=%t stage=%d input=%v fingerprint=%q", restored, pending, stage, name, stored)
	}
	if independentEpoch(t, ws) <= before {
		t.Fatal("rebuild did not advance the access epoch")
	}
	if independentSettled(t, ws) {
		t.Fatal("readers settled while the conservative rescan was pending")
	}
	// A write during the rescan is still projected by the rebuilt programs.
	independentExec(t, ws.DB(), `INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
VALUES('during','during','custom','2026-01-03T00:00:00Z','owner','[]',json_object('note','thread:private-thread'))`)
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	requireIndependentParity(t, ws)
	if !independentSettled(t, ws) {
		t.Fatal("rescan did not settle")
	}
	// The same binary reopening leaves the programs and state alone.
	before = independentEpoch(t, ws)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	if independentEpoch(t, ws) != before || !independentSettled(t, ws) {
		t.Fatal("matching fingerprint restarted the scan")
	}
}

func TestPrivateAccessIndependentUnknownInputRestarts(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	independentExec(t, ws.DB(), `UPDATE ra_private_independent SET stage=2,input_name='renamed_input',cursor1='x';
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2)`)
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scanPrivateAccessIndependent(ctx, tx, 8); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var stage int
	var name, cursor any
	if err := ws.DB().QueryRow(`SELECT stage,input_name,cursor1 FROM ra_private_independent`).Scan(&stage, &name, &cursor); err != nil {
		t.Fatal(err)
	}
	if stage != 0 || name != nil || cursor != nil {
		t.Fatalf("unknown input resumed: stage=%d input=%v cursor=%v", stage, name, cursor)
	}
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	requireIndependentParity(t, ws)
}

// M1: proofs pinned while settled must not outlive the start of a scan.
func TestPrivateAccessIndependentScanStartAdvancesEpoch(t *testing.T) {
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	before := independentEpoch(t, ws)
	independentExec(t, ws.DB(), `INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2)`)
	if independentEpoch(t, ws) != before+1 {
		t.Fatal("starting a scan did not advance the epoch")
	}
	// A queued change while a scan is already pending does not.
	independentExec(t, ws.DB(), privateAccessIndependentQueue)
	if independentEpoch(t, ws) != before+1 {
		t.Fatal("a coalesced queue entry advanced the epoch")
	}
}
