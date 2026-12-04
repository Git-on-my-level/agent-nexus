package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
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

func requireStorageCompressionPhase2(t *testing.T) {
	t.Helper()
	if !storagecodec.StorageCompressionPhase2 {
		t.Skip("storage packing and migration 168 ship in phase 2")
	}
}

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
	requireStorageCompressionPhase2(t)
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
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
	t.Run("backfill", func(t *testing.T) {
		requireStorageCompressionPhase2(t)
		t.Setenv("ANX_STORAGE_COMPRESSION", "on")
		result, err := compressRows(context.Background(), db, compressionTables[0])
		if err != nil || !result.Done || result.Rewritten != 3 {
			t.Fatalf("rewrite %+v: %v", result, err)
		}
		checkBodies(true)
	})
}

func TestStorageCompressionCannotResurrectCollectedBlob(t *testing.T) {
	requireStorageCompressionPhase2(t)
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
	if rewrite, _, mismatch, err := blob.PrepareLocalRewrite(ctx, wrong, filepath.Base(wrong)); rewrite != nil || !mismatch || err != nil {
		t.Fatalf("hash mismatch turned into a rewrite: %v, %t, %v", rewrite, mismatch, err)
	}
	rewrite, _, mismatch, err := blob.PrepareLocalRewrite(ctx, path, hash)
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

// Exported from the v0.13.85 checkout's migrated database with:
//
//	SELECT type,name,sql FROM sqlite_schema WHERE type IN ('trigger','view')
//	AND (instr(lower(sql),'content_refs_json')
//	  OR instr(lower(sql),'resource_access_atom_bodies')
//	  OR instr(lower(sql),'anx_resource_atom_body')) ORDER BY rowid
func installReleasedCompressionSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	data, err := os.ReadFile("testdata/compression_schema_v0.13.85.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Objects []struct{ Type, Name, SQL string }
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, object := range fixture.Objects {
		if _, err := db.Exec("DROP " + object.Type + " " + object.Name); err != nil {
			t.Fatalf("drop replayed %s: %v", object.Name, err)
		}
	}
	for _, object := range fixture.Objects {
		if _, err := db.Exec(object.SQL); err != nil {
			t.Fatalf("install released %s: %v", object.Name, err)
		}
	}
}

func TestStorageCompressionPreservesArtifactOwnershipOnUpgrade(t *testing.T) {
	requireStorageCompressionPhase2(t)
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	ctx := context.Background()
	db := mainHistoryDatabase(t, t.TempDir(), accessRequestsMigration.Version)
	defer db.Close()
	installReleasedCompressionSchema(t, db)
	verify := func() error {
		t.Helper()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		return verifyStorageCompression(ctx, tx)
	}
	if err := verify(); err == nil {
		t.Fatal("released schema should contain raw readers")
	}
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
	artifactEdges := func() string {
		t.Helper()
		var snapshot string
		if err := db.QueryRowContext(ctx, `SELECT json_group_array(json_array(edge_id,source_id,target_ref,ref_external) ORDER BY edge_id)
			FROM resource_access_edges WHERE source_kind='artifact'`).Scan(&snapshot); err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	originalEdges := artifactEdges()
	// Exercise the schema rewrite in isolation from the operator's backup gate.
	if err := applyMigration(ctx, db, storageCompressionMigration); err != nil {
		t.Fatal(err)
	}
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	if got := artifactEdges(); got != originalEdges {
		t.Fatalf("migration changed artifact ownership edges: %s -> %s", originalEdges, got)
	}
	compressed, err := compressRows(ctx, db, compressionTables[1])
	if err != nil || compressed.Rewritten != 1 {
		t.Fatalf("manifest rewrite = %+v, %v", compressed, err)
	}
	var edge int64
	if got := artifactEdges(); got != originalEdges {
		t.Fatalf("encoding-only update changed artifact ownership edges: %s -> %s", originalEdges, got)
	}
	for _, tc := range []struct {
		name, mode, manifestType string
		packed                   bool
	}{
		{"default", "", "text", false},
		{"off", "off", "text", false},
		{"read-only", "read-only", "text", false},
		{"on", "on", "blob", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ANX_STORAGE_COMPRESSION", tc.mode)
			if _, err := db.ExecContext(ctx, insert, tc.name, manifest); err != nil {
				t.Fatal(err)
			}
			var kind, decoded string
			q := `SELECT typeof(content_refs_json),` + resourceaccess.ManifestSQL("content_refs_json") + ` FROM artifacts WHERE id=?`
			if err := db.QueryRowContext(ctx, q, tc.name).Scan(&kind, &decoded); err != nil || kind != tc.manifestType || decoded != string(manifest) {
				t.Fatalf("manifest %s decoded %d bytes: %v", kind, len(decoded), err)
			}
			if err := db.QueryRowContext(ctx, edgeQuery, tc.name).Scan(&edge); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, q, "legacy").Scan(&kind, &decoded); err != nil || kind != "blob" || decoded != string(manifest) {
				t.Fatalf("backfilled manifest unreadable in %s mode: %v", tc.name, err)
			}
			body := strings.Repeat("long atom payload ", 100) + tc.name
			if _, err := db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('artifact',?,?)`, tc.name, body); err != nil {
				t.Fatal(err)
			}
			var stored []byte
			atom := `SELECT typeof(body),body,` + resourceaccess.AtomBodySQL("body", "atom_key") + ` FROM resource_access_atom_bodies WHERE atom_key=unhex(?)`
			if err := db.QueryRowContext(ctx, atom, resourceaccess.AtomKey(body)).Scan(&kind, &stored, &decoded); err != nil || storagecodec.IsPackedRow(stored, kind) != tc.packed || decoded != body {
				t.Fatalf("atom packed = %t, decoded %d bytes, %v", storagecodec.IsPackedRow(stored, kind), len(decoded), err)
			}
		})
	}
}

func TestStorageCompressionBlobCompletionTracksRoot(t *testing.T) {
	requireStorageCompressionPhase2(t)
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	ctx := context.Background()
	db, _ := compressionFixture(t)
	defer db.Close()
	for _, class := range []string{"artifacts", "resource_access_atom_bodies", "local_blobs"} {
		if _, err := db.ExecContext(ctx, `INSERT INTO storage_compression_state(class,done,visited) VALUES(?,1,10)`, class); err != nil {
			t.Fatal(err)
		}
	}
	runPass := func(root string) {
		t.Helper()
		job, err := newCompressionJob(ctx, db, root, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		defer job.close()
		if done, err := job.step(ctx); err != nil || !done {
			t.Fatalf("blob pass finished = %t, %v", done, err)
		}
	}
	root := t.TempDir()
	missing := filepath.Join(root, "missing")
	runPass(missing)
	var savedRoot []byte
	var done bool
	var visited int
	progressQuery := `SELECT cursor,done,visited FROM storage_compression_state WHERE class=?`
	if err := db.QueryRowContext(ctx, progressQuery, blobCompressionClass).Scan(&savedRoot, &done, &visited); err != nil ||
		string(savedRoot) != missing || !done || visited != 0 {
		t.Fatalf("missing root progress: root=%q done=%t visited=%d, %v", savedRoot, done, visited, err)
	}
	writeRaw := func(data []byte) string {
		t.Helper()
		path := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256(data)))
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	first := writeRaw(bytes.Repeat([]byte("legacy raw blob"), 100))
	runPass(root)
	if got, err := os.ReadFile(first); err != nil || !bytes.HasPrefix(got, []byte(storagecodec.BlobMagic)) {
		t.Fatalf("new root's blob was not packed: %d bytes, %v", len(got), err)
	}
	if err := db.QueryRowContext(ctx, progressQuery, blobCompressionClass).Scan(&savedRoot, &done, &visited); err != nil ||
		string(savedRoot) != root || !done || visited != 1 {
		t.Fatalf("new root progress: root=%q done=%t visited=%d, %v", savedRoot, done, visited, err)
	}
	data := bytes.Repeat([]byte("new raw blob after completion"), 100)
	path := writeRaw(data)
	runPass(root)
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("completed blob pass rewrote a new raw blob: %d bytes, %v", len(got), err)
	}
}

func TestStorageCompressionBlobBudgetCountsUnchangedFiles(t *testing.T) {
	requireStorageCompressionPhase2(t)
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	ctx := context.Background()
	db, _ := compressionFixture(t)
	defer db.Close()
	root := t.TempDir()
	data := bytes.Repeat([]byte("x"), compressionByteLimit)
	for _, digit := range []string{"1", "2"} {
		if err := os.WriteFile(filepath.Join(root, strings.Repeat(digit, 64)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scan := &blobScan{root: root}
	defer scan.close()
	p, skipped, err := scan.tick(ctx, db)
	if err != nil || p.Visited != 1 || skipped != 1 || p.Rewritten != 0 {
		t.Fatalf("tick with hash mismatches = %+v, skipped %d, %v", p, skipped, err)
	}
}

func TestStorageCompressionMigrationRejectsUnrewrittenReaders(t *testing.T) {
	requireStorageCompressionPhase2(t)
	for _, tc := range []struct{ name, query string }{
		{"raw_manifest", `CREATE VIEW raw_manifest AS SELECT json_valid( a."CONTENT_REFS_JSON" ) FROM artifacts a`},
		{"raw_atom", `CREATE VIEW raw_atom AS SELECT a.atom_key, a.[BODY] FROM "resource_access_atom_bodies" a`},
		{"raw_atom_all", `CREATE VIEW raw_atom_all AS SELECT a.* FROM resource_access_atom_bodies a`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := mainHistoryDatabase(t, t.TempDir(), accessRequestsMigration.Version)
			defer db.Close()
			if _, err := db.ExecContext(ctx, tc.query); err != nil {
				t.Fatal(err)
			}
			err := applyMigration(ctx, db, storageCompressionMigration)
			if err == nil || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("migration accepted a raw reader or missed its name: %v", err)
			}
			var recorded bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=?)`, compressionVersion).Scan(&recorded); err != nil || recorded {
				t.Fatalf("unsafe migration recorded: %t, %v", recorded, err)
			}
		})
	}
}

func TestOfflineStorageCompressionRequiresAndRecordsMigrations(t *testing.T) {
	requireStorageCompressionPhase2(t)
	for _, version := range []int{admissionLedger1Version, accessRequestsMigration.Version} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			db := mainHistoryDatabase(t, root, version)
			defer db.Close()
			progress, err := StorageCompressionStatus(ctx, db)
			if err != nil || len(progress) != 0 {
				t.Fatalf("status before migration 168 = %v, %v", progress, err)
			}
			err = configureOfflineCompression(ctx, db)
			if version < accessRequestsMigration.Version {
				if err == nil {
					t.Fatal("offline compression accepted an older migration ledger")
				}
				return
			}
			if !errors.Is(err, errPre168RecoveryUnpinned) {
				t.Fatalf("offline compression accepted a missing recovery pin: %v", err)
			}
			scopeMust(t, db.Close())
			testPrivateAccessWorkspaceBackup(t, root, privateAccessRecoveryPointPath(root), false)
			scopeMust(t, RunPrivateAccessPreDrop(ctx, root, "pin-recovery", "", DefaultPrivateAccessBackupMaxAge))
			db, err = sql.Open("sqlite", sqliteDSN(NewLayout(root).DatabasePath))
			scopeMust(t, err)
			defer db.Close()
			scopeMust(t, configureOfflineCompression(ctx, db))
			var recorded bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=?)`, compressionVersion).Scan(&recorded); err != nil || !recorded {
				t.Fatalf("offline compression did not record migration: %t, %v", recorded, err)
			}
		})
	}
}

func TestStorageCompressionQuarantinesBadRows(t *testing.T) {
	requireStorageCompressionPhase2(t)
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	ctx := context.Background()
	db, _ := compressionFixture(t)
	defer db.Close()
	body := strings.Repeat("valid compressible payload ", 100)
	badKey := bytes.Repeat([]byte{0}, sha256.Size)
	badBody := []byte(storagecodec.RowMagic + "broken frame")
	atomKey := resourceaccess.AtomKey(body)
	if _, err := db.Exec(`INSERT INTO resource_access_atom_bodies VALUES(?,?),(unhex(?),?)`, badKey, badBody, atomKey, body); err != nil {
		t.Fatal(err)
	}
	first, err := compressRows(ctx, db, compressionTables[0])
	if err != nil || first.Visited != 1 || first.Rewritten != 0 {
		t.Fatalf("quarantine batch = %+v, %v", first, err)
	}
	second, err := compressRows(ctx, db, compressionTables[0])
	if err != nil || second.Rewritten != 1 || !second.Done {
		t.Fatalf("batch after quarantine = %+v, %v", second, err)
	}
	var got []byte
	if err := db.QueryRow(`SELECT body FROM resource_access_atom_bodies WHERE atom_key=?`, badKey).Scan(&got); err != nil || !bytes.Equal(got, badBody) {
		t.Fatalf("bad row changed during quarantine: %x, %v", got, err)
	}
}

func TestStorageCompressionQuarantinesPostWriteMismatch(t *testing.T) {
	requireStorageCompressionPhase2(t)
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	ctx := context.Background()
	db, _ := compressionFixture(t)
	defer db.Close()
	db.SetMaxOpenConns(1)
	manifest := fmt.Sprintf(`["%s"]`, strings.Repeat("compressible manifest ", 100))
	if _, err := db.Exec(`INSERT INTO artifacts VALUES('a',?),('b',?),('c',?)`, manifest, manifest, manifest); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER break_compressed_row AFTER UPDATE ON artifacts WHEN NEW.id='b'
		BEGIN UPDATE artifacts SET content_refs_json='[]' WHERE id=NEW.id; END`); err != nil {
		t.Fatal(err)
	}
	first, err := compressRows(ctx, db, compressionTables[1])
	if err != nil || first.Visited != 2 || first.Rewritten != 1 || first.Done {
		t.Fatalf("quarantine batch = %+v, %v", first, err)
	}
	var got string
	if err := db.QueryRow(`SELECT content_refs_json FROM artifacts WHERE id='b'`).Scan(&got); err != nil || got != manifest {
		t.Fatalf("failed rewrite was not rolled back: %d bytes, %v", len(got), err)
	}
	second, err := compressRows(ctx, db, compressionTables[1])
	if err != nil || second.Visited != 1 || second.Rewritten != 1 || !second.Done {
		t.Fatalf("batch after quarantine = %+v, %v", second, err)
	}
}
