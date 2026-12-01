package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/sqliteutil"
	"agent-nexus-core/internal/storagecodec"
)

func compressionFixture(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := NewLayout(t.TempDir()).DatabasePath
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`CREATE TABLE resource_access_atom_bodies(atom_key BLOB PRIMARY KEY, body BLOB NOT NULL) WITHOUT ROWID`,
		`CREATE TABLE artifacts(id TEXT PRIMARY KEY, content_refs_json TEXT)`,
		compressionStateDDL,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	return db, path
}

func TestStorageCompressionResumesAndYieldsToWriter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, path := compressionFixture(t)
	defer func() { db.Close() }()
	manifest := fmt.Sprintf(`["%s"]`, strings.Repeat("compressible ", 100))
	writer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	for i := 0; i < compressionRowLimit+20; i++ {
		if _, err := writer.ExecContext(ctx, `INSERT INTO artifacts VALUES(?,?)`, fmt.Sprintf("%04d", i), manifest); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := compressRows(ctx, db, compressionTables[1]); !compactMigrationRetryable(err) {
		t.Fatalf("worker did not yield to active writer: %v", err)
	}
	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}
	first, err := compressRows(ctx, db, compressionTables[1])
	if err != nil || first.Done || first.Visited == 0 || first.Visited > compressionRowLimit || first.Visited != first.Rewritten {
		t.Fatalf("first chunk %+v: %v", first, err)
	}
	before, err := StorageCompressionStatus(ctx, db)
	if err != nil || before[1].Visited != first.Visited {
		t.Fatalf("before reopen %+v: %v", before, err)
	}
	// Reopen after the committed chunk, as a replacement process would.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	for {
		p, err := compressRows(ctx, db, compressionTables[1])
		if err != nil {
			t.Fatal(err)
		}
		if p.Done {
			break
		}
	}
	after, err := StorageCompressionStatus(ctx, db)
	if err != nil || after[1].Visited != compressionRowLimit+20 || after[1].Visited != after[1].Rewritten || after[1].Remaining != 0 {
		t.Fatalf("after reopen %+v: %v", after, err)
	}
	var sameRows int
	q := `SELECT count(*) FROM artifacts WHERE typeof(content_refs_json)='blob' AND ` + resourceaccess.ManifestSQL("content_refs_json") + `=?`
	if err := db.QueryRowContext(ctx, q, manifest).Scan(&sameRows); err != nil || sameRows != compressionRowLimit+20 {
		t.Fatalf("matching rows = %d, %v", sameRows, err)
	}
}

func TestStorageCompressionAtomMixedAndMagicCollision(t *testing.T) {
	ctx := context.Background()
	db, _ := compressionFixture(t)
	defer db.Close()
	payloads := []string{strings.Repeat("a leading legacy TEXT", 100), strings.Repeat("legacy BLOB", 100), storagecodec.RowMagic + "legacy collision"}
	for i, body := range payloads {
		var stored any = body
		if i != 0 {
			stored = []byte(body)
		}
		if _, err := db.Exec(`INSERT INTO resource_access_atom_bodies VALUES(unhex(?),?)`, resourceaccess.AtomKey(body), stored); err != nil {
			t.Fatal(err)
		}
	}
	checkBodies := func(wantPacked bool) {
		t.Helper()
		for _, body := range payloads {
			key := resourceaccess.AtomKey(body)
			var decoded, physical []byte
			q := `SELECT ` + resourceaccess.AtomBodySQL("body", "atom_key") + `, CAST(body AS BLOB) FROM resource_access_atom_bodies WHERE atom_key=unhex(?)`
			if err := db.QueryRow(q, key).Scan(&decoded, &physical); err != nil || !bytes.Equal(decoded, []byte(body)) ||
				resourceaccess.AtomKey(string(decoded)) != key || (wantPacked && bytes.Equal(physical, decoded)) {
				t.Fatalf("atom %s: decoded %d bytes, stored %d, %v", key, len(decoded), len(physical), err)
			}
		}
	}
	checkBodies(false)
	result, err := compressRows(ctx, db, compressionTables[0])
	if err != nil || !result.Done || result.Rewritten != 3 {
		t.Fatalf("rewrite %+v: %v", result, err)
	}
	checkBodies(true)
}

func TestStorageCompressionCannotResurrectCollectedBlob(t *testing.T) {
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	ctx := context.Background()
	db, _ := compressionFixture(t)
	defer db.Close()
	root := t.TempDir()
	backend := blob.NewFilesystemBackend(root)
	body := bytes.Repeat([]byte("collectible content"), 100)
	digest := sha256.Sum256(body)
	hash := hex.EncodeToString(digest[:])
	path := filepath.Join(root, hash)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	wrong := filepath.Join(root, strings.Repeat("0", 64))
	if err := os.WriteFile(wrong, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if rewrite, mismatch, err := blob.PrepareLocalRewrite(ctx, wrong, filepath.Base(wrong)); rewrite != nil || !mismatch || err != nil {
		t.Fatalf("hash mismatch turned into a rewrite: %v, %t, %v", rewrite, mismatch, err)
	}
	rewrite, mismatch, err := blob.PrepareLocalRewrite(ctx, path, hash)
	if err != nil || mismatch || rewrite == nil {
		t.Fatalf("prepare blob rewrite = %v, %t, %v", rewrite, mismatch, err)
	}
	defer rewrite.Close()
	gc, cleanup, err := sqliteutil.BeginMaintenanceChunk(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if _, _, err := publishCompressedBlob(ctx, db, rewrite); !compactMigrationRetryable(err) {
		t.Fatalf("migration failed to yield to GC: %v", err)
	}
	if err := backend.Delete(ctx, hash); err != nil {
		t.Fatal(err)
	}
	if err := gc.Commit(); err != nil {
		t.Fatal(err)
	}
	cleanup()
	if before, _, err := publishCompressedBlob(ctx, db, rewrite); err != nil || before != 0 {
		t.Fatalf("migration published collected blob: %d, %v", before, err)
	}
	if exists, err := backend.Exists(ctx, hash); err != nil || exists {
		t.Fatalf("collected blob resurrected: %t, %v", exists, err)
	}
}

func TestStorageCompressionPreservesArtifactOwnershipOnUpgrade(t *testing.T) {
	ctx := context.Background()
	db := mainHistoryDatabase(t, t.TempDir(), 157)
	defer db.Close()
	manifest := resourceaccess.ReferenceManifest(`["document:private","$` + strings.Repeat("long prose ", 200) + `"]`)
	insert := `INSERT INTO artifacts(id,kind,created_at,created_by,content_type,content_hash,content_refs_json)
		VALUES(?,'doc','2026-01-01','owner','text/plain','fixture',?)`
	if _, err := db.ExecContext(ctx, insert, "legacy", string(manifest)); err != nil {
		t.Fatal(err)
	}
	// Keep later rowids occupied so a rebuild cannot reuse the legacy edge id.
	if _, err := db.ExecContext(ctx, insert, "anchor", `["document:later"]`); err != nil {
		t.Fatal(err)
	}
	var originalEdge int64
	edgeQuery := `SELECT rowid FROM resource_access_edges WHERE source_kind='artifact' AND source_id=? AND target_ref='document:private'`
	if err := db.QueryRowContext(ctx, edgeQuery, "legacy").Scan(&originalEdge); err != nil {
		t.Fatal(err)
	}
	// Use the same schema-only upgrade as the offline tool.
	if err := configureOfflineCompression(ctx, db); err != nil {
		t.Fatal(err)
	}
	compressed, err := compressRows(ctx, db, compressionTables[1])
	if err != nil || compressed.Rewritten != 1 {
		t.Fatalf("manifest rewrite = %+v, %v", compressed, err)
	}
	var edge int64
	if err := db.QueryRowContext(ctx, edgeQuery, "legacy").Scan(&edge); err != nil || edge != originalEdge {
		t.Fatalf("encoding-only update rebuilt the edge: %d -> %d, %v", originalEdge, edge, err)
	}
	for _, tc := range []struct{ mode, want string }{{"off", "text"}, {"read-only", "text"}, {"on", "blob"}} {
		t.Run(tc.mode, func(t *testing.T) {
			t.Setenv("ANX_STORAGE_COMPRESSION", tc.mode)
			if _, err := db.ExecContext(ctx, insert, tc.mode, manifest); err != nil {
				t.Fatal(err)
			}
			var kind, decoded string
			q := `SELECT typeof(content_refs_json),` + resourceaccess.ManifestSQL("content_refs_json") + ` FROM artifacts WHERE id=?`
			if err := db.QueryRowContext(ctx, q, tc.mode).Scan(&kind, &decoded); err != nil || kind != tc.want || decoded != string(manifest) {
				t.Fatalf("manifest %s decoded %d bytes: %v", kind, len(decoded), err)
			}
			if err := db.QueryRowContext(ctx, edgeQuery, tc.mode).Scan(&edge); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, q, "legacy").Scan(&kind, &decoded); err != nil || kind != "blob" || decoded != string(manifest) {
				t.Fatalf("backfilled manifest unreadable in %s mode: %v", tc.mode, err)
			}
		})
	}
}
