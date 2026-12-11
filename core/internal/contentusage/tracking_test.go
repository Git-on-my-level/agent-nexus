package contentusage

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "usage.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

type counter struct {
	hash                  string
	deltaBytes, deltaRows int64
	baseBytes, baseRows   sql.NullInt64
}

func readCounter(t *testing.T, db *sql.DB, table string) counter {
	t.Helper()
	var c counter
	if err := db.QueryRow(`SELECT columns_hash,delta_bytes,delta_rows,base_bytes,base_rows FROM workspace_usage_counters WHERE table_name=?`, table).Scan(&c.hash, &c.deltaBytes, &c.deltaRows, &c.baseBytes, &c.baseRows); err != nil {
		t.Fatal(err)
	}
	return c
}

func seed(t *testing.T, db *sql.DB, table string) {
	t.Helper()
	if result, err := Seed(context.Background(), db, table); err != nil || !result.Seeded {
		t.Fatalf("seed %s: %+v %v", table, result, err)
	}
}

// requireExact proves base + delta equals an authoritative scan.
func requireExact(t *testing.T, db *sql.DB, table string) {
	t.Helper()
	c := readCounter(t, db, table)
	if !c.baseBytes.Valid || !c.baseRows.Valid {
		t.Fatalf("%s is unseeded", table)
	}
	bytes, rows, _, err := Measure(context.Background(), db, table)
	if err != nil {
		t.Fatal(err)
	}
	if c.baseBytes.Int64+c.deltaBytes != bytes || c.baseRows.Int64+c.deltaRows != rows {
		t.Fatalf("%s counter drifted: base=%d/%d delta=%d/%d scan=%d/%d", table, c.baseBytes.Int64, c.baseRows.Int64, c.deltaBytes, c.deltaRows, bytes, rows)
	}
}

func TestCountersTrackInsertUpdateDeleteUpsertAndRollback(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	exec(t, db, `CREATE TABLE events(id TEXT PRIMARY KEY,payload_json TEXT,n INTEGER,search_text TEXT,filter_x TEXT,content_refs_json TEXT)`)
	exec(t, db, `INSERT INTO events VALUES('pre','preexisting',7,'derived','f','[]')`)
	if err := InstallTable(ctx, db, "events"); err != nil {
		t.Fatal(err)
	}
	// A non-empty table is left to the online seeder.
	seed(t, db, "events")
	requireExact(t, db, "events")
	for _, q := range []string{
		`INSERT INTO events VALUES('a','first',1,'derived','f','[]')`,
		`UPDATE events SET payload_json='second, longer' WHERE id='a'`,
		`UPDATE events SET search_text='derived only',filter_x='y',content_refs_json='["x"]' WHERE id='a'`,
		`UPDATE events SET payload_json=payload_json WHERE id='a'`,
		`UPDATE events SET payload_json=NULL,n=123456 WHERE id='pre'`,
		`INSERT INTO events(id,payload_json) VALUES('a','upserted') ON CONFLICT(id) DO UPDATE SET payload_json=excluded.payload_json`,
		`INSERT INTO events(id,payload_json) VALUES('a','ignored') ON CONFLICT DO NOTHING`,
		`INSERT INTO events(id,payload_json) VALUES('b',x'00ff00')`,
		`DELETE FROM events WHERE id='pre'`,
	} {
		exec(t, db, q)
		requireExact(t, db, "events")
	}
	before := readCounter(t, db, "events")
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(`DELETE FROM events`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(`INSERT INTO events(id,payload_json) VALUES('rolled-back',?)`, strings.Repeat("x", 4096)); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if after := readCounter(t, db, "events"); after != before {
		t.Fatalf("rollback changed counters: %+v -> %+v", before, after)
	}
	exec(t, db, `DELETE FROM events`)
	requireExact(t, db, "events")
}

func TestCountersChargeOnlyOperatingRulings(t *testing.T) {
	db := openTestDB(t)
	exec(t, db, `CREATE TABLE standing_rulings(id TEXT PRIMARY KEY,ruling_id TEXT,body TEXT)`)
	exec(t, db, `INSERT INTO standing_rulings VALUES('legacy',NULL,'legacy answer'),('op','r1','operating')`)
	if err := InstallTable(context.Background(), db, "standing_rulings"); err != nil {
		t.Fatal(err)
	}
	seed(t, db, "standing_rulings")
	requireExact(t, db, "standing_rulings")
	for _, q := range []string{
		`INSERT INTO standing_rulings VALUES('legacy2',NULL,'uncharged')`,
		`INSERT INTO standing_rulings VALUES('op2','r2','charged')`,
		`UPDATE standing_rulings SET ruling_id='r3' WHERE id='legacy'`,
		`UPDATE standing_rulings SET ruling_id=NULL WHERE id='op'`,
		`UPDATE standing_rulings SET body='edited legacy' WHERE id='legacy2'`,
		`DELETE FROM standing_rulings WHERE id IN ('op','legacy2')`,
	} {
		exec(t, db, q)
		requireExact(t, db, "standing_rulings")
	}
	if c := readCounter(t, db, "standing_rulings"); c.baseRows.Int64+c.deltaRows != 2 {
		t.Fatalf("expected two charged rulings: %+v", c)
	}
}

func TestInstallIsNoOpWhenColumnsMatchAndResetsOnChange(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	exec(t, db, `CREATE TABLE events(id TEXT PRIMARY KEY,payload_json TEXT)`)
	// Legacy dirty-revision triggers are retired by Install.
	exec(t, db, `CREATE TABLE background_usage_revision(singleton INTEGER PRIMARY KEY,revision INTEGER)`)
	exec(t, db, `CREATE TRIGGER background_usage_events_insert AFTER INSERT ON events BEGIN UPDATE background_usage_revision SET revision=revision+1;END`)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var legacy int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE name LIKE 'background_usage%'`).Scan(&legacy); err != nil || legacy != 0 {
		t.Fatalf("legacy usage tracking remains: %d %v", legacy, err)
	}
	exec(t, db, `INSERT INTO events VALUES('a','one')`)
	schema := func() int {
		var v int
		if err := db.QueryRow(`PRAGMA schema_version`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	version := schema()
	before := readCounter(t, db, "events")
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	if schema() != version || readCounter(t, db, "events") != before {
		t.Fatal("matching install issued DDL or reset counters")
	}
	// A new billed column changes the hash; the counter resets and reseeds.
	exec(t, db, `ALTER TABLE events ADD COLUMN summary TEXT NOT NULL DEFAULT 'default text'`)
	if err := InstallTable(ctx, db, "events"); err != nil {
		t.Fatal(err)
	}
	after := readCounter(t, db, "events")
	if after.hash == before.hash || after.deltaBytes != 0 {
		t.Fatalf("column change did not reset counter: %+v -> %+v", before, after)
	}
	if after.baseBytes.Valid {
		t.Fatal("reset counter must wait for the online seeder")
	}
	seed(t, db, "events")
	requireExact(t, db, "events")
	exec(t, db, `UPDATE events SET summary='new canonical field'`)
	requireExact(t, db, "events")
	// Dropped triggers (e.g. a rebuilt table) also force a reset.
	exec(t, db, `DROP TRIGGER workspace_usage_events_update`)
	exec(t, db, `UPDATE events SET summary='untracked edit'`)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	seed(t, db, "events")
	requireExact(t, db, "events")
}

func fillLargeTable(t *testing.T, db *sql.DB, rows int) {
	t.Helper()
	exec(t, db, `CREATE TABLE events(id TEXT PRIMARY KEY,payload_json TEXT)`)
	exec(t, db, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?) INSERT INTO events SELECT 'e'||i, printf('%.*c', i%97, 'x') FROM n`, rows)
}

func TestSeedIsExactWithWritesDuringSnapshot(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	fillLargeTable(t, db, 1500)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	if c := readCounter(t, db, "events"); c.baseBytes.Valid {
		t.Fatal("large table must be left for online seeding")
	}
	pending, err := Pending(ctx, db)
	if err != nil || len(pending) != 1 || pending[0] != "events" {
		t.Fatalf("pending = %v, %v", pending, err)
	}
	exec(t, db, `INSERT INTO events VALUES('before-seed','counted by delta and scan')`)
	seedAfterScan = func(string) {
		// Commit writes after the snapshot scan and before the base write.
		exec(t, db, `INSERT INTO events VALUES('during-seed',?)`, strings.Repeat("y", 3000))
		exec(t, db, `UPDATE events SET payload_json='rewritten' WHERE id='e7'`)
		exec(t, db, `DELETE FROM events WHERE id='e8'`)
	}
	defer func() { seedAfterScan = nil }()
	result, err := Seed(ctx, db, "events")
	if err != nil || !result.Seeded {
		t.Fatalf("seed: %+v %v", result, err)
	}
	if result.Commit <= 0 {
		t.Fatalf("seed commit time not reported: %+v", result)
	}
	requireExact(t, db, "events")
	if pending, _ = Pending(ctx, db); len(pending) != 0 {
		t.Fatalf("still pending: %v", pending)
	}
	// A completed seed is never overwritten.
	again, err := Seed(ctx, db, "events")
	if err != nil || !again.Seeded {
		t.Fatal(again, err)
	}
	requireExact(t, db, "events")
}

func TestSeedSkipsAResetBetweenScanAndWrite(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	fillLargeTable(t, db, 1034)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	seedAfterScan = func(string) {
		exec(t, db, `ALTER TABLE events ADD COLUMN extra TEXT`)
		if err := Install(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { seedAfterScan = nil }()
	result, err := Seed(ctx, db, "events")
	if err != nil || result.Seeded {
		t.Fatalf("stale snapshot seeded a reset counter: %+v %v", result, err)
	}
	if c := readCounter(t, db, "events"); c.baseBytes.Valid {
		t.Fatal("reset counter was seeded from an old column set")
	}
	seedAfterScan = nil
	if result, err = Seed(ctx, db, "events"); err != nil || !result.Seeded {
		t.Fatal(result, err)
	}
	requireExact(t, db, "events")
}

func TestSeedConcurrentWritersConverge(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	fillLargeTable(t, db, 5000)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				id := fmt.Sprintf("w%d-%d", w, i)
				if _, err := db.Exec(`INSERT INTO events VALUES(?,?)`, id, strings.Repeat("z", i%50)); err != nil {
					t.Error(err)
					return
				}
				if _, err := db.Exec(`DELETE FROM events WHERE id=?`, fmt.Sprintf("e%d", 1+(w*977+i)%5000)); err != nil {
					t.Error(err)
					return
				}
			}
		}(w)
	}
	result, err := Seed(ctx, db, "events")
	close(stop)
	wg.Wait()
	if err != nil || !result.Seeded {
		t.Fatalf("seed: %+v %v", result, err)
	}
	requireExact(t, db, "events")
}

func TestInstallRejectsUnaccountedTablesAndDropsMissingOnes(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	if err := InstallTable(ctx, db, "resource_access_edges"); err == nil {
		t.Fatal("derived table accepted for accounting")
	}
	exec(t, db, `CREATE TABLE series_points(id TEXT PRIMARY KEY,v TEXT)`)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	exec(t, db, `DROP TABLE series_points`)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_usage_counters WHERE table_name='series_points'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("dropped table counter remains: %d %v", n, err)
	}
}

// Install seeds only empty tables (an O(1) probe); any existing row leaves the
// table to the online seeder, so boot work does not depend on history size.
func TestInstallSeedsOnlyEmptyTables(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	exec(t, db, `CREATE TABLE events(id TEXT PRIMARY KEY,payload_json TEXT)`)
	exec(t, db, `CREATE TABLE documents(id TEXT PRIMARY KEY,title TEXT)`)
	exec(t, db, `INSERT INTO documents VALUES('d1','one row')`)
	if err := Install(ctx, db); err != nil {
		t.Fatal(err)
	}
	if c := readCounter(t, db, "events"); !c.baseBytes.Valid || c.baseBytes.Int64 != 0 {
		t.Fatalf("empty table not seeded at install: %+v", c)
	}
	if c := readCounter(t, db, "documents"); c.baseBytes.Valid {
		t.Fatalf("non-empty table seeded at install: %+v", c)
	}
	if result, err := Seed(ctx, db, "documents"); err != nil || !result.Seeded {
		t.Fatalf("seed: %+v %v", result, err)
	}
	requireExact(t, db, "documents")
	requireExact(t, db, "events")
}
