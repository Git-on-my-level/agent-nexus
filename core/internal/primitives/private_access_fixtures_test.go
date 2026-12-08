package primitives

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
)

func TestPrivateAccessShadowRebuild(t *testing.T) {
	ctx := context.Background()
	root, err := os.MkdirTemp("/tmp", "anx-private-access-fixture-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	ws, err := initializeTestWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	owner := "owner"
	reader := "unrelated"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := ws.DB().ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	event := func(id, text string) {
		t.Helper()
		exec(`INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
VALUES(?,?,'custom','2026-01-01T00:00:00Z',?,'[]',json_object('note',?))`, id, id, owner, text)
	}
	thread := func(id, handle string, owner any) {
		t.Helper()
		exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES(?,?,'2026-01-01T00:00:00Z','owner',json_object('pm_actor_id',?))`, id, handle, owner)
	}

	// The text precedes the identities, the publication and the retained
	// spelling. The prose cannot match an exact atom due to its internal space.
	event("typed", "thread:late-private")
	event("prose", "Read **thread:legacy private identity** yesterday")
	event("near-miss", "Read **thread:legacy private identity-extra** yesterday")
	event("tombstone", "thread:old-purged-name")
	event("published", "opaque-external-alias")
	event("chain-one", "event:typed")
	event("chain-two", "event:chain-one")
	event("wakeup-ref", "wakeup:historic-shape")
	exec(`INSERT INTO card_update_manifest_nodes(id,atoms_json) VALUES
('fixture-leaf','["thread:late-private"]'),('fixture-root','["fixture-leaf"]')`)
	exec(`INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json,card_update_manifest)
VALUES('manifest-event','manifest-event','card_updated','now','owner','[]','{}','fixture-root')`)
	for _, id := range []string{"typed", "prose", "tombstone", "published", "chain-one", "chain-two", "wakeup-ref", "manifest-event"} {
		if !store.CanAccessResource(WithRequestAccessScope(ctx, AccessScope{ActorID: reader}), "event", id) {
			t.Fatalf("event %s unavailable before its referenced identity existed", id)
		}
	}

	board, err := store.CreateBoard(ctx, owner, map[string]any{"title": "Private initiatives"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PatchThread(ctx, owner, board["thread_id"].(string), map[string]any{"pm_actor_id": owner}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateWork(ctx, owner, board["id"].(string), map[string]any{
		"title": "Private external work",
		"source_refs": []any{map[string]any{
			"authority": "tracker", "connection_id": "private", "native_id": "42",
			"aliases": []string{"opaque-external-alias"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	thread("late-private-id", "late-private", owner)
	thread("legacy private identity", "legacy-doc", owner)
	thread("other-private", "other-private", "other-owner")
	thread("numeric-owner", "numeric-owner", 17)
	thread("public-wakeup-thread", "public-wakeup-thread", "")
	exec(`INSERT INTO resource_access_tombstones VALUES('thread','purged-id','old-purged-name','owner')`)
	event("numeric-legacy", "thread:numeric-owner")
	event("unknown-blob-ref", "artifact:unknown-artifact")
	exec(`INSERT INTO artifacts(id,handle,kind,created_at,created_by,content_type,content_hash,refs_json,metadata_json)
VALUES('unknown-artifact','unknown-artifact','note','now','owner','text/plain','unknown','[]','{}')`)
	exec(`INSERT INTO attention_placements(for_actor,subject_ref,placed_by,record_id,placed_at,payload_json) VALUES
('recipient','event:near-miss','owner','public-placement','now','{}'),
('recipient','event:typed','owner','private-placement','now','{"subject_ref":"event:typed"}')`)
	exec(`INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
VALUES('multiple-owners','multiple-owners','custom','2026-01-01T00:00:00Z','owner','["thread:late-private","thread:other-private"]','{}')`)
	exec(`INSERT INTO agent_wakeups(wakeup_id,status,notification_status,target_handle,target_actor_id,thread_id,trigger_event_id,refs_json,created_at,updated_at)
VALUES('historic-shape','requested','unread','agent','target','public-wakeup-thread','typed','[]','now','now'),
('unrelated-wakeup','requested','unread','agent','target','public-wakeup-thread','','[]','now','now')`)

	for _, style := range []bool{true, false} {
		for _, id := range []string{"typed", "prose", "tombstone", "published", "chain-one", "chain-two", "wakeup-ref", "manifest-event", "multiple-owners", "numeric-legacy", "unknown-blob-ref", "near-miss"} {
			for _, actor := range []string{owner, reader, "other-owner", "17"} {
				access := WithAccessScope(ctx, AccessScope{ActorID: actor})
				if style {
					access = WithRequestAccessScope(ctx, AccessScope{ActorID: actor})
				}
				want := id == "near-miss" || (actor == owner && id != "multiple-owners" && id != "numeric-legacy" && id != "unknown-blob-ref")
				got := store.CanAccessResource(access, "event", id)
				if got != want {
					t.Fatalf("old event %s actor %s candidate=%t got=%t want=%t", id, actor, style, got, want)
				}
			}
		}
	}
	// The old edge ledger retained these sources after their canonical
	// contributor rows disappeared.
	exec(`INSERT INTO resource_access_series_refs VALUES('compacted','{}','thread:late-private')`)
	exec(`INSERT INTO artifacts(id,handle,kind,created_at,created_by,content_type,content_hash,refs_json,metadata_json,content_refs_json)
VALUES('legacy-pruned','legacy-pruned','note','now','owner','text/plain','pruned','[]','{}','[]')`)
	exec(`INSERT INTO resource_access_edges(source_kind,source_id,target_ref)
VALUES('artifact','legacy-pruned','$anx-ref-text$Read **thread:legacy private identity** yesterday')`)
	exec(`INSERT INTO resource_access_edges(source_kind,source_id,target_ref)
VALUES('document_history','removed-revision-document','thread:late-private'),
('brief_progress','plan-facts/removed-projection','thread:late-private')`)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	for done := false; !done; {
		done, err = ws.MaintainPrivateAccessProvenanceBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	for done, i := false, 0; !done; i++ {
		if i == 2000 {
			t.Fatal("private access index did not finish")
		}
		done, err = ws.MaintainPrivateAccessBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	var atoms int
	if err := ws.DB().QueryRowContext(ctx, `SELECT count(*) FROM ra_private_provenance_atoms
WHERE source_kind IN ('series','document_history','brief_progress') OR source_id='legacy-pruned'`).Scan(&atoms); err != nil || atoms != 4 {
		t.Fatalf("preserved historical atoms=%d: %v", atoms, err)
	}
	assertPrivateAccessLabels(t, ws)
	assertPrivateAccessFixedPoint(t, ws)
	exec(`UPDATE ra_private_control SET mode='on'`)
	var serving []privateShadowReader
	for _, actor := range []string{owner, reader, "other-owner", "17", "recipient", ""} {
		scope := AccessScope{ActorID: actor}
		old := WithRequestAccessScope(ctx, scope)
		next := WithRequestAccessScope(WithPrivateAccessIndex(ctx), scope)
		serving = append(serving, privateShadowReader{old: old, new: next, names: []string{actor}})
	}
	servingTotal, err := comparePrivateShadow(ctx, ws.DB(), serving, privateShadowRelations(), privateShadowFixtureReport{t})
	if err != nil || servingTotal.mismatches != 0 {
		t.Fatalf("serving equivalence: %+v, %v", servingTotal, err)
	}
	t.Logf("serving equivalence: %d rows, %d decisions, zero mismatches", servingTotal.resources, servingTotal.decisions)
	exec(`UPDATE ra_private_control SET mode='off'`)
	path := ws.Layout().DatabasePath
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0444); err != nil {
		t.Fatal(err)
	}
	db, err := openPrivateShadowSource(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := buildPrivateShadow(ctx, db, root); err != nil {
		t.Fatal(err)
	}
	principals, err := privateShadowPrincipals(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	// Numeric storage classes never match this synthetic text ID.
	principals = append(principals, privateShadowPrincipal{scope: AccessScope{ActorID: "17"}, name: "numeric text actor"})
	for _, candidates := range []bool{true, false} {
		readers := privateShadowReaders(ctx, principals, candidates, false)
		total, err := comparePrivateShadow(ctx, db, readers, privateShadowRelations(), privateShadowFixtureReport{t})
		if err != nil || total.decisions == 0 || total.mismatches != 0 {
			t.Fatalf("candidate=%t counts=%+v: %v", candidates, total, err)
		}
		assertPrivateShadowFixtureDecisions(t, db, readers)
	}
	grouped := privateShadowReaders(ctx, principals, true, true)
	total, err := comparePrivateShadow(ctx, db, grouped, privateShadowRelations(), privateShadowFixtureReport{t})
	if err != nil || total.mismatches != 0 || total.evaluated >= total.decisions {
		t.Fatalf("grouped counts=%+v: %v", total, err)
	}
	if n := privateShadowReportClosure(t, ctx, db, root); n != 0 {
		t.Fatalf("%d closure differences", n)
	}
}

func assertPrivateShadowFixtureDecisions(t *testing.T, db *sql.DB, readers []privateShadowReader) {
	t.Helper()
	scoped := resourceaccess.NewDB(db)
	for _, reader := range readers {
		scope, installed := accessScopeFrom(reader.old)
		pmSelf := scope.ActorID != "" && scope.ActorID == scope.PMActorID
		ownerVisible := !installed || scope.ActorID == "owner" || pmSelf
		placementVisible := !installed || scope.AuthAdmin || scope.ActorID == "recipient"
		for _, c := range []context.Context{reader.old, reader.new} {
			for _, tc := range []struct {
				query string
				want  bool
			}{
				{"SELECT count(*) FROM agent_wakeups WHERE wakeup_id='historic-shape'", ownerVisible},
				{"SELECT count(*) FROM agent_wakeups WHERE wakeup_id='unrelated-wakeup'", true},
				{"SELECT count(*) FROM attention_placements WHERE record_id='public-placement'", placementVisible},
				{"SELECT count(*) FROM attention_placements WHERE record_id='private-placement'", placementVisible && ownerVisible},
				{"SELECT count(*) FROM artifacts WHERE id='unknown-artifact'", !installed},
				{"SELECT count(*) FROM events WHERE id='manifest-event'", ownerVisible},
			} {
				var count int
				if err := scoped.QueryRowContext(c, tc.query).Scan(&count); err != nil || (count == 1) != tc.want {
					t.Fatalf("%s %s count=%d want-visible=%t err=%v", reader.names[0], tc.query, count, tc.want, err)
				}
			}
		}
	}
}

type privateShadowFixtureReport struct{ t *testing.T }

func (privateShadowFixtureReport) count(string, privateShadowCounts) error { return nil }

func (r privateShadowFixtureReport) mismatch(kind, id, principal string, old, new bool) error {
	r.t.Errorf("%s/%s for %s: old=%t new=%t", kind, id, principal, old, new)
	return nil
}

func TestPrivateAccessShadowRejectsUnsafeSource(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "anx-private-access-path-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	for _, name := range []string{"outside.sqlite", "uncheckpointed.sqlite"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			if name == "outside.sqlite" {
				if err := os.Symlink("/etc/hosts", path); err != nil {
					t.Fatal(err)
				}
			} else {
				for _, suffix := range []string{"", "-wal"} {
					if err := os.WriteFile(path+suffix, []byte("nonempty"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if db, err := openPrivateShadowSource(path); err == nil {
				db.Close()
				t.Fatalf("unsafe source %s opened", path)
			}
		})
	}
}
