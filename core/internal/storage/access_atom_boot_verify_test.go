package storage

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

// Boot verification of a recorded migration 156 reads only the schema. A
// dangling sentinel (a row-level defect the boot check cannot see) must not
// block startup, while the explicit audit still finds it.
func TestMigration156BootVerifyIsSchemaOnlyAndAuditFindsRowDefects(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	ws, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	db := ws.DB()
	// Populate the edge relation the old verifier rescanned on every boot.
	if _, err = db.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<20000)
		INSERT INTO resource_access_edges(source_kind,source_id,target_ref) SELECT 'event','boot-'||i,'thread:t'||(i%50) FROM n`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('event','long',?)`, strings.Repeat("long prose atom ", 40)); err != nil {
		t.Fatal(err)
	}
	if err = AuditRecordedMigrations(ctx, db); err != nil {
		t.Fatalf("clean workspace audit: %v", err)
	}
	verify := func() time.Duration {
		t.Helper()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		start := time.Now()
		if err := verifyExternalizedAccessAtomSchema(ctx, tx); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	if elapsed := verify(); elapsed > 250*time.Millisecond {
		t.Fatalf("schema-only verify took %s on a populated workspace", elapsed)
	}
	// A sentinel without its body bypasses every trigger (not long, already
	// external): only a row scan can see it.
	dangling := resourceaccess.AtomBodyPrefix + strings.Repeat("ab", 32)
	if _, err = db.ExecContext(ctx, `INSERT INTO resource_access_edges(source_kind,source_id,target_ref,ref_external) VALUES('event','dangling',?,1)`, dangling); err != nil {
		t.Fatal(err)
	}
	if err = AuditRecordedMigrations(ctx, db); err == nil || !strings.Contains(err.Error(), "external body") {
		t.Fatalf("audit missed a dangling sentinel: %v", err)
	}
	if err = ws.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatalf("boot rescanned row-level invariants: %v", err)
	}
	defer reopened.Close()
	// The structural guarantee is still enforced at boot.
	if _, err = reopened.DB().ExecContext(ctx, `DROP TRIGGER access_atom_body_gc_update`); err != nil {
		t.Fatal(err)
	}
	tx, err := reopened.DB().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = verifyExternalizedAccessAtomSchema(ctx, tx); err == nil {
		t.Fatal("missing 156 trigger passed boot verification")
	}
}
