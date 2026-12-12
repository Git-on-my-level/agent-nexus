package storage

import (
	"context"
	"testing"
	"time"
)

// retirementTestWorkspace is a settled independent workspace.
func retirementTestWorkspace(t *testing.T) *Workspace {
	t.Helper()
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	independentExec(t, ws.DB(), `UPDATE ra_private_control SET mode='on'`)
	if !independentSettled(t, ws) {
		t.Fatal("independent writer is not settled")
	}
	return ws
}

func fenceRetirement(t *testing.T, ws *Workspace) []privateAccessDisposition {
	t.Helper()
	ctx := context.Background()
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	plan, err := startPrivateAccessDropTx(ctx, tx, PrivateAccessBackup{ID: "test"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestPrivateAccessRetirementFenceClassifiesEveryObject(t *testing.T) {
	ws := retirementTestWorkspace(t)
	plan := fenceRetirement(t, ws)
	replaced := 0
	for _, d := range plan {
		if len(d.Replace) != 0 {
			replaced++
		}
	}
	if replaced == 0 {
		t.Fatal("no replacements installed")
	}
	result, err := continuePrivateAccessRetirement(context.Background(), ws.DB(), ws.Layout().DatabasePath, defaultPrivateAccessDrain)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Complete {
		t.Fatalf("drop incomplete: %+v", result)
	}
	var names string
	if err := ws.DB().QueryRow(`SELECT COALESCE(group_concat(name),'') FROM sqlite_schema WHERE name GLOB 'resource_access_*' AND type='table'`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != "resource_access_atom_bodies,resource_access_epoch" && names != "resource_access_epoch,resource_access_atom_bodies" {
		t.Fatalf("remaining legacy tables: %s", names)
	}
}

// The admission ledger-1 worker thins tables the drop retires. On a retired
// (or draining) workspace it must report done rather than loop on dropped
// relations, even if its state table survives or is recreated.
func TestAdmissionLedger1MaintenanceStopsOnRetiredWorkspace(t *testing.T) {
	ctx := context.Background()
	ws := retirementTestWorkspace(t)
	fenceRetirement(t, ws)
	for _, stage := range []string{"draining", "complete"} {
		if stage == "complete" {
			result, err := continuePrivateAccessRetirement(ctx, ws.DB(), ws.Layout().DatabasePath, defaultPrivateAccessDrain)
			if err != nil || !result.Complete {
				t.Fatalf("drop: %+v %v", result, err)
			}
		}
		independentExec(t, ws.DB(), `DROP TABLE IF EXISTS `+admissionLedger1State+`;
CREATE TABLE `+admissionLedger1State+`(phase INTEGER NOT NULL,k1,k2,k3,k4,k5,k6,k7,k8);
INSERT INTO `+admissionLedger1State+`(phase) VALUES(0);
DROP TABLE IF EXISTS resource_access_admission_links;`)
		done, err := maintainAdmissionLedger1Batch(ctx, ws.DB())
		if err != nil || !done {
			t.Fatalf("%s: batch = %v, %v; want done", stage, done, err)
		}
		jobCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		start := time.Now()
		RunAdmissionLedger1Maintenance(jobCtx, ws.DB(), func() { t.Errorf("%s: worker reported a failed batch", stage) })
		cancel()
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("%s: worker kept looping for %s", stage, elapsed)
		}
	}
}
