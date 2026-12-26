package commentindex

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestPreparePreservesTruncationFlag(t *testing.T) {
	t.Parallel()

	body, err := Prepare([]byte("hello world"), true)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("unmarshal projection: %v", err)
	}
	if truncated, _ := parsed["truncated"].(bool); !truncated {
		t.Fatalf("expected truncated=true to be preserved, got %s", body)
	}
}

func TestNormalizeAndAfterWriteBounds(t *testing.T) {
	t.Parallel()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE comment_search_heads (
			event_id TEXT PRIMARY KEY,
			raw_text BLOB NOT NULL,
			raw_truncated INTEGER NOT NULL DEFAULT 0,
			projection_json TEXT NOT NULL DEFAULT '',
			ready INTEGER NOT NULL DEFAULT 0
		);
	`)
	if err != nil {
		t.Fatal(err)
	}

	// Insert 70 queued rows: AfterWrite probes at most 64 distinct bound args
	// and ignores non-events queries and args > 512 bytes.
	args := make([]any, 0, 72)
	args = append(args, strings.Repeat("x", 513)) // >512 bytes: skipped
	for i := 0; i < 70; i++ {
		id := fmt.Sprintf("ev-%03d", i)
		if _, err := db.Exec(`INSERT INTO comment_search_heads (event_id, raw_text, raw_truncated, ready) VALUES (?, ?, 0, 0)`, id, []byte("comment body "+id)); err != nil {
			t.Fatal(err)
		}
		args = append(args, id)
	}
	// Duplicate first ID should not consume a second slot.
	args = append([]any{"ev-000"}, args...)

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	// Non-events query does nothing.
	if err := AfterWrite(ctx, tx, `UPDATE cards SET title = ? WHERE id = ?`, []any{"t", "ev-000"}); err != nil {
		t.Fatalf("non-events AfterWrite: %v", err)
	}
	var readyCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM comment_search_heads WHERE ready = 1`).Scan(&readyCount); err != nil {
		t.Fatal(err)
	}
	if readyCount != 0 {
		t.Fatalf("non-events query normalized %d rows, want 0", readyCount)
	}

	// Events write normalizes at most 64 distinct bound IDs.
	if err := AfterWrite(ctx, tx, `INSERT INTO events (id) VALUES (?)`, args); err != nil {
		t.Fatalf("events AfterWrite: %v", err)
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM comment_search_heads WHERE ready = 1`).Scan(&readyCount); err != nil {
		t.Fatal(err)
	}
	if readyCount != 64 {
		t.Fatalf("events AfterWrite normalized %d rows, want 64", readyCount)
	}

	// Missing event ID in Normalize is a no-op.
	if err := Normalize(ctx, tx, "does-not-exist"); err != nil {
		t.Fatalf("Normalize missing row: %v", err)
	}
}
