package storage

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrivateAccessRetirementFenceRejectsPreviousScopeOpener(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	tx, err := ws.DB().BeginTx(ctx, nil)
	scopeMust(t, err)
	defer tx.Rollback()
	// Isolate the marker from the ordinary post-Release A migrations.
	_, err = tx.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version IN (167,168)`)
	scopeMust(t, err)
	scopeMust(t, installPrivateAccessRetirementFence(ctx, tx))
	scopeMust(t, tx.Commit())
	var raw string
	scopeMust(t, ws.DB().QueryRow(`SELECT json_group_array(version) FROM scope_schema_migrations`).Scan(&raw))
	var versions []int
	scopeMust(t, json.Unmarshal([]byte(raw), &versions))
	applied := make(map[int]bool, len(versions))
	for _, version := range versions {
		applied[version] = true
	}
	// The Release A scope opener checks its exact migration registry before
	// verifying or applying migrations, without this manually set entry.
	err = validateScopeMigrationVersions(applied, 0)
	if err == nil || !strings.Contains(err.Error(), "unsupported scope migration version 170") {
		t.Fatalf("pre-retirement scope opener accepted the workspace: %v", err)
	}
	if err := applyAuthorityMigrations(ctx, ws.DB()); err == nil || !strings.Contains(err.Error(), "journal missing") {
		t.Fatalf("workspace without a retirement journal could open: %v", err)
	}
	var kept int
	scopeMust(t, ws.DB().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name='resource_access_admission_owners'`).Scan(&kept))
	if kept != 1 {
		t.Fatal("the retirement fence did not precede table removal")
	}
	if binary := os.Getenv("ANX_PRIVATE_ACCESS_RELEASE_A_BINARY"); binary != "" {
		root := ws.Layout().RootDir
		schema, err := filepath.Abs("../../../contracts/anx-schema.yaml")
		scopeMust(t, err)
		scopeMust(t, ws.Close())
		before, err := privateAccessFileDigest(ctx, NewLayout(root).DatabasePath)
		scopeMust(t, err)
		bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(bounded, binary, "--workspace-root", root, "--schema-path", schema, "--host", "127.0.0.1", "--port", "0")
		output, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "unsupported scope migration version 170") {
			t.Fatalf("Release A binary did not refuse the retirement marker: %v %s", err, output)
		}
		after, err := privateAccessFileDigest(ctx, NewLayout(root).DatabasePath)
		scopeMust(t, err)
		if before != after {
			t.Fatal("Release A binary changed the fenced database")
		}
	}
}

func TestPrivateAccessRetirementRefusesMigration150Fence(t *testing.T) {
	for _, name := range []string{"unfenced", "fenced"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			ws := scopeFixture(t)
			if name == "fenced" {
				scopeMust(t, ws.InstallScopeFormatFence(ctx))
			}
			tx, err := ws.DB().BeginTx(ctx, nil)
			scopeMust(t, err)
			savedLedger := "schema_migrations"
			if name == "fenced" {
				savedLedger = "scope_schema_migrations"
			}
			scopeMust(t, installRetirementFence(ctx, tx))
			scopeMust(t, tx.Commit())
			root := ws.Layout().RootDir
			scopeMust(t, ws.Close())
			if _, err := RunPrivateAccessDrop(ctx, root, "", DefaultPrivateAccessBackupMaxAge); err == nil || !strings.Contains(err.Error(), "migration 150 is incomplete") {
				t.Fatalf("expected explicit temporary-fence refusal: %v", err)
			}
			db, err := openPrivateAccessDropPlanDB(root)
			scopeMust(t, err)
			defer db.Close()
			var marker string
			var hasNewVersion bool
			scopeMust(t, db.QueryRow(`SELECT ledger_digest FROM scope_format_state WHERE singleton=1`).Scan(&marker))
			scopeMust(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM `+savedLedger+` WHERE version=?)`, privateAccessRetirementVersion).Scan(&hasNewVersion))
			if marker != retirementFenceDigest || hasNewVersion {
				t.Fatalf("retirement changed the migration-150 fence: marker=%q, new version=%t", marker, hasNewVersion)
			}
		})
	}
}
