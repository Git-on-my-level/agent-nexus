package primitives

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/resourceaccess"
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
					// The reader proof (formerly a bare mode read) is not a walk.
					if read.SQL != "SELECT mode FROM main.ra_private_control WHERE singleton=1" && read.SQL != resourceaccess.PrivateReadProofSQL {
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

func TestPrivateAccessScopedRowsPrepareOneLegacyPredicate(t *testing.T) {
	ctx := WithAccessScope(WithPrivateAccessIndex(context.Background()), AccessScope{ActorID: "reader"})
	query := scopeRead(ctx, "SELECT id FROM events WHERE id=?")
	if count := strings.Count(query, "FROM _anx_denied WHERE kind='event' AND id=_row.id"); count != 1 {
		t.Fatalf("single event shadow prepares %d copies of its legacy predicate", count)
	}
	if strings.Contains(query, "unseeded AS MATERIALIZED") {
		t.Fatal("event shadow also prepares the workspace-wide pending denial relation")
	}
}

func TestPrivateAccessPooledReadUsesModeFromResultSnapshot(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `INSERT INTO events(id,handle,type,ts,actor_id)
VALUES('mode-race','before-switch','custom','2026-01-01T00:00:00Z','owner')`)
	privateAccessDrain(t, ws)

	reader := WithAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "reader"})
	policy, _ := resourceaccess.PolicyFrom(reader)
	released := policy.PrivateAccessRead
	var selected bool
	var switchErr error
	policy.PrivateAccessRead = func(c context.Context, query string, proof resourceaccess.PrivateReadProof) string {
		selected = proof.Mode == "off"
		switchCtx, cancel := context.WithTimeout(c, 5*time.Second)
		defer cancel()
		// The connector has read the mode but has yet to execute the SELECT.
		// The other connection can commit both a content change and the cutover.
		_, switchErr = ws.DB().ExecContext(switchCtx, `
UPDATE events SET handle='after-switch' WHERE id='mode-race';
INSERT INTO ra_private_closure VALUES('event','mode-race',0,'owner');
UPDATE ra_private_control SET mode='on' WHERE singleton=1`)
		return released(c, query, proof)
	}
	db := resourceaccess.NewDB(ws.DB())
	const query = `SELECT handle FROM events WHERE id='mode-race'`
	var handle string
	err = db.QueryRowContext(resourceaccess.WithPolicy(reader, policy), query).Scan(&handle)
	if err != nil || !selected || switchErr != nil || handle != "before-switch" {
		t.Fatalf("read across cutover: selected=%t handle=%q read=%v switch=%v", selected, handle, err, switchErr)
	}
	if err := db.QueryRowContext(reader, query).Scan(&handle); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("fresh read after cutover must follow the private mode: %v", err)
	}
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='off' WHERE singleton=1`)
	if err := db.QueryRowContext(reader, query).Scan(&handle); err != nil || handle != "after-switch" {
		t.Fatalf("fresh read after rollback: handle=%q: %v", handle, err)
	}
}
