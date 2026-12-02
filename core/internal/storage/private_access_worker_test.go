package storage

import (
	"context"
	"testing"
)

func TestPrivateAccessWorkerInterleavesAndYieldsToWriter(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.DB().Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<40)
INSERT INTO ra_private_closure SELECT 'event','event-'||i,0,'owner' FROM n;
INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('event','historical','thread:missing')`); err != nil {
		t.Fatal(err)
	}
	tx, err := ws.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var worker privateAccessWorker
	if _, err := worker.workSlice(ctx, ws); !compactMigrationRetryable(err) {
		t.Fatalf("maintenance should yield to an active writer: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if idle, err := worker.workSlice(ctx, ws); err != nil || idle {
			t.Fatalf("interleaved slice stopped early: idle=%t err=%v", idle, err)
		}
		var scanned, copied bool
		if err := ws.DB().QueryRow(`SELECT
EXISTS(SELECT 1 FROM ra_private_pending_scan WHERE batches_completed>0),
EXISTS(SELECT 1 FROM ra_private_provenance_atoms WHERE source_id='historical')`).Scan(&scanned, &copied); err != nil {
			t.Fatal(err)
		}
		if scanned && copied {
			return
		}
	}
	t.Fatal("provenance did not advance while the serving scan was pending")
}
