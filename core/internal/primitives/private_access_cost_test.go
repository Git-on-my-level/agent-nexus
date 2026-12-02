package primitives

import (
	"context"
	"testing"

	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/perfguard"
)

func TestPrivateAccessDenialWorkIndependentOfClosureSize(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	db, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	privateAccessExec(t, ws, "UPDATE ra_private_control SET mode='on'")

	// The reader owns none of the restricted data in their PM self-scope.
	// Conditional labels are all allowed in that scope. Also exercise the
	// ordinary owner's lower and upper range misses.
	for _, scope := range []AccessScope{{ActorID: "owner"}, {ActorID: "reader", PMActorID: "reader"}} {
		query := "WITH " + privateAccessDeniedCTEs(scope, "_anx_denied(kind,id) AS (SELECT '', '' WHERE 0)") +
			" SELECT count(*) FROM _anx_denied"
		measure := func() uint64 {
			t.Helper()
			capture.Start()
			var count int
			err := db.QueryRowContext(ctx, query).Scan(&count)
			capture.Stop()
			if err != nil || count != 0 || capture.WorkError() != nil {
				t.Fatalf("denials=%d query=%v capture=%v", count, err, capture.WorkError())
			}
			return capture.Work().VMSteps
		}
		privateAccessExec(t, ws, "DELETE FROM ra_private_closure")
		small := measure()
		privateAccessExec(t, ws, `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<50000)
INSERT INTO ra_private_closure SELECT 'event',printf('%06d',i),0,'owner' FROM n`)
		privateAccessExec(t, ws, "DELETE FROM ra_private_pending_scan")
		large := measure()
		t.Logf("actor=%s closure=0: %d VM steps; closure=50000: %d VM steps", scope.ActorID, small, large)
		if large > small+5 {
			t.Fatalf("empty denial cost grew with the closure: %d -> %d VM steps", small, large)
		}
	}
}
