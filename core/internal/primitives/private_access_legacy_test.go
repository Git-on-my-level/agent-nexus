package primitives

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"agent-nexus-core/internal/storage"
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
	ws, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	assertPrivateAccessLabels(t, ws)
	assertPrivateAccessFixedPoint(t, ws)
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
	if _, err := buildPrivateShadow(ctx, db, output); err != nil {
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
	t.Logf("migrated snapshot: %d rows, %d decisions, %d evaluated, zero mismatches", total.resources, total.decisions, total.evaluated)
}
