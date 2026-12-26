package workprojection

import (
	"database/sql"
	"testing"

	_ "agent-nexus-core/internal/sqltext"
	_ "modernc.org/sqlite"
)

func TestStringSQLAndClosedSQLAuthorityAndNullOverrides(t *testing.T) {
	t.Parallel()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE cards (id TEXT PRIMARY KEY, column_key TEXT, archived_at TEXT, trashed_at TEXT);
		CREATE TABLE meta (card_id TEXT PRIMARY KEY, authority TEXT, metadata_json TEXT);
		CREATE TABLE obs (card_id TEXT PRIMARY KEY, body_json TEXT);
		INSERT INTO cards VALUES
			('c-nexus', 'in_progress', '', ''),
			('c-obs-override', 'in_progress', '', ''),
			('c-obs-null', 'done', '', ''),
			('c-meta-fallback', 'in_progress', '', ''),
			('c-meta-null', 'done', '', ''),
			('c-canonical-fallback', 'cancelled', '', ''),
			('c-archived', 'in_progress', '2026-05-01T00:00:00Z', ''),
			('c-trashed', 'in_progress', '', '2026-05-01T00:00:00Z');
		INSERT INTO meta VALUES
			('c-nexus', 'nexus', '{"phase":"done"}'),
			('c-obs-override', 'linear', '{"phase":"in_progress"}'),
			('c-obs-null', 'linear', '{"phase":"done"}'),
			('c-meta-fallback', 'linear', '{"phase":" done "}'),
			('c-meta-null', 'linear', '{"phase":null}'),
			('c-canonical-fallback', 'linear', '{}'),
			('c-archived', 'nexus', '{}'),
			('c-trashed', 'nexus', '{}');
		INSERT INTO obs VALUES
			('c-nexus', '{"facts":{"phase":"done"}}'),
			('c-obs-override', '{"facts":{"phase":" done "}}'),
			('c-obs-null', '{"facts":{"phase":null}}'),
			('c-meta-fallback', '{"facts":{}}'),
			('c-meta-null', '{"facts":{}}'),
			('c-canonical-fallback', '{"facts":{}}'),
			('c-archived', '{"facts":{}}'),
			('c-trashed', '{"facts":{}}');
	`)
	if err != nil {
		t.Fatal(err)
	}

	query := `SELECT c.id, ` + StringSQL("phase", "c.column_key") + `, ` + ClosedSQL() + `
		FROM cards c
		LEFT JOIN meta m ON m.card_id = c.id
		LEFT JOIN obs o ON o.card_id = c.id
		ORDER BY c.id`

	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	type row struct {
		phase  string
		closed bool
	}
	got := map[string]row{}
	for rows.Next() {
		var id, phase string
		var closed int
		if err := rows.Scan(&id, &phase, &closed); err != nil {
			t.Fatal(err)
		}
		got[id] = row{phase: phase, closed: closed != 0}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	want := map[string]row{
		"c-nexus":              {phase: "in_progress", closed: false},
		"c-obs-override":       {phase: "done", closed: true},
		"c-obs-null":           {phase: "", closed: false}, // JSON null clears phase instead of falling back
		"c-meta-fallback":      {phase: "done", closed: true},
		"c-meta-null":          {phase: "", closed: false}, // JSON null in metadata also overrides canonical
		"c-canonical-fallback": {phase: "cancelled", closed: true},
		"c-archived":           {phase: "in_progress", closed: true},
		"c-trashed":            {phase: "in_progress", closed: true},
	}
	for id, exp := range want {
		if got[id] != exp {
			t.Errorf("%s: got %+v, want %+v", id, got[id], exp)
		}
	}
}
