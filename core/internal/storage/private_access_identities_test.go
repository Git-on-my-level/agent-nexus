package storage

import (
	"slices"
	"testing"
)

// The settled reader routes handles through the writer's own identity index,
// so it must hold exactly the legacy identities, tombstone origin included.
// The legacy index only installs triggers for sources present when it was
// built, so it lacks manifest-node identities a later table added; no reader
// routes that internal kind, and the writer indexes it consistently.
func TestPrivateAccessIdentitiesMatchLegacy(t *testing.T) {
	ws := independentTestWorkspace(t)
	prepareIndependent(t, ws)
	const legacy = `SELECT origin,origin_id,kind,resource_id,ref,'' FROM resource_access_identities ORDER BY 1,2,3,4,5`
	// Tombstone identities name the private provenance copy as their origin;
	// the settled relation mapping rewrites the legacy origin literal to match.
	const private = `SELECT replace(origin,'ra_private_provenance_tombstones','resource_access_tombstones'),origin_id,kind,resource_id,ref,'' FROM ra_private_identities WHERE kind<>'card_update_manifest' ORDER BY 1,2,3,4,5`
	check := func(stage string) {
		t.Helper()
		want, got := identityRows(t, ws, legacy), identityRows(t, ws, private)
		if len(want) == 0 || !slices.Equal(want, got) {
			t.Fatalf("%s: identities differ\nlegacy:  %v\nprivate: %v", stage, want, got)
		}
	}
	check("prepared")
	independentExec(t, ws.DB(), `INSERT INTO resource_handle_aliases(id,resource_type,resource_id,alias_handle,canonical_handle,created_at)
VALUES('identity-alias','event','typed','typed-alias','typed','2026-01-01T00:00:00Z')`)
	independentExec(t, ws.DB(), `INSERT INTO resource_access_tombstones(kind,id,ref,owner) VALUES('event','gone','gone-handle','owner')`)
	check("after alias and tombstone writes")
	independentExec(t, ws.DB(), `DELETE FROM resource_handle_aliases WHERE id='identity-alias'`)
	check("after alias delete")
}

func identityRows(t *testing.T, ws *Workspace, query string) []string {
	t.Helper()
	rows, err := ws.DB().Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a, b, c, d, e, f string
		if err := rows.Scan(&a, &b, &c, &d, &e, &f); err != nil {
			t.Fatal(err)
		}
		out = append(out, a+"|"+b+"|"+c+"|"+d+"|"+e)
	}
	return out
}
