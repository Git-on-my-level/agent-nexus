package primitives

import (
	"context"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestPrivateAccessPrunedManifestKeepsItsLegacyProseDecision(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('legacy id','canonical','now','owner','{"pm_actor_id":"owner"}');`)
	original := string(resourceaccess.ContentReferenceAtomsJSON(`{"text":"See **thread:legacy id** for evidence."}`, "structured"))
	pruned := resourceaccess.WithoutProse(original)
	if original == pruned {
		t.Fatal("fixture manifest has no removable prose")
	}
	for _, id := range []string{"released", "retired"} {
		_, err := ws.DB().ExecContext(ctx, `
INSERT INTO artifacts(id,handle,kind,created_at,created_by,content_type,content_hash,content_refs_json)
VALUES(?1,?1,'card','2026-01-01T00:00:00Z','owner','structured',?1,?2);
INSERT INTO card_revisions(revision_id,card_id,revision_number,artifact_id,created_at,created_by,content_hash)
VALUES(?1,?1,1,?1,'2026-01-01T00:00:00Z','owner',?1);`, id, original)
		if err != nil {
			t.Fatal(err)
		}
	}
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	decisions := func(base context.Context, id string) [2]bool {
		t.Helper()
		var got [2]bool
		for i, actor := range []string{"owner", "stranger"} {
			scope := WithRequestAccessScope(base, AccessScope{ActorID: actor})
			got[i] = s.CanAccessResource(scope, "artifact", id)
		}
		return got
	}
	apply := func(base context.Context, id string) [3][2]bool {
		t.Helper()
		var got [3][2]bool
		got[0] = decisions(base, id)
		_, err := ws.DB().ExecContext(ctx, `UPDATE artifacts SET content_refs_json=? WHERE id=?`, pruned, id)
		if err != nil {
			t.Fatal(err)
		}
		privateAccessDrain(t, ws)
		got[1] = decisions(base, id)
		if got[1][1] {
			var retained, matched int
			sql := `SELECT (SELECT count(*) FROM ra_private_provenance_atoms WHERE source_kind='artifact' AND source_id=?1),
(SELECT count(*) FROM ra_private_matches WHERE source_kind='artifact' AND source_id=?1)`
			if err := ws.DB().QueryRowContext(ctx, sql, id).Scan(&retained, &matched); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s retained atoms=%d matched targets=%d after prune", id, retained, matched)
		}
		_, err = ws.DB().ExecContext(ctx, `UPDATE artifacts SET metadata_json='{"changed":true}',content_refs_json='[]' WHERE id=?`, id)
		if err != nil {
			t.Fatal(err)
		}
		privateAccessDrain(t, ws)
		got[2] = decisions(base, id)
		return got
	}
	want := apply(ctx, "released")
	if want != [3][2]bool{{true, false}, {true, false}, {true, true}} {
		t.Fatalf("released fixture must depend on the pruned prose and clear it on replacement: %v", want)
	}
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	privateaccessfixture.DropLegacy(ctx, t, ws)
	if got := apply(WithPrivateAccessIndex(ctx), "retired"); got != want {
		t.Fatalf("artifact owner/stranger decisions after retirement = %v; released = %v", got, want)
	}
}
