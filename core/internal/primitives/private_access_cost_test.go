package primitives

import (
	"context"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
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
		privateAccessExec(t, ws, "DELETE FROM ra_private_closure; DELETE FROM ra_private_change_log; DELETE FROM ra_private_pending_scan")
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

func TestPrivateAccessPendingWorkIndependentOfClosureAndFanIn(t *testing.T) {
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
	privateAccessExec(t, ws, `
UPDATE ra_private_control SET mode='on';
INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES
('public','public','now','owner','{}'),
('private','private','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO derived_topic_views(thread_id,generated_at,data_json) VALUES('public','now','{}');
INSERT INTO events(id,thread_id,type,ts,actor_id) VALUES('public-child','public','custom','2026-01-01T00:00:00Z','owner');
INSERT INTO resource_access_admission_owners(ledger,kind,id,unconditional,owner,roots)
VALUES (2,'event','dirty',0,'owner',1),(2,'event','proven',0,'owner',1);
DELETE FROM ra_private_change_log WHERE id<>'dirty'`)

	query := "WITH " + privateAccessDeniedCTEs(AccessScope{ActorID: "owner"}, "_anx_denied(kind,id) AS (SELECT '', '' WHERE 0)") +
		" SELECT (SELECT group_concat(id) FROM _anx_denied), " + privateAccessVisible(AccessScope{ActorID: "owner"}, "'event'", "'proven'")
	measure := func() uint64 {
		t.Helper()
		capture.Start()
		var denied string
		var visible bool
		err := db.QueryRowContext(ctx, query).Scan(&denied, &visible)
		capture.Stop()
		if err != nil || denied != "dirty" || !visible || capture.WorkError() != nil {
			t.Fatalf("denied=%q visible=%t query=%v capture=%v", denied, visible, err, capture.WorkError())
		}
		return capture.Work().VMSteps
	}
	// A reader with a large foreign denial set can still read an unrelated
	// projection through the ordinary, non-candidate scoped SQL wrapper.
	reader := WithAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "unrelated"})
	projection := func() uint64 {
		t.Helper()
		capture.Start()
		var count int
		err := resourceaccess.NewDB(db).QueryRowContext(reader, `SELECT count(*) FROM derived_topic_views WHERE thread_id='public'`).Scan(&count)
		capture.Stop()
		if err != nil || count != 1 || capture.WorkError() != nil {
			t.Fatalf("projection count=%d query=%v capture=%v", count, err, capture.WorkError())
		}
		return capture.Work().VMSteps
	}
	small := measure()
	smallProjection := projection()
	privateAccessExec(t, ws, `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<50000)
INSERT INTO resource_access_admission_owners(ledger,kind,id,unconditional,owner,roots)
SELECT 2,'event',printf('%06d',i),0,'owner',1 FROM n;
UPDATE ra_private_change_log SET stage=3 WHERE id<>'dirty';
WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<129)
INSERT INTO resource_access_admission_graph SELECT 'event','proven',0,'thread','parent-'||i,1 FROM n`)
	large := measure()
	t.Logf("pending: closure=2: %d VM steps; closure=50002 and 129 parents: %d VM steps", small, large)
	if large > small+5 {
		t.Fatalf("pending proof grew with the closure or graph fan-in: %d -> %d VM steps", small, large)
	}
	largeProjection := projection()
	t.Logf("foreign denial set projection: %d -> %d VM steps", smallProjection, largeProjection)
	if largeProjection > smallProjection+5 {
		t.Fatalf("projection cost grew with unrelated denied rows: %d -> %d VM steps", smallProjection, largeProjection)
	}
}
