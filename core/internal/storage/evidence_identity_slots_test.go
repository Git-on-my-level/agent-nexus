package storage

import (
	"context"
	"strings"
	"testing"
)

// Every generic delta update trigger must keep the sentinel edge of an
// unchanged long atom. Raw keep-lists deleted it on each update of the row.
func TestAccessDeltaUpdatesKeepUnchangedLongAtomEdges(t *testing.T) {
	ctx := context.Background()
	ws, err := InitializeWorkspace(ctx, t.TempDir())
	scopeMust(t, err)
	defer ws.Close()
	db := ws.DB()
	long := strings.Repeat("long prose that names document:kept-reference ", 12)
	_, err = db.ExecContext(ctx, `INSERT INTO threads(id,updated_at,updated_by,body_json) VALUES('t-long','2026-12-01T00:00:00Z','owner',json_object('title','First','note',?))`, long)
	scopeMust(t, err)
	edges := func() (int, int) {
		var n, external int
		scopeMust(t, db.QueryRowContext(ctx, `SELECT count(*),COALESCE(sum(ref_external),0) FROM resource_access_edges WHERE source_kind='thread' AND source_id='t-long'`).Scan(&n, &external))
		return n, external
	}
	before, external := edges()
	if external == 0 {
		t.Fatal("fixture thread has no externalized long atom")
	}
	_, err = db.ExecContext(ctx, `UPDATE threads SET body_json=json_set(body_json,'$.title','Second') WHERE id='t-long'`)
	scopeMust(t, err)
	if after, afterExternal := edges(); afterExternal != external || after != before {
		t.Fatalf("thread edges %d (%d long) -> %d (%d long)", before, external, after, afterExternal)
	}
}

func TestStoredLongAtomEdgeProgramRewritesOnlyRawKeepLists(t *testing.T) {
	raw := `CREATE TRIGGER x AFTER UPDATE ON t BEGIN DELETE FROM resource_access_edges WHERE source_kind='t' AND source_id=OLD.id AND (OLD.id IS NOT NEW.id OR ` +
		edgeDeltaKeepMarker + `SELECT 't',NEW.id,j.value FROM json_each(NEW.a) j` + edgeDeltaRawTail + `); DELETE FROM resource_access_edges WHERE ` +
		edgeDeltaKeepMarker + `SELECT 't',NEW.id,j.value FROM json_each(NEW.b) j` + edgeDeltaRawTail + `; END`
	once, changed := storedLongAtomEdgeProgram(raw)
	if !changed || strings.Contains(once, edgeDeltaRawTail) || strings.Count(once, storedAccessAtomSQL("ref")) != 2 {
		t.Fatalf("rewrite = %v\n%s", changed, once)
	}
	if again, changed := storedLongAtomEdgeProgram(once); changed || again != once {
		t.Fatalf("rewrite is not idempotent:\n%s", again)
	}
	// A rewritten first keep-list must not pair its marker with the second
	// list's raw tail.
	mixed := strings.Replace(raw, edgeDeltaRawTail, `) SELECT `+storedAccessAtomSQL("ref")+` FROM proposed)`, 1)
	fixed, changed := storedLongAtomEdgeProgram(mixed)
	if !changed || fixed != once {
		t.Fatalf("mixed rewrite:\n%s\nwant\n%s", fixed, once)
	}
}
