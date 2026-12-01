package resourceaccess

import (
	"database/sql"
	"strings"
	"testing"
)

func TestStoredAtomRoundTripPreservesExactKeyAndProse(t *testing.T) {
	db := openStoredAtomDB(t)
	prose := textReferencePrefix + strings.Repeat("A long prose note with a reference to document:two words. ", 40)
	if len(prose) <= LongAtomBytes {
		t.Fatalf("fixture is not long: %d", len(prose))
	}
	sentinel := AtomBodyPrefix + AtomKey(prose)
	if len(sentinel) != AtomBodyRefLen() {
		t.Fatalf("sentinel length %d", len(sentinel))
	}
	if _, err := db.Exec(`INSERT INTO resource_access_atom_bodies(atom_key, body) VALUES(unhex(?), CAST(? AS BLOB))`, AtomKey(prose), prose); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO resource_access_edges(source_kind, source_id, target_ref, ref_external) VALUES('event','e1',?,1)`, sentinel); err != nil {
		t.Fatal(err)
	}
	var key string
	if err := db.QueryRow(`SELECT ` + StoredAtomKeySQL("target_ref", "ref_external") + ` FROM resource_access_edges`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if key != AtomKey(prose) {
		t.Fatalf("stored key %s, want %s", key, AtomKey(prose))
	}
	var matched int
	query := `SELECT ` + StoredTextReferenceMatchSQL("target_ref", "ref_external", "?", true) + ` FROM resource_access_edges`
	if err := db.QueryRow(query, "document:two words").Scan(&matched); err != nil || matched != 1 {
		t.Fatalf("legacy id match=%d err=%v", matched, err)
	}
	if err := db.QueryRow(query, "document:twoX").Scan(&matched); err != nil || matched != 0 {
		t.Fatalf("identifier extension matched: %d %v", matched, err)
	}
	if err := db.QueryRow(query, "document:two words extra").Scan(&matched); err != nil || matched != 0 {
		t.Fatalf("longer id matched: %d %v", matched, err)
	}
}

func TestStoredAtomLookalikeStaysInlineAndMissingBodyFailsClosed(t *testing.T) {
	db := openStoredAtomDB(t)
	prose := strings.Repeat("document:secret ", 30)
	sentinel := AtomBodyPrefix + AtomKey(prose)
	if _, err := db.Exec(`INSERT INTO resource_access_edges(source_kind, source_id, target_ref, ref_external) VALUES('event','lookalike',?,0)`, sentinel); err != nil {
		t.Fatal(err)
	}
	var key string
	if err := db.QueryRow(`SELECT ` + StoredAtomKeySQL("target_ref", "ref_external") + ` FROM resource_access_edges WHERE source_id='lookalike'`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if key != AtomKey(sentinel) || key == AtomKey(prose) {
		t.Fatalf("lookalike hashed as external atom: %s", key)
	}
	if _, err := db.Exec(`INSERT INTO resource_access_edges(source_kind, source_id, target_ref, ref_external) VALUES('event','missing',?,1)`, sentinel); err != nil {
		t.Fatal(err)
	}
	var matched int
	if err := db.QueryRow(`SELECT `+StoredTextReferenceMatchSQL("target_ref", "ref_external", "?", true)+` FROM resource_access_edges WHERE source_id='missing'`, "document:secret").Scan(&matched); err != nil || matched != 1 {
		t.Fatalf("missing body did not fail closed: %d %v", matched, err)
	}
}

func TestStoredAtomBodyPreservesNUL(t *testing.T) {
	db := openStoredAtomDB(t)
	atom := textReferencePrefix + "prose\x00document:line\x00break and more " + strings.Repeat("x", LongAtomBytes)
	sentinel := AtomBodyPrefix + AtomKey(atom)
	if _, err := db.Exec(`INSERT INTO resource_access_atom_bodies(atom_key, body) VALUES(unhex(?), ?)`, AtomKey(atom), []byte(atom)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO resource_access_edges(source_kind, source_id, target_ref, ref_external) VALUES('event','nul',?,1)`, sentinel); err != nil {
		t.Fatal(err)
	}
	var storedLen, bodyNull int
	if err := db.QueryRow(`SELECT length(body), CASE WHEN `+StoredAtomBodySQL("e.target_ref", "e.ref_external", true)+` IS NULL THEN 1 ELSE length(`+StoredAtomBodySQL("e.target_ref", "e.ref_external", true)+`) END FROM resource_access_atom_bodies, resource_access_edges e`).Scan(&storedLen, &bodyNull); err != nil {
		t.Fatal(err)
	}
	if storedLen != len(atom) || bodyNull != len(atom) {
		t.Fatalf("body length stored=%d resolved=%d atom=%d", storedLen, bodyNull, len(atom))
	}
	var matched int
	if err := db.QueryRow(`SELECT `+StoredTextReferenceMatchSQL("target_ref", "ref_external", "?", true)+` FROM resource_access_edges`, "document:line\x00break").Scan(&matched); err != nil || matched != 1 {
		t.Fatalf("NUL body match=%d err=%v", matched, err)
	}
}

func openStoredAtomDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE resource_access_atom_bodies(atom_key BLOB PRIMARY KEY, body BLOB NOT NULL) WITHOUT ROWID`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE resource_access_edges(edge_id INTEGER PRIMARY KEY, source_kind TEXT NOT NULL, source_id TEXT NOT NULL, target_ref TEXT NOT NULL COLLATE NOCASE, ref_external INTEGER NOT NULL DEFAULT 0, UNIQUE(source_kind, source_id, target_ref))`); err != nil {
		t.Fatal(err)
	}
	return db
}
