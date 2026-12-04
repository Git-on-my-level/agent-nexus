package primitives

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

// Opt-in offline acceptance on a stationary pre-release snapshot. All
// migration writes land in a fresh copy under /tmp.
func TestPrivateAccessReleaseLegacySnapshot(t *testing.T) {
	source := os.Getenv("ANX_PRIVATE_ACCESS_MIGRATE_SOURCE")
	if source == "" {
		t.Skip("set ANX_PRIVATE_ACCESS_MIGRATE_SOURCE to a checkpointed pre-release SQLite copy")
	}
	verified, err := openPrivateShadowSource(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := verified.Close(); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("/tmp", "anx-release-a-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	path := storage.NewLayout(root).DatabasePath
	in, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(out, in)
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if copyErr != nil {
		t.Fatal(copyErr)
	}
	ctx := context.Background()
	independent := os.Getenv("ANX_PRIVATE_ACCESS_INDEPENDENT") == "1"
	if independent {
		privateaccessfixture.PinRecovery(ctx, t, root)
	}
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	offlinePrivateAccessDrain(t, ctx, ws)
	assertPrivateAccessLabels(t, ws)
	assertPrivateAccessFixedPoint(t, ws)
	var parityErr error
	if independent {
		t.Log("building from canonical inputs")
		privateaccessfixture.Prepare(t, ws)
		offlinePrivateAccessDrain(t, ctx, ws)
		t.Log("independent scan drained")
		if _, err := ws.DB().ExecContext(ctx, `UPDATE ra_private_control SET mode='compare'`); err != nil {
			t.Fatal(err)
		}
		parityErr = ws.VerifyPrivateAccessLegacyParity(ctx)
		compareSettledWorkspaceEvents(t, ctx, ws)
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openPrivateShadowSource(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	output := filepath.Join(root, "independent")
	if err := os.Mkdir(output, 0700); err != nil {
		t.Fatal(err)
	}
	if independent {
		if err := attachIndependentPrivateMatrix(ctx, db, output); err != nil {
			t.Fatal(err)
		}
	} else if _, err := buildPrivateShadow(ctx, db, output); err != nil {
		t.Fatal(err)
	}
	principals, err := privateShadowPrincipals(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	readers := privateShadowReaders(ctx, principals, true, true)
	total, err := comparePrivateShadow(ctx, db, readers, privateShadowRelations(), privateShadowFixtureReport{t})
	if err != nil || total.mismatches != 0 {
		t.Fatalf("migrated row decisions=%+v: %v", total, err)
	}
	if n := privateShadowReportClosure(t, ctx, db, output); n != 0 {
		t.Fatalf("migrated closure has %d differing labels", n)
	}
	if parityErr != nil {
		t.Fatal(parityErr)
	}
	t.Logf("migrated snapshot: %d rows, %d decisions, %d evaluated, zero mismatches", total.resources, total.decisions, total.evaluated)
}

// Exercise the actual scoped read compiler on the migrated copy. The matrix
// below independently covers the full set of stored authorization relations.
func compareSettledWorkspaceEvents(t *testing.T, ctx context.Context, ws *storage.Workspace) {
	t.Helper()
	if _, err := ws.DB().ExecContext(ctx, `UPDATE ra_private_control SET mode='on'`); err != nil {
		t.Fatal(err)
	}
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	actors, err := ws.DB().QueryContext(ctx, `SELECT DISTINCT CAST(owner AS TEXT) FROM ra_private_roots
WHERE unconditional=0 ORDER BY 1 LIMIT 5`)
	if err != nil {
		t.Fatal(err)
	}
	principals := []string{""}
	for actors.Next() {
		var actor string
		if err := actors.Scan(&actor); err != nil {
			actors.Close()
			t.Fatal(err)
		}
		principals = append(principals, actor)
	}
	if err := actors.Err(); err != nil {
		actors.Close()
		t.Fatal(err)
	}
	actors.Close()
	const query = `SELECT COALESCE(json_group_array(id),'[]') FROM
(SELECT id FROM events ORDER BY id LIMIT 128)`
	for _, actor := range principals {
		scope := AccessScope{ActorID: actor}
		legacy := WithRequestAccessScope(ctx, scope)
		read := WithRequestAccessScope(WithPrivateAccessIndex(ctx), scope)
		var want, got string
		if err := store.db.QueryRowContext(legacy, query).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if err := store.db.QueryRowContext(read, query).Scan(&got); err != nil || got != want {
			t.Fatalf("settled scoped event page differs from released page: %v", err)
		}
	}
	t.Logf("settled scoped event pages match for %d principal scopes", len(principals))
}

func TestPrivateAccessRestoredSnapshotMatrix(t *testing.T) {
	source := os.Getenv("ANX_PRIVATE_ACCESS_RESTORE_SOURCE")
	if source == "" {
		t.Skip("set ANX_PRIVATE_ACCESS_RESTORE_SOURCE to a stopped, prepared SQLite copy")
	}
	ctx := context.Background()
	db, err := openPrivateShadowSource(source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	schema := "main"
	if postDrop := os.Getenv("ANX_PRIVATE_ACCESS_DROPPED_SOURCE"); postDrop != "" {
		retired, err := openPrivateShadowSource(postDrop)
		if err != nil {
			t.Fatal(err)
		}
		var path, name string
		var sequence int
		err = retired.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&sequence, &name, &path)
		retired.Close()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `ATTACH ? AS retired`, privateShadowURI(path, "mode=ro&immutable=1")); err != nil {
			t.Fatal(err)
		}
		var complete bool
		if err := db.QueryRowContext(ctx, `SELECT phase='complete' FROM retired.ra_private_retirement`).Scan(&complete); err != nil || !complete {
			t.Fatalf("post-drop matrix requires a completed retirement fixture: %v", err)
		}
		schema = "retired"
	}
	if err := attachIndependentPrivateMatrixFrom(ctx, db, t.TempDir(), schema); err != nil {
		t.Fatal(err)
	}
	principals, err := privateShadowPrincipals(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	readers := privateShadowReaders(ctx, principals, true, true)
	total, err := comparePrivateShadow(ctx, db, readers, privateShadowRelations(), privateShadowFixtureReport{t})
	if err != nil || total.resources == 0 || total.mismatches != 0 {
		t.Fatalf("restored row decisions=%+v: %v", total, err)
	}
	t.Logf("restored snapshot: %d rows, %d decisions, %d evaluated, zero mismatches", total.resources, total.decisions, total.evaluated)
}

// Each batch commits independently. The opt-in run is bounded by the
// invocation's timeout rather than the fixture helper's small batch count.
func offlinePrivateAccessDrain(t *testing.T, ctx context.Context, ws *storage.Workspace) {
	t.Helper()
	for _, step := range []struct {
		name string
		run  func(context.Context) (bool, error)
	}{
		{"historical provenance", ws.MaintainPrivateAccessProvenanceBatch},
		{"serving scan", ws.MaintainPrivateAccessBatch},
	} {
		for batches := 1; ; batches++ {
			done, err := step.run(ctx)
			if err != nil {
				t.Fatalf("%s batch %d: %v", step.name, batches, err)
			}
			if done {
				t.Logf("%s finished in %d batches", step.name, batches)
				break
			}
		}
	}
}

func attachIndependentPrivateMatrix(ctx context.Context, db *sql.DB, directory string) error {
	return attachIndependentPrivateMatrixFrom(ctx, db, directory, "main")
}

func attachIndependentPrivateMatrixFrom(ctx context.Context, db *sql.DB, directory, schema string) error {
	path := filepath.Join(directory, "shadow.sqlite")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `ATTACH ? AS shadow`, privateShadowURI(path, "mode=rw")); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, privateShadowSchema); err != nil {
		return err
	}
	for _, table := range []struct{ name, columns string }{
		{"roots", "kind,id,unconditional,owner"},
		{"closure", "kind,id,unconditional,owner"},
		{"spellings", "kind,id,mode,ref,is_ref,atom,prose_atom"},
		{"matches", "source_kind,source_id,target_kind,target_id"},
	} {
		name := "ra_private_" + table.name
		if _, err := db.ExecContext(ctx, "INSERT INTO shadow."+name+"("+table.columns+") SELECT "+table.columns+" FROM "+schema+"."+name); err != nil {
			return fmt.Errorf("attach independent %s: %w", name, err)
		}
	}
	return nil
}
