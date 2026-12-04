package privateaccessfixture

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agent-nexus-core/internal/storage"
)

// An empty workspace created with storage.InitializeWorkspace from v0.13.86
// (23e2803ca9506352f5dc7113664c7a346302cea7), closed, then compressed with gzip -n.
//
//go:embed testdata/pre-168.sqlite.gz
var pre168Workspace []byte

// NewPinnedRoot creates a workspace whose historical backup is bound to its
// own schema and rows before the caller opens it with the current build.
func NewPinnedRoot(ctx context.Context, t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	compressed, err := gzip.NewReader(bytes.NewReader(pre168Workspace))
	if err != nil {
		t.Fatal(err)
	}
	defer compressed.Close()
	payload, err := io.ReadAll(compressed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storage.NewLayout(root).DatabasePath, payload, 0600); err != nil {
		t.Fatal(err)
	}
	PinRecovery(ctx, t, root)
	return root
}

func Open(ctx context.Context, t testing.TB) *storage.Workspace {
	t.Helper()
	ws, err := storage.InitializeWorkspace(ctx, NewPinnedRoot(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return ws
}

// Prepare transitions an already-drained test workspace. The fixture seeds
// the preflight proof; tests of the operator command exercise real preflight.
func Prepare(t testing.TB, ws *storage.Workspace) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := ws.DB().ExecContext(ctx, `UPDATE ra_private_control SET mode='compare';
INSERT INTO ra_private_preflight SELECT 1,version FROM resource_access_epoch WHERE singleton=1`)
	must(err)
	bundle := t.TempDir()
	path := createBundlePayload(t, bundle)
	_, err = ws.DB().ExecContext(ctx, `VACUUM INTO ?`, path)
	must(err)
	writeBundleManifest(t, ws.Layout().RootDir, bundle)
	must(ws.PreparePrivateAccessWithBackup(ctx, bundle, storage.DefaultPrivateAccessBackupMaxAge))
}

// PinRecovery creates and pins a backup of a stopped disposable workspace
// before the current build opens it.
func PinRecovery(ctx context.Context, t testing.TB, root string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	recoveryRoot := root
	if filepath.Base(root) == "workspace" {
		recoveryRoot = filepath.Dir(root)
	}
	bundle := filepath.Join(recoveryRoot, "recovery", "pre-168")
	uri := url.URL{Scheme: "file", Path: storage.NewLayout(root).DatabasePath, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	must(err)
	defer db.Close()
	_, err = db.ExecContext(ctx, `VACUUM INTO ?`, createBundlePayload(t, bundle))
	must(err)
	must(db.Close())
	writeBundleManifest(t, root, bundle)
	must(storage.RunPrivateAccessPreDrop(ctx, root, "pin-recovery", "", storage.DefaultPrivateAccessBackupMaxAge))
}

func createBundlePayload(t testing.TB, bundle string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(bundle, "workspace"), 0700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(bundle, "workspace", "state.sqlite")
}

func writeBundleManifest(t testing.TB, root, bundle string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const name = "workspace/state.sqlite"
	root, err := filepath.EvalSymlinks(root)
	must(err)
	path := filepath.Join(bundle, name)
	data, err := os.ReadFile(path)
	must(err)
	digest := sha256.Sum256(data)
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
	backup, err := sql.Open("sqlite", uri.String())
	must(err)
	defer backup.Close()
	var cookie, version, artifacts, agents, invites, documents, revisions int
	err = backup.QueryRowContext(context.Background(), `SELECT (SELECT schema_version FROM pragma_schema_version),(SELECT user_version FROM pragma_user_version),
(SELECT count(*) FROM artifacts),(SELECT count(*) FROM agents),(SELECT count(*) FROM auth_invites),
(SELECT count(*) FROM documents),(SELECT count(*) FROM document_revisions)`).
		Scan(&cookie, &version, &artifacts, &agents, &invites, &documents, &revisions)
	must(err)
	manifest := fmt.Sprintf("SOURCE_WORKSPACE_ROOT=%s\nCREATED_AT=%s\nSQLITE_BACKUP_PATH=%s\n"+
		"SQLITE_BACKUP_SHA256=%x\nSQLITE_SCHEMA_VERSION=%d\nSQLITE_USER_VERSION=%d\n"+
		"ARTIFACT_COUNT=%d\nAGENT_COUNT=%d\nINVITE_COUNT=%d\nDOCUMENT_COUNT=%d\nDOCUMENT_REVISION_COUNT=%d\n",
		root, time.Now().UTC().Format(time.RFC3339Nano), name, digest,
		cookie, version, artifacts, agents, invites, documents, revisions)
	must(os.WriteFile(filepath.Join(bundle, "manifest.env"), []byte(manifest), 0600))
	manifestHash := fmt.Sprintf("%x", sha256.Sum256([]byte(manifest)))
	checksums := fmt.Sprintf("%s  manifest.env\n%x  %s\n", manifestHash, digest, name)
	must(os.WriteFile(filepath.Join(bundle, "SHA256SUMS"), []byte(checksums), 0600))
}
