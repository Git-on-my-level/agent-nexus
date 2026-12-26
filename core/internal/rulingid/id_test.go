package rulingid

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestNextAllocatesSequentialAndRollsOverDate(t *testing.T) {
	t.Parallel()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE standing_ruling_names (name TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}

	// Non-UTC zone should normalize to UTC date (2026-05-02T01:30Z).
	loc := time.FixedZone("UTC-5", -5*3600)
	date := time.Date(2026, 5, 1, 20, 30, 0, 0, loc)
	ctx := context.Background()

	got, err := Next(ctx, db, date)
	if err != nil {
		t.Fatal(err)
	}
	if got != "R-20260502-01" {
		t.Fatalf("first id = %q, want R-20260502-01", got)
	}

	// Malformed or wrong-length names should be ignored; existing 01..02 yields 03.
	for _, existing := range []string{"R-20260502-01", "R-20260502-02", "R-20260502-999"} {
		if _, err := db.Exec(`INSERT INTO standing_ruling_names (name) VALUES (?)`, existing); err != nil {
			t.Fatal(err)
		}
	}
	got, err = Next(ctx, db, date)
	if err != nil {
		t.Fatal(err)
	}
	if got != "R-20260502-03" {
		t.Fatalf("next id = %q, want R-20260502-03", got)
	}

	// When 99 is taken on 2026-05-02, Next rolls over to 2026-05-03-01.
	if _, err := db.Exec(`INSERT INTO standing_ruling_names (name) VALUES ('R-20260502-99')`); err != nil {
		t.Fatal(err)
	}
	got, err = Next(ctx, db, date)
	if err != nil {
		t.Fatal(err)
	}
	if got != "R-20260503-01" {
		t.Fatalf("rollover id = %q, want R-20260503-01", got)
	}
}
