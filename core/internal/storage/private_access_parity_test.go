package storage

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestVerifyPrivateAccessParityUsesAttachedScratch(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t)
	root := ws.Layout().RootDir
	if _, err := VerifyPrivateAccessParity(ctx, root, "", 0); err == nil || !strings.Contains(err.Error(), PrivateAccessParityScratchEnv) {
		t.Fatalf("missing scratch dir: %v", err)
	}
	schema := func() string {
		var names string
		if err := ws.DB().QueryRow(`SELECT group_concat(name) FROM (SELECT name FROM sqlite_schema ORDER BY name)`).Scan(&names); err != nil {
			t.Fatal(err)
		}
		return names
	}
	before := schema()
	var epoch int64
	if err := ws.DB().QueryRow(`SELECT version FROM resource_access_epoch`).Scan(&epoch); err != nil {
		t.Fatal(err)
	}
	for _, check := range []func(*testing.T){
		// Before the writer is prepared, and once it owns the live projection.
		func(*testing.T) {},
		func(t *testing.T) { prepareIndependent(t, ws); before = schema() },
	} {
		check(t)
		if err := ws.DB().QueryRow(`SELECT version FROM resource_access_epoch`).Scan(&epoch); err != nil {
			t.Fatal(err)
		}
		scratch := t.TempDir()
		// A batch of one exercises every cursor across many scratch commits.
		result, err := VerifyPrivateAccessParity(ctx, root, scratch, 1)
		if err != nil {
			t.Fatal(err)
		}
		if !result.Matches || result.LegacyOwners == 0 || result.LegacyOwners != result.ProjectedOwners {
			t.Fatalf("parity: %+v", result)
		}
		if entries, _ := os.ReadDir(scratch); len(entries) != 0 {
			t.Fatalf("scratch files left behind: %v", entries)
		}
		var after int64
		if err := ws.DB().QueryRow(`SELECT version FROM resource_access_epoch`).Scan(&after); err != nil || after != epoch {
			t.Fatalf("verify-parity wrote the live epoch: %d -> %d (%v)", epoch, after, err)
		}
		if schema() != before {
			t.Fatal("verify-parity changed the live schema")
		}
	}

	// A legacy owner the sources do not support is reported, not hidden.
	independentExec(t, ws.DB(), `INSERT INTO resource_access_admission_owners(ledger,kind,id,unconditional,owner,roots) VALUES(2,'event','parity-ghost',0,'owner',1)`)
	result, err := VerifyPrivateAccessParity(ctx, root, t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Matches || result.Missing != 1 || len(result.Examples) != 1 || !strings.Contains(result.Examples[0], "parity-ghost") {
		t.Fatalf("mismatch not reported: %+v", result)
	}
}

// verify-parity reads the live database from one pinned snapshot: a live
// commit during the scan (one that changes both the legacy owners and the
// projected closure) never surfaces as a mismatch or a failed run, and the
// snapshot proof (data_version) holds.
func TestVerifyPrivateAccessParityPinsLiveSnapshot(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	var before, after int64
	owners := `SELECT count(*) FROM resource_access_admission_owners WHERE ledger=2`
	privateAccessParityAfterScan = func() {
		scopeMust(t, ws.DB().QueryRow(owners).Scan(&before))
		independentExec(t, ws.DB(), `INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json)
VALUES('parity-race','parity-race','custom','2026-01-03T00:00:00Z','owner',(SELECT id FROM threads WHERE json_extract(body_json,'$.pm_actor_id')<>'' LIMIT 1),'[]','{}')`)
		scopeMust(t, ws.DB().QueryRow(owners).Scan(&after))
	}
	defer func() { privateAccessParityAfterScan = nil }()
	result, err := VerifyPrivateAccessParity(ctx, ws.Layout().RootDir, t.TempDir(), 0)
	if err != nil || !result.Matches {
		t.Fatalf("concurrent write: %+v %v", result, err)
	}
	if after == before {
		t.Fatal("the concurrent write did not change the legacy owners; the test proves nothing")
	}
	if result.LegacyOwners != before {
		t.Fatalf("comparison read %d legacy owners, want the pinned %d (live now %d)", result.LegacyOwners, before, after)
	}
	privateAccessParityAfterScan = nil
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	if result, err := VerifyPrivateAccessParity(ctx, ws.Layout().RootDir, t.TempDir(), 0); err != nil || !result.Matches || result.LegacyOwners != after {
		t.Fatalf("stationary rerun: %+v %v", result, err)
	}

	// A routine WAL checkpoint (the serving watchdog's PASSIVE or TRUNCATE)
	// during the run cannot move the pinned snapshot or fail the run; a
	// TRUNCATE simply cannot pass the reader until the run ends.
	for _, mode := range []string{"PASSIVE", "TRUNCATE"} {
		independentExec(t, ws.DB(), `INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
VALUES(?,?,'custom','2026-01-04T00:00:00Z','owner','[]','{}')`, "parity-wal-"+mode, "parity-wal-"+mode)
		drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
		privateAccessParityAfterScan = func() {
			if _, err := ws.DB().Exec(`PRAGMA wal_checkpoint(` + mode + `)`); err != nil {
				t.Error(err)
			}
		}
		result, err := VerifyPrivateAccessParity(ctx, ws.Layout().RootDir, t.TempDir(), 0)
		privateAccessParityAfterScan = nil
		if err != nil || !result.Matches {
			t.Fatalf("checkpoint %s during verify-parity: %+v %v", mode, result, err)
		}
	}
	// The run released its snapshot: a TRUNCATE checkpoint now empties the WAL.
	independentExec(t, ws.DB(), `PRAGMA wal_checkpoint(TRUNCATE)`)
	if info, err := os.Stat(ws.Layout().DatabasePath + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("WAL still %d bytes after the run; the parity snapshot leaked", info.Size())
	}
}
