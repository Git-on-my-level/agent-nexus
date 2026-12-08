package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-core/internal/storagecodec"
)

func TestPhase1WorkspaceSchemaMatchesV01386(t *testing.T) {
	if storagecodec.StorageCompressionPhase2 {
		t.Skip("phase 1 schema compatibility with v0.13.86")
	}
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	ctx := context.Background()
	root := t.TempDir()
	w, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var version, mode, compression164 int
	if err := w.DB().QueryRowContext(ctx, "SELECT max(version) FROM schema_migrations").Scan(&version); err != nil || version != inboxHandleVersion {
		t.Fatalf("migration version = %d, %v", version, err)
	}
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations WHERE version=164").Scan(&compression164); err != nil || compression164 != 0 {
		t.Fatalf("phase 2 migration 164 applied = %d, %v", compression164, err)
	}
	if err := w.DB().QueryRowContext(ctx, "PRAGMA auto_vacuum").Scan(&mode); err != nil || mode != 2 {
		t.Fatalf("auto_vacuum = %d, %v", mode, err)
	}

	// Compare the full Phase 1 schema for both release orders, omitting
	// physical root pages. Migration 170 adds the card-update manifest.
	var manifestApplied bool
	if err := w.DB().QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=170)").Scan(&manifestApplied); err != nil {
		t.Fatal(err)
	}
	fixture := "testdata/workspace_schema_v171.sha256"
	if manifestApplied {
		fixture = "testdata/workspace_schema_v171_with_v170.sha256"
	}
	want, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := w.DB().QueryContext(ctx, "SELECT type,name,tbl_name,sql FROM sqlite_schema WHERE sql IS NOT NULL ORDER BY type,name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	for rows.Next() {
		var entry [4]string
		if err := rows.Scan(&entry[0], &entry[1], &entry[2], &entry[3]); err != nil {
			t.Fatal(err)
		}
		if err := enc.Encode(entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", hash.Sum(nil)); got != strings.TrimSpace(string(want)) {
		t.Fatalf("sqlite_schema SQL SHA-256 = %s, want %s", got, want)
	}
	w.RunStorageCompression(ctx, w.Layout().ArtifactContentDir)
	if progress, err := ReadStorageCompressionStatus(ctx, root); err != nil || len(progress) != 0 {
		t.Fatalf("compression status = %+v, %v", progress, err)
	}
}

func TestPhase1OfflineCompressionRefusesBeforeWriting(t *testing.T) {
	if storagecodec.StorageCompressionPhase2 {
		t.Skip("phase 1 offline write guard")
	}
	root := t.TempDir()
	path := NewLayout(root).DatabasePath
	original := []byte("the offline command must leave this file intact")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"on", "off", "read-only", ""} {
		t.Setenv("ANX_STORAGE_COMPRESSION", mode)
		result, err := CompressStorageOffline(context.Background(), root, "", true)
		if mode == "on" && (err == nil || !strings.Contains(err.Error(), "packing ships in phase 2")) {
			t.Fatalf("offline packing with mode %q returned %v", mode, err)
		}
		if mode != "on" && (err != nil || result.Mode == storagecodec.On) {
			t.Fatalf("offline no-op with mode %q returned %+v, %v", mode, result, err)
		}
	}
	files, err := filepath.Glob(filepath.Join(root, "*"))
	if err != nil || len(files) != 1 || files[0] != path {
		t.Fatalf("workspace contents = %v, %v", files, err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("workspace database changed: %q, %v", got, err)
	}
}
