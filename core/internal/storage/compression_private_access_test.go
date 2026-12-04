package storage

import (
	"context"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
)

func TestStorageCompressionUpgradesReleaseAHistoryTriggers(t *testing.T) {
	ctx := context.Background()
	db := mainHistoryDatabase(t, t.TempDir(), accessRequestsMigration.Version)
	defer db.Close()
	if err := initializePrivateAccessIndex(ctx, db); err != nil {
		t.Fatal(err)
	}
	const name = "ra_private_history_card_prune"
	var program string
	if err := db.QueryRowContext(ctx, "SELECT sql FROM sqlite_schema WHERE name=?", name).Scan(&program); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"OLD.content_refs_json", "NEW.content_refs_json"} {
		program = strings.ReplaceAll(program, resourceaccess.ManifestSQL(column), column)
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER "+name+";"+program); err != nil {
		t.Fatal(err)
	}
	if err := applyMigration(ctx, db, storageCompressionMigration); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT sql FROM sqlite_schema WHERE name=?", name).Scan(&program); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(program, resourceaccess.ManifestSQL("OLD.content_refs_json")) {
		t.Fatal("Release A history trigger still reads the raw manifest")
	}
}
