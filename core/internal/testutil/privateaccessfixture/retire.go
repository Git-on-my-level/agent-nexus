package privateaccessfixture

import (
	"context"
	"strings"
	"testing"

	"agent-nexus-core/internal/storage"
)

// DropLegacy removes the production plan's complete catalog inventory on a
// disposable test workspace. It leaves the retirement journal untouched so
// a single consumer can run against the fixture while serving stays gated.
func DropLegacy(ctx context.Context, t testing.TB, ws *storage.Workspace) {
	t.Helper()
	plan, err := storage.PlanPrivateAccessDrop(ctx, ws.Layout().RootDir, "", storage.DefaultPrivateAccessBackupMaxAge)
	if err != nil {
		t.Fatal(err)
	}
	if plan.RecoveryPoint == nil {
		t.Fatalf("fixture recovery point failed verification: %v", plan.BlockedBy)
	}
	if len(plan.LegacyObjects) == 0 {
		t.Fatal("fixture starts with an empty legacy catalog")
	}
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, kind := range []string{"trigger", "view", "index", "table"} {
		for _, object := range plan.LegacyObjects {
			if object.Type != kind {
				continue
			}
			name := `"` + strings.ReplaceAll(object.Name, `"`, `""`) + `"`
			if _, err := tx.ExecContext(ctx, "DROP "+kind+" IF EXISTS "+name); err != nil {
				t.Fatalf("remove fixture %s %s: %v", kind, object.Name, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	plan, err = storage.PlanPrivateAccessDrop(ctx, ws.Layout().RootDir, "", storage.DefaultPrivateAccessBackupMaxAge)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.LegacyObjects) != 0 {
		t.Fatalf("fixture still has legacy objects: %v", plan.LegacyObjects)
	}
}
