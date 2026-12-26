package inboxmodel

import (
	"database/sql"
	"testing"

	_ "agent-nexus-core/internal/sqltext"
	_ "modernc.org/sqlite"
)

func TestSchemaSQLTriggersAndCategoryRank(t *testing.T) {
	t.Parallel()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE derived_inbox_items (
			id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			category TEXT NOT NULL,
			trigger_at TEXT NOT NULL
		);
	` + SchemaSQL)
	if err != nil {
		t.Fatalf("apply SchemaSQL: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO derived_inbox_items (id, thread_id, category, trigger_at) VALUES
			('i-esc', 'th-1', ' escalate ', '2026-05-01T10:00:00Z'),
			('i-ask', 'th-1', 'ask', '2026-05-01T11:00:00Z'),
			('i-rev', 'th-2', 'review', '2026-05-01T12:00:00Z'),
			('i-oth', 'th-2', 'custom', '2026-05-01T13:00:00Z');
	`)
	if err != nil {
		t.Fatalf("insert derived_inbox_items: %v", err)
	}

	rows, err := db.Query(`SELECT id, category_rank FROM scope_inbox_live ORDER BY category_rank ASC, trigger_at DESC, id ASC`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	var ranks []int
	for rows.Next() {
		var id string
		var rank int
		if err := rows.Scan(&id, &rank); err != nil {
			t.Fatal(err)
		}
		got = append(got, id)
		ranks = append(ranks, rank)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	wantIDs := []string{"i-esc", "i-ask", "i-rev", "i-oth"}
	wantRanks := []int{0, 1, 2, 99}
	for i := range wantIDs {
		if got[i] != wantIDs[i] || ranks[i] != wantRanks[i] {
			t.Fatalf("row %d: got (%s, %d), want (%s, %d)", i, got[i], ranks[i], wantIDs[i], wantRanks[i])
		}
	}

	// Update trigger keeps category_rank synchronized; delete trigger removes row.
	if _, err := db.Exec(`UPDATE derived_inbox_items SET category = 'escalate' WHERE id = 'i-oth'`); err != nil {
		t.Fatal(err)
	}
	var updatedRank int
	if err := db.QueryRow(`SELECT category_rank FROM scope_inbox_live WHERE id = 'i-oth'`).Scan(&updatedRank); err != nil {
		t.Fatal(err)
	}
	if updatedRank != 0 {
		t.Fatalf("updated rank = %d, want 0", updatedRank)
	}
	if _, err := db.Exec(`DELETE FROM derived_inbox_items WHERE id = 'i-ask'`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM scope_inbox_live`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("count after delete = %d, want 3", count)
	}
}
