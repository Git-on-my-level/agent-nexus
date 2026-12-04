package main

import (
	"context"
	"reflect"
	"testing"

	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/server"
	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestPrivateAccessDeliveryUsesWorkspaceReaderWithoutLegacyCatalog(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := ws.DB().ExecContext(ctx, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private-thread','private-thread','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO events(id,handle,type,ts,actor_id,thread_id,payload_json) VALUES
('protected','protected','custom','2026-01-01T00:00:00Z','owner','private-thread','{}'),
('open','open','custom','2026-01-01T00:00:00Z','owner',NULL,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	drain := func(batch func(context.Context) (bool, error)) {
		t.Helper()
		for range 1000 {
			done, err := batch(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				return
			}
		}
		t.Fatal("private access fixture did not settle")
	}
	drain(ws.MaintainPrivateAccessProvenanceBatch)
	drain(ws.MaintainPrivateAccessBatch)
	privateaccessfixture.Prepare(t, ws)
	drain(ws.MaintainPrivateAccessBatch)
	canRead := server.NewEscalationReadCheck(primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir))
	check := func() map[[2]string]bool {
		decisions := make(map[[2]string]bool)
		for _, actor := range []string{"", "owner", "stranger"} {
			for _, event := range []string{"protected", "open", "missing"} {
				decisions[[2]string{actor, event}] = canRead(ctx, actor, event)
			}
		}
		return decisions
	}
	want := check()
	if !want[[2]string{"owner", "protected"}] || want[[2]string{"stranger", "protected"}] || !want[[2]string{"stranger", "open"}] {
		t.Fatalf("invalid released delivery fixture: %v", want)
	}
	if _, err := ws.DB().ExecContext(ctx, `UPDATE ra_private_control SET mode='on' WHERE singleton=1`); err != nil {
		t.Fatal(err)
	}
	privateaccessfixture.DropLegacy(ctx, t, ws)
	if got := check(); !reflect.DeepEqual(got, want) {
		t.Fatalf("delivery authorization after catalog removal: independent=%v released=%v", got, want)
	}
}
