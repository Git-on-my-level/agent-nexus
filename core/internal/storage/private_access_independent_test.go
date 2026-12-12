package storage

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"
)

// independentTestWorkspace builds a Release A projection in compare mode
// with private, unconditional, manifest and prose-linked content.
func independentTestWorkspace(t *testing.T) *Workspace {
	t.Helper()
	ctx := context.Background()
	ws := scopeFixture(t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	independentExec(t, ws.DB(), `
INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES
('private-thread','private-thread','2026-01-01T00:00:00Z','owner',json_object('pm_actor_id','owner')),
('public-thread','public-thread','2026-01-01T00:00:00Z','owner','{}');
INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json) VALUES
('in-thread','in-thread','custom','2026-01-01T00:00:00Z','owner','private-thread','[]','{}'),
('typed','typed','custom','2026-01-01T00:00:00Z','owner',NULL,'[]',json_object('note','see thread:private-thread')),
('prose','prose','custom','2026-01-01T00:00:00Z','owner',NULL,'[]',json_object('note','Read **thread:private-thread** later')),
('chain','chain','custom','2026-01-01T00:00:00Z','owner',NULL,'[]',json_object('note','event:typed')),
('public','public','custom','2026-01-01T00:00:00Z','owner','public-thread','[]',json_object('note','nothing private'));
INSERT INTO card_update_manifest_nodes(id,atoms_json) VALUES
('leaf-node','["thread:private-thread"]'),('root-node','["leaf-node"]'),
('$s$public-node','["thread:public-thread"]'),('$s$private-node','["thread:private-thread"]');
INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json,card_update_manifest) VALUES
('manifest','manifest','card_updated','2026-01-01T00:00:00Z','owner','[]','{}','root-node'),
('shadowed','shadowed','card_updated','2026-01-01T00:00:00Z','owner','["thread:private-thread"]','{}','$s$public-node');`)
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessProvenanceBatch, ws.MaintainPrivateAccessBatch)
	independentExec(t, ws.DB(), `UPDATE ra_private_control SET mode='compare' WHERE singleton=1`)
	return ws
}

func independentExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func drainPrivateAccess(t *testing.T, ws *Workspace, steps ...func(context.Context) (bool, error)) {
	t.Helper()
	for _, step := range steps {
		for i := 0; ; i++ {
			done, err := step(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if done {
				break
			}
			if i > 100000 {
				t.Fatal("private access maintenance did not finish")
			}
		}
	}
}

func prepareIndependent(t *testing.T, ws *Workspace) {
	t.Helper()
	if err := ws.PreparePrivateAccessIndependent(context.Background()); err != nil {
		t.Fatal(err)
	}
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
}

func independentRows(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var kind, id, owner string
		var unconditional int
		if err := rows.Scan(&kind, &id, &unconditional, &owner); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Join([]string{kind, id, owner, string(rune('0' + unconditional))}, "|"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

const legacyClosureSQL = `SELECT kind,id,unconditional,CAST(owner AS TEXT) FROM resource_access_admission_owners WHERE ledger=2`
const independentClosureSQL = `SELECT kind,id,unconditional,CAST(owner AS TEXT) FROM ra_private_closure`

func requireIndependentParity(t *testing.T, ws *Workspace) {
	t.Helper()
	legacy := independentRows(t, ws.DB(), legacyClosureSQL)
	independent := independentRows(t, ws.DB(), independentClosureSQL)
	if !slices.Equal(legacy, independent) {
		t.Fatalf("independent closure differs from legacy\nlegacy:      %v\nindependent: %v", legacy, independent)
	}
}

func TestPrivateAccessIndependentMatchesLegacy(t *testing.T) {
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	requireIndependentParity(t, ws)
	var version int
	var settled bool
	if err := ws.DB().QueryRow(`SELECT version FROM ra_private_migration`).Scan(&version); err != nil || version != privateAccessIndependentVersion {
		t.Fatalf("journal version %d, %v", version, err)
	}
	independentExec(t, ws.DB(), `UPDATE ra_private_control SET mode='on'`)
	if err := ws.DB().QueryRow(privateAccessIndependentSettledSQL).Scan(&settled); err != nil || !settled {
		t.Fatalf("drained independent writer is not settled: %v", err)
	}
	for _, id := range []string{"in-thread", "typed", "prose", "chain", "manifest"} {
		if !slices.Contains(independentRows(t, ws.DB(), independentClosureSQL), "event|"+id+"|owner|0") {
			t.Fatalf("event %s is not restricted", id)
		}
	}

	// Synchronous writes keep parity without a scan.
	independentExec(t, ws.DB(), `INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json)
VALUES('late','late','custom','2026-01-02T00:00:00Z','owner','[]',json_object('note','event:chain'))`)
	independentExec(t, ws.DB(), `UPDATE events SET payload_json=json_object('note','free') WHERE id='typed'`)
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	requireIndependentParity(t, ws)
}

// H2: the $s$ manifest covers refs_json. The raw column names the private
// thread, but neither the legacy writer nor the matcher may follow it.
func TestPrivateAccessIndependentManifestShadowsRawRefs(t *testing.T) {
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	requireIndependentParity(t, ws)
	if slices.Contains(independentRows(t, ws.DB(), independentClosureSQL), "event|shadowed|owner|0") {
		t.Fatal("raw refs_json shadowed by its $s$ manifest restricted the event")
	}
	// Changing only the shadowed raw column is not an authority change.
	independentExec(t, ws.DB(), `UPDATE events SET refs_json='["thread:public-thread"]' WHERE id='shadowed'`)
	independentExec(t, ws.DB(), `UPDATE events SET refs_json='["thread:private-thread"]' WHERE id='shadowed'`)
	requireIndependentParity(t, ws)
	// Replacing the manifest is.
	independentExec(t, ws.DB(), `UPDATE events SET card_update_manifest='$s$private-node' WHERE id='shadowed'`)
	drainPrivateAccess(t, ws, ws.MaintainPrivateAccessBatch)
	requireIndependentParity(t, ws)
	if !slices.Contains(independentRows(t, ws.DB(), independentClosureSQL), "event|shadowed|owner|0") {
		t.Fatal("manifest replacement did not restrict the event")
	}
}
