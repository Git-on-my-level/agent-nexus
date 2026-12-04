package primitives

import (
	"context"
	"strings"
	"testing"

	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestPrivateAccessPurgeProofNeedsPreviouslyUnreachedEdges(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES
('purged-public','purged-public','now','owner','{}'),
('private-root','private-root','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO events(id,handle,type,ts,actor_id,payload_json) VALUES
('dependent','dependent','custom','2026-01-01T00:00:00Z','owner',
'{"refs":["thread:purged-public","thread:private-root"]}');`)
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	var protected, publicEdge bool
	if err := ws.DB().QueryRowContext(ctx, `SELECT
EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='event' AND id='dependent' AND owner='owner'),
EXISTS(SELECT 1 FROM ra_private_matches WHERE target_kind='thread' AND target_id='purged-public'
AND source_kind='event' AND source_id='dependent')`).Scan(&protected, &publicEdge); err != nil {
		t.Fatal(err)
	}
	if !protected || publicEdge {
		t.Fatalf("fixture requires an independently protected source and an unreached target: protected=%t edge=%t", protected, publicEdge)
	}
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := preservePurgedAccess(ctx, tx, "thread", "purged-public"); err != nil {
		t.Fatal(err)
	}
	var retained bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resource_access_tombstones
WHERE kind='event' AND id='dependent' AND owner='owner')`).Scan(&retained); err != nil || !retained {
		t.Fatalf("released purge proof missed its protected descendant: retained=%t err=%v", retained, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	privateaccessfixture.DropLegacy(ctx, t, ws)
	retired, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer retired.Rollback()
	if err := preservePurgedAccess(ctx, retired, "thread", "purged-public"); err == nil ||
		!strings.Contains(err.Error(), "resource_access_") {
		t.Fatalf("purge accepted an incomplete descendant proof: %v", err)
	}
}
