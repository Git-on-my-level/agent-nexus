package primitives

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestPrivateAccessSettledScopedRowsWithoutLegacy(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES
('protected','protected','now','owner','{"pm_actor_id":"owner"}'),
('open','open','now','owner','{}');
INSERT INTO events(id,handle,type,ts,actor_id,thread_id,payload_json) VALUES
('hidden','hidden','custom','2026-01-01T00:00:00Z','owner','protected','{}'),
('ordinary','ordinary','custom','2026-01-01T00:00:00Z','owner','open','{}');`)
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	read := func(c context.Context, pinned bool) []string {
		t.Helper()
		if pinned {
			var close func()
			var err error
			c, close, err = store.BeginOverviewRead(c)
			if err != nil {
				t.Fatal(err)
			}
			defer close()
		}
		rows, err := store.db.QueryContext(c, `SELECT id FROM events ORDER BY id LIMIT 2`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var result []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			result = append(result, id)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return result
	}
	wants := map[string][]string{}
	for _, actor := range []string{"owner", "stranger"} {
		wants[actor] = read(WithRequestAccessScope(ctx, AccessScope{ActorID: actor}), false)
	}
	if !reflect.DeepEqual(wants["owner"], []string{"hidden", "ordinary"}) ||
		!reflect.DeepEqual(wants["stranger"], []string{"ordinary"}) {
		t.Fatalf("invalid released fixture: %v", wants)
	}
	compare := func() {
		t.Helper()
		for actor, want := range wants {
			scope := AccessScope{ActorID: actor}
			for _, pinned := range []bool{false, true} {
				got := read(WithRequestAccessScope(WithPrivateAccessIndex(ctx), scope), pinned)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("actor=%s pinned=%t independent=%v released=%v", actor, pinned, got, want)
				}
			}
		}
	}
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	compare()
	privateAccessExec(t, ws, `INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2)`)
	compare()
	privateAccessDrain(t, ws)
	privateaccessfixture.DropLegacy(ctx, t, ws)
	compare()
	for actor, want := range wants {
		scope := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: actor})
		testRetiredResponseLoader(t, store, scope, want)
	}
}

func testRetiredResponseLoader(t *testing.T, store *Store, ctx context.Context, want []string) {
	t.Helper()
	ctx, close := withResponseMutationReads(ctx)
	defer close()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM events ORDER BY id LIMIT 2`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		got = append(got, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("response transaction returned %v; released reader returned %v", got, want)
	}
}

func TestPrivateAccessPendingDerivesTransitiveEventDenial(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES('root','root','now','owner','{}');
INSERT INTO events(id,handle,type,ts,actor_id,payload_json) VALUES
('first','first','custom','2026-01-01T00:00:00Z','owner','{"text":"Read **thread:root** and **event:second**"}'),
('second','second','custom','2026-01-01T00:00:00Z','owner','{"text":"Read **event:first**"}'),
('unrelated','unrelated','custom','2026-01-01T00:00:00Z','owner','{}');`)
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on';
UPDATE threads SET body_json='{"pm_actor_id":"owner"}' WHERE id='root';`)
	var pending, released, independent bool
	if err := ws.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_pending_scan),
EXISTS(SELECT 1 FROM resource_access_admission_owners WHERE ledger=2 AND kind='event' AND id='second'),
EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='event' AND id='second')`).Scan(&pending, &released, &independent); err != nil {
		t.Fatal(err)
	}
	if !pending || !released || independent {
		t.Fatalf("expected an unscanned transitive dependency: pending=%t released=%t independent=%t", pending, released, independent)
	}
	// The physical label is still absent. Prove the dependent through the
	// independent root and canonical event keys, without a legacy proof.
	derive := func() {
		t.Helper()
		for actor, want := range map[string]bool{"owner": false, "stranger": true} {
			var denied bool
			query := "SELECT " + privateAccessPendingEventDenied(AccessScope{ActorID: actor}, "?1")
			if err := ws.DB().QueryRow(query, "second").Scan(&denied); err != nil || denied != want {
				t.Fatalf("independent pending proof for %s returned %t, want %t: %v", actor, denied, want, err)
			}
			if err := ws.DB().QueryRow(query, "unrelated").Scan(&denied); err != nil || denied {
				t.Fatalf("independent pending proof denied an unrelated event: %t: %v", denied, err)
			}
		}
	}
	derive()
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	scope := AccessScope{ActorID: "stranger"}
	for _, read := range []context.Context{
		WithRequestAccessScope(ctx, scope),
		WithRequestAccessScope(WithPrivateAccessIndex(ctx), scope),
	} {
		if _, err := store.GetEvent(read, "second"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unscanned dependent must stay hidden: %v", err)
		}
		if _, err := store.GetEvent(read, "unrelated"); err != nil {
			t.Fatalf("pending proof hid an unrelated public event: %v", err)
		}
	}
	privateaccessfixture.DropLegacy(ctx, t, ws)
	derive()
}
