package primitives

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testsql"
)

func TestPrivateAccessOffUsesReleasedCandidateWalk(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private-id','private project','now','owner','{"pm_actor_id":"owner"}')`)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	db, counter := testsql.Open("file:" + ws.Layout().DatabasePath)
	defer db.Close()
	store := NewTestStore(db, ws.Layout().ArtifactContentDir)
	for _, tc := range []struct {
		name, actor string
		value       any
		denied      bool
	}{
		{"exact", "reader", "thread:private-id", true},
		{"prose", "reader", map[string]any{"note": "Read **thread:private project** today"}, true},
		{"near miss", "reader", "Read **thread:private project-X** today", false},
		{"owner", "owner", "thread:private-id", false},
		{"public", "reader", "thread:unrelated", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := AccessScope{ActorID: tc.actor}
			run := func(ctx context.Context) []testsql.ReadQuery {
				t.Helper()
				counter.Reset()
				err := store.CheckResourceValues(WithRequestAccessScope(ctx, scope), tc.value)
				if tc.denied && !errors.Is(err, ErrNotFound) || !tc.denied && err != nil {
					t.Fatalf("check value denied=%t: %v", tc.denied, err)
				}
				var walk []testsql.ReadQuery
				for _, read := range counter.Reads() {
					if read.SQL != "SELECT mode FROM main.ra_private_control WHERE singleton=1" {
						walk = append(walk, read)
					}
				}
				return walk
			}
			want := run(ctx)
			got := run(WithPrivateAccessIndex(ctx))
			if len(want) == 0 || !reflect.DeepEqual(got, want) {
				t.Fatalf("off issued %d walk statements, legacy issued %d; expected the same SQL and bindings", len(got), len(want))
			}
		})
	}
}
