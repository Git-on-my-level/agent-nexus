package storage

import (
	"context"
	"errors"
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

// A live commit during the scan must not surface as a parity mismatch.
func TestVerifyPrivateAccessParityRejectsConcurrentWrites(t *testing.T) {
	ctx := context.Background()
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	privateAccessParityAfterScan = func() {
		independentExec(t, ws.DB(), `INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
VALUES('parity-race','parity-race','custom','2026-01-03T00:00:00Z','owner','[]',json_object('note','event:typed'))`)
	}
	defer func() { privateAccessParityAfterScan = nil }()
	if _, err := VerifyPrivateAccessParity(ctx, ws.Layout().RootDir, t.TempDir(), 0); !errors.Is(err, ErrPrivateAccessParityMoved) {
		t.Fatalf("concurrent write: %v", err)
	}
	privateAccessParityAfterScan = nil
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	if result, err := VerifyPrivateAccessParity(ctx, ws.Layout().RootDir, t.TempDir(), 0); err != nil || !result.Matches {
		t.Fatalf("stationary rerun: %+v %v", result, err)
	}
}
