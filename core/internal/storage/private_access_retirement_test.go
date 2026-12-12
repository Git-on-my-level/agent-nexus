package storage

import (
	"context"
	"strings"
	"testing"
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
	_ = strings.TrimSpace
}
