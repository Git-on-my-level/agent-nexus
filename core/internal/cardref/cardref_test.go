package cardref

import (
	"database/sql"
	"database/sql/driver"
	"strings"
	"sync"
	"testing"

	"modernc.org/sqlite"
)

var registerNormalizeOnce sync.Once

func ensureNormalizeHandleRegistered() {
	registerNormalizeOnce.Do(func() {
		// Mirror anx_normalize_handle registration used by production storage.
		sqlite.MustRegisterDeterministicScalarFunction("anx_normalize_handle", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			s, _ := args[0].(string)
			return strings.ToLower(strings.TrimSpace(s)), nil
		})
	})
}

func TestIDSQLResolutionPrecedence(t *testing.T) {
	t.Parallel()
	ensureNormalizeHandleRegistered()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE cards (id TEXT PRIMARY KEY, handle TEXT);
		CREATE TABLE resource_handle_aliases (resource_type TEXT NOT NULL, alias_handle TEXT NOT NULL, resource_id TEXT NOT NULL);
		INSERT INTO cards (id, handle) VALUES ('c-exact', 'launch-card'), ('c-handle', 'my-handle'), ('c-alias', 'new-handle');
		INSERT INTO resource_handle_aliases (resource_type, alias_handle, resource_id) VALUES
			('card', 'old-handle', 'c-alias'),
			('card', 'launch-card', 'c-alias'),
			('topic', 'topic-only', 't-1');
	`)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		ref      string
		wantID   string
		wantNull bool
	}{
		{ref: "card:c-exact", wantID: "c-exact"},
		{ref: "card:LAUNCH-CARD", wantID: "c-exact"}, // live handle wins over retired alias
		{ref: "card:  My-Handle ", wantID: "c-handle"},
		{ref: "card:OLD-HANDLE", wantID: "c-alias"},
		{ref: "card:topic-only", wantNull: true}, // non-card alias ignored
		{ref: "topic:c-exact", wantNull: true},   // non-card prefix returns NULL
		{ref: "card:missing", wantNull: true},
	}

	query := `SELECT ` + IDSQL(`v.ref`) + ` FROM (SELECT ? AS ref) v`
	for _, tc := range cases {
		var got sql.NullString
		if err := db.QueryRow(query, tc.ref).Scan(&got); err != nil {
			t.Fatalf("ref %q query failed: %v", tc.ref, err)
		}
		if tc.wantNull {
			if got.Valid {
				t.Fatalf("ref %q = %q, want NULL", tc.ref, got.String)
			}
			continue
		}
		if !got.Valid || got.String != tc.wantID {
			t.Fatalf("ref %q = (%v, %q), want %q", tc.ref, got.Valid, got.String, tc.wantID)
		}
	}
}
