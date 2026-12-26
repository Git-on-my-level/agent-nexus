package testsql

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

func TestCounterTracksQueriesRowsPreparedAndHooks(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "test.sqlite")
	db, counter := Open(dsn)
	defer db.Close()

	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO items(id, name) VALUES (1, 'a'), (2, 'b'), (3, 'c')`); err != nil {
		t.Fatal(err)
	}
	counter.Reset()

	var hooked []string
	counter.BeforeQuery(func(q string) { hooked = append(hooked, q) })

	rows, err := db.QueryContext(ctx, `SELECT id, name FROM items WHERE id >= ? ORDER BY id`, 1)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	if count != 3 {
		t.Fatalf("scanned %d rows, want 3", count)
	}

	stmt, err := db.PrepareContext(ctx, `SELECT name FROM items WHERE id = ?`)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()

	var name string
	if err := stmt.QueryRowContext(ctx, 2).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "b" {
		t.Fatalf("name = %q, want %q", name, "b")
	}

	if counter.Count() != 2 {
		t.Fatalf("Count() = %d, want 2", counter.Count())
	}
	if counter.RowsRead() != 4 {
		t.Fatalf("RowsRead() = %d, want 4", counter.RowsRead())
	}
	if len(counter.Reads()) != 2 || len(hooked) != 2 {
		t.Fatalf("Reads()=%d hooked=%d, want 2/2", len(counter.Reads()), len(hooked))
	}

	// Concurrent reads and statement inspection must be race-free.
	counter.BeforeQuery(nil)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				var v int
				if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items`).Scan(&v); err != nil {
					t.Errorf("concurrent query failed: %v", err)
					return
				}
				_ = counter.Statements()
				_ = counter.ReturnedRows()
			}
		}()
	}
	wg.Wait()

	counter.Reset()
	if counter.Count() != 0 || counter.RowsRead() != 0 || len(counter.Statements()) != 0 {
		t.Fatalf("Reset() did not clear counter: count=%d rows=%d stmts=%d", counter.Count(), counter.RowsRead(), len(counter.Statements()))
	}
}
