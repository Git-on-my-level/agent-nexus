package auth

import (
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestReadEnrollmentChecksMalformedJSON(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`CREATE TABLE host_enrollments (
		id TEXT PRIMARY KEY,
		user_code TEXT NOT NULL,
		requested_slug TEXT NOT NULL,
		os_user TEXT NOT NULL,
		hostname TEXT NOT NULL,
		discovered_adapters_json TEXT NOT NULL,
		adoptions_json TEXT NOT NULL,
		requesting_ip TEXT NOT NULL,
		status TEXT NOT NULL,
		expires_at TEXT NOT NULL,
		created_at TEXT NOT NULL
	)`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`INSERT INTO host_enrollments VALUES
		('ok', 'CODE-1', 'macbook', 'alice', 'macbook.local', '["cursor","claude"]', '[{"agent_name":"coder"}]', '127.0.0.1', 'pending', '2099-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		('bad-adapters', 'CODE-2', 'macbook', 'alice', 'macbook.local', '{not-json', '[]', '127.0.0.1', 'pending', '2099-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		('bad-adoptions', 'CODE-3', 'macbook', 'alice', 'macbook.local', '[]', '{not-json', '127.0.0.1', 'pending', '2099-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}

	got, err := readEnrollment(db.QueryRow(enrollmentSelect, "ok"), true)
	if err != nil {
		t.Fatalf("readEnrollment(ok) error = %v", err)
	}
	if len(got.DiscoveredAdapters) != 2 || len(got.AdoptionNames) != 1 || got.AdoptionNames[0] != "coder" || got.UserCode != "CODE-1" {
		t.Fatalf("unexpected decoded enrollment: %+v", got)
	}

	if _, err := readEnrollment(db.QueryRow(enrollmentSelect, "bad-adapters"), false); err == nil || !strings.Contains(err.Error(), "adapters") {
		t.Fatalf("expected adapters decode error, got %v", err)
	}
	if _, err := readEnrollment(db.QueryRow(enrollmentSelect, "bad-adoptions"), false); err == nil || !strings.Contains(err.Error(), "adoptions") {
		t.Fatalf("expected adoptions decode error, got %v", err)
	}
}
