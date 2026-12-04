package primitives

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestCanonicalEventAliasesWithoutLegacyCatalog(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO events(id,handle,type,ts,actor_id,thread_id,payload_json,archived_at) VALUES
('public-event','public-canonical','custom','2026-01-01T00:00:00Z','owner',NULL,'{}','2026-02-01T00:00:00Z'),
('private-event','private-canonical','custom','2026-01-01T00:00:00Z','owner','private','{}',NULL);
INSERT INTO resource_handle_aliases(id,resource_type,alias_handle,resource_id,canonical_handle,created_at) VALUES
('public-alias-row','event','old-public','public-event','public-canonical','now'),
('private-alias-row','event','old-private','private-event','private-canonical','now');`)
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	type decision struct {
		ref    ResolvedResourceRef
		hidden bool
		active bool
	}
	read := func(base context.Context) map[[2]string]decision {
		t.Helper()
		decisions := map[[2]string]decision{}
		for _, actor := range []string{"", "owner", "stranger"} {
			scope := WithRequestAccessScope(base, AccessScope{ActorID: actor})
			for _, alias := range []string{"old-public", "old-private"} {
				ref, err := store.ResolveResourceRef(scope, ResourceRefInput{Type: "event", Ref: alias})
				hidden := errors.Is(err, ErrNotFound)
				if err != nil && !hidden {
					t.Fatal(err)
				}
				var active bool
				if err := store.db.QueryRowContext(scope, "SELECT "+referenceLifecycleSQL(scope, "?1", true), "event:"+alias).Scan(&active); err != nil {
					t.Fatal(err)
				}
				decisions[[2]string{actor, alias}] = decision{ref, hidden, active}
			}
		}
		return decisions
	}
	want := read(ctx)
	if owner := want[[2]string{"owner", "old-private"}]; owner.hidden || !owner.ref.FromAlias ||
		!want[[2]string{"stranger", "old-private"}].hidden || want[[2]string{"stranger", "old-public"}].active {
		t.Fatalf("invalid released alias fixtures: %v", want)
	}
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	privateaccessfixture.DropLegacy(ctx, t, ws)
	if got := read(WithPrivateAccessIndex(ctx)); !reflect.DeepEqual(got, want) {
		t.Fatalf("canonical event alias decisions after catalog removal: got %v, released %v", got, want)
	}
}
