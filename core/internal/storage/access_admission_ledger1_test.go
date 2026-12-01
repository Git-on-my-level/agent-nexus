package storage

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func TestMigration163PreservesAdmission(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, admissionLedger1Version-1)
	defer db.Close()

	// The private card has structural ownership. A second card inherits it only
	// via a compact edge. A third card stays public. Archived routing exercises
	// the same ownership facts through its separate materialization.
	for _, q := range []string{
		`INSERT INTO threads(id,updated_at,updated_by,body_json) VALUES('private-thread','now','owner','{"pm_actor_id":"owner"}'),('public-thread','now','owner','{}'),('dependent-thread','now','owner','{}')`,
		`INSERT INTO cards(id,title,summary,column_key,thread_id,created_at,created_by,updated_at,updated_by,archived_at) VALUES
			('private','Private','','ready','private-thread','now','owner','now','owner','now'),
			('public','Public','','ready','public-thread','now','owner','now','owner','now'),
			('dependent','Dependent','','ready','dependent-thread','now','owner','now','owner','now')`,
		`INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('card','dependent','card:private'),('card','graph-only','card:private')`,
		`INSERT INTO resource_access_admission_rebuild VALUES(1,'thread','private-thread')`,
	} {
		_, err := db.Exec(q)
		scopeMust(t, err)
	}
	var retiredCounts []int
	for _, table := range admissionLedger1Tables {
		count := migration163Count(t, db, table.name, table.retired)
		retiredCounts = append(retiredCounts, count)
		if count == 0 {
			t.Fatalf("pre-163 fixture lacks retired rows in %s", table.name)
		}
	}
	if migration163Count(t, db, "resource_access_admission_links", "ledger=1") !=
		migration163Count(t, db, "resource_access_admission_links", "ledger=2") {
		t.Fatal("pre-163 fixture lacks duplicate links")
	}

	checkVisibility := func(db *sql.DB) {
		t.Helper()
		store := primitives.NewTestStore(db, root)
		for _, actor := range []string{"owner", "pm", "stranger"} {
			scope := primitives.WithRequestAccessScope(ctx, primitives.AccessScope{ActorID: actor, PMActorID: "pm"})
			for _, card := range []string{"private", "public", "dependent"} {
				want := actor != "stranger" || card == "public"
				if got := store.CanAccessResource(scope, "card", card); got != want {
					t.Errorf("%s visibility of %s = %v, want %v", actor, card, got, want)
				}
			}
		}
	}
	ownerSnapshot := func(db *sql.DB) string {
		t.Helper()
		var result string
		scopeMust(t, db.QueryRow(`SELECT json_group_array(json_array(ledger,kind,id,unconditional,owner,roots))
			FROM (SELECT * FROM resource_access_admission_owners WHERE ledger IN (-1,2) ORDER BY ledger,kind,id,unconditional,owner)`).Scan(&result))
		return result
	}
	lifecycleSnapshot := func(db *sql.DB) string {
		t.Helper()
		var result string
		scopeMust(t, db.QueryRow(`SELECT json_group_array(json_array(ledger,id,availability,owner))
			FROM (SELECT * FROM work_lifecycle_positions WHERE ledger IN (-1,2) ORDER BY ledger,id)`).Scan(&result))
		return result
	}
	checkVisibility(db)
	owners, lifecycle := ownerSnapshot(db), lifecycleSnapshot(db)

	scopeMust(t, db.Close())
	ws, err := InitializeWorkspace(ctx, root)
	scopeMust(t, err)
	defer ws.Close()
	db = ws.DB()
	for i, table := range admissionLedger1Tables {
		if got := migration163Count(t, db, table.name, table.retired); got != retiredCounts[i] {
			t.Errorf("startup changed the retired row count for %s: got %d, want %d", table.name, got, retiredCounts[i])
		}
	}
	checkSurvivingAdmission := func() {
		t.Helper()
		checkVisibility(db)
		if got := ownerSnapshot(db); got != owners {
			t.Errorf("surviving owners changed: before=%s after=%s", owners, got)
		}
		if got := lifecycleSnapshot(db); got != lifecycle {
			t.Errorf("surviving lifecycle positions changed: before=%s after=%s", lifecycle, got)
		}
	}
	checkSurvivingAdmission()

	done, err := maintainAdmissionLedger1Batch(ctx, db)
	scopeMust(t, err)
	if done {
		t.Fatal("cleanup completed before exercising live writes")
	}

	// The first chunk leaves graph and root memberships behind. Live writes
	// must ignore stale graph edges when removing the last active spelling.
	exec := func(q string) {
		t.Helper()
		_, err := db.Exec(q)
		scopeMust(t, err)
	}
	exec(`DELETE FROM resource_access_edges WHERE source_kind='card' AND source_id IN ('graph-only','dependent') AND target_ref='card:private'`)
	if n := migration163Count(t, db, "resource_access_admission_graph", "ledger=1 AND child_id='graph-only'"); n != 1 {
		t.Fatal("live deletion changed the retired graph")
	}
	if n := migration163Count(t, db, "resource_access_admission_spellings", "origin='vertex' AND id='graph-only'"); n != 0 {
		t.Fatal("retired graph kept the spelling of a removed vertex")
	}
	stranger := primitives.WithRequestAccessScope(ctx, primitives.AccessScope{ActorID: "stranger", PMActorID: "pm"})
	store := primitives.NewTestStore(db, root)
	if !store.CanAccessResource(stranger, "card", "dependent") {
		t.Fatal("deleting last compact dependency did not make the card public")
	}
	exec(`INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('card','dependent','card:private'),('card','graph-only','card:private')`)
	exec(`UPDATE threads SET body_json='{"pm_actor_id":"stranger"}' WHERE id='private-thread'`)
	if !store.CanAccessResource(stranger, "card", "dependent") {
		t.Fatal("owner transfer did not update surviving compact admission")
	}
	if n := migration163Count(t, db, "resource_access_admission_owners", "ledger=1 AND owner='stranger'"); n != 0 {
		t.Fatal("root transfer changed the retired owners")
	}
	exec(`UPDATE threads SET body_json='{"pm_actor_id":"owner"}' WHERE id='private-thread'`)
	for i, table := range admissionLedger1Tables[1:] {
		if got := migration163Count(t, db, table.name, table.retired); got != retiredCounts[i+1] {
			t.Errorf("live writes touched retired rows in %s: got %d, want %d", table.name, got, retiredCounts[i+1])
		}
	}
	checkSurvivingAdmission()
	drainAdmissionLedger1Maintenance(t, db)
	assertAdmissionLedger1Gone(t, db)
	assertCompactAdmissionLedgerMatches(t, db, true)
	checkSurvivingAdmission()
}

func TestAdmissionLedger1MaintenanceResumesAfterRestart(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, admissionLedger1Version-1)
	defer db.Close()
	// Stable rows sort before the retired batch. A reset cursor would revisit
	// them after reopening and leave more retired rows in the second chunk.
	const retained = 1000
	_, err := db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
		INSERT INTO resource_access_admission_links(origin,origin_id,parent_kind,parent_id,child_kind,child_id,ledger)
		SELECT 'exact',CAST(i AS TEXT),'card','parent','card','child',1 FROM n
		UNION ALL SELECT 'comment',CAST(i AS TEXT),'card','parent','card','child',0 FROM n WHERE i<=?`, admissionLedger1Batch+1, retained)
	scopeMust(t, err)
	scopeMust(t, applyMigrations(ctx, db))
	done, err := maintainAdmissionLedger1Batch(ctx, db)
	scopeMust(t, err)
	if done {
		t.Fatal("first chunk finished the whole job")
	}
	if remaining := migration163Count(t, db, "resource_access_admission_links", "ledger=1"); remaining != retained+1 {
		t.Fatalf("first chunk left %d retired links, want %d", remaining, retained+1)
	}
	if graph := migration163Count(t, db, "resource_access_admission_graph", "ledger=1 AND contributions=?", admissionLedger1Batch+1); graph != 1 {
		t.Fatal("link deletion cascaded into the graph")
	}
	var cursor string
	scopeMust(t, db.QueryRow(`SELECT k2 FROM `+admissionLedger1State+` WHERE phase=0`).Scan(&cursor))
	scopeMust(t, db.Close())

	ws, err := InitializeWorkspace(ctx, root)
	scopeMust(t, err)
	defer ws.Close()
	var reopenedCursor string
	scopeMust(t, ws.DB().QueryRow(`SELECT k2 FROM `+admissionLedger1State+` WHERE phase=0`).Scan(&reopenedCursor))
	if reopenedCursor != cursor {
		t.Fatalf("restart lost the cursor: before=%q after=%q", cursor, reopenedCursor)
	}
	_, err = maintainAdmissionLedger1Batch(ctx, ws.DB())
	scopeMust(t, err)
	if remaining := migration163Count(t, ws.DB(), "resource_access_admission_links", "ledger=1"); remaining != 0 {
		t.Fatalf("resumed chunk left %d retired links", remaining)
	}
	jobCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	RunAdmissionLedger1Maintenance(jobCtx, ws.DB(), func() {
		t.Error("retirement worker reported a failed batch")
	})
	assertAdmissionLedger1Gone(t, ws.DB())
	assertCompactAdmissionLedgerMatches(t, ws.DB(), true)
	if n := migration163Count(t, ws.DB(), "resource_access_admission_links", "ledger=0"); n != retained {
		t.Fatalf("cleanup changed the structural links: got %d, want %d", n, retained)
	}
}

func TestAdmissionLedger1MaintenancePreservesMissingCompactPath(t *testing.T) {
	db := mainHistoryDatabase(t, t.TempDir(), admissionLedger1Version-1)
	defer db.Close()
	for _, q := range []string{
		`INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('wakeup','historical-child','wakeup:historical-parent')`,
		`INSERT INTO resource_access_admission_keys(origin,origin_id,kind,id,ref,navigation,atom,published)
			VALUES('historical_wakeup','historical-parent','wakeup','historical-parent','historical-parent',1,
				unhex(anx_resource_atom_key(CAST('wakeup:historical-parent' AS BLOB))),0)`,
		`DELETE FROM resource_access_admission_links WHERE origin='compact' AND child_id='historical-child'`,
	} {
		_, err := db.Exec(q)
		scopeMust(t, err)
	}
	// Startup succeeds even with drift in the serving projection. The online
	// historical repair cannot introduce a missing dependency.
	scopeMust(t, applyMigrations(context.Background(), db))
	drainAdmissionLedger1Maintenance(t, db)
	assertAdmissionLedger1Gone(t, db)
	assertCompactAdmissionLedgerMatches(t, db, false)
	if n := migration163Count(t, db, "resource_access_admission_graph", "ledger=2 AND child_id='historical-child'"); n != 0 {
		t.Fatal("maintenance inserted a new compact graph path")
	}
}

func drainAdmissionLedger1Maintenance(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for {
		done, err := maintainAdmissionLedger1Batch(ctx, db)
		scopeMust(t, err)
		if done {
			return
		}
	}
}

func assertCompactAdmissionLedgerMatches(t *testing.T, db *sql.DB, want bool) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	scopeMust(t, err)
	defer tx.Rollback()
	got, err := admissionLedgerMatches(ctx, tx, "compact", 2)
	scopeMust(t, err)
	if got != want {
		t.Fatalf("compact admission matches derivation = %v, want %v", got, want)
	}
}

func assertAdmissionLedger1Gone(t *testing.T, db *sql.DB) {
	t.Helper()
	if active, err := sqliteTableExists(context.Background(), db, admissionLedger1State); err != nil || active {
		t.Fatalf("retirement state still present: active=%v err=%v", active, err)
	}
	for _, table := range admissionLedger1Tables {
		if remaining := migration163Count(t, db, table.name, table.retired); remaining != 0 {
			t.Errorf("%s contains %d retired rows", table.name, remaining)
		}
	}
	if n := migration163Count(t, db, "sqlite_schema", "type='trigger' AND name GLOB 'admission_exact_*'"); n != 0 {
		t.Errorf("found %d retired exact triggers", n)
	}
}

func migration163Count(t *testing.T, db *sql.DB, table, where string, args ...any) int {
	t.Helper()
	var n int
	scopeMust(t, db.QueryRow(`SELECT count(*) FROM `+table+` WHERE `+where, args...).Scan(&n))
	return n
}

// A drifted trigger must fail migration 163 and leave the pre-163 schema intact.
func TestMigration163RejectsDriftedTriggerRewrite(t *testing.T) {
	ctx := context.Background()
	db := mainHistoryDatabase(t, t.TempDir(), admissionLedger1Version-1)
	defer db.Close()
	var program string
	scopeMust(t, db.QueryRow(`SELECT sql FROM sqlite_schema WHERE type='trigger' AND name='admission_key_delete'`).Scan(&program))
	drifted := strings.Replace(program, "AND via_id=OLD.key_id", "AND OLD.key_id=via_id", 1)
	if drifted == program {
		t.Fatal("fixture: admission_key_delete lacks the expected predicate")
	}
	_, err := db.Exec(`DROP TRIGGER admission_key_delete`)
	scopeMust(t, err)
	_, err = db.Exec(drifted)
	scopeMust(t, err)

	err = applyMigrations(ctx, db)
	if err == nil || !strings.Contains(err.Error(), "trigger admission_key_delete does not contain") {
		t.Fatalf("migration 163 error = %v, want a drifted-rewrite failure", err)
	}
	if n := migration163Count(t, db, "sqlite_schema", "type='trigger' AND name='admission_exact_insert'"); n != 1 {
		t.Fatal("failed migration 163 did not roll back its trigger changes")
	}
	if n := migration163Count(t, db, "schema_migrations", "version=?", admissionLedger1Version); n != 0 {
		t.Fatal("failed migration 163 was recorded")
	}
}

func TestRequireTriggerRewrite(t *testing.T) {
	got, err := requireTriggerRewrite("t", "A BEGIN B BEGIN", " BEGIN ", " WHEN x BEGIN ")
	scopeMust(t, err)
	if got != "A WHEN x BEGIN B BEGIN" {
		t.Fatalf("rewrite = %q", got)
	}
	if _, err := requireTriggerRewrite("t", "no match", " BEGIN ", "x"); err == nil {
		t.Fatal("missing pattern did not fail")
	}
}

func TestGuardTriggerWhenKeepsExistingCondition(t *testing.T) {
	got, err := guardTriggerWhen("t", "CREATE TRIGGER t AFTER DELETE ON x WHEN OLD.a=1 OR OLD.b=2 BEGIN SELECT CASE WHEN 1 THEN 2 END; END", "OLD.ledger<>1")
	scopeMust(t, err)
	if want := "CREATE TRIGGER t AFTER DELETE ON x WHEN OLD.ledger<>1 AND (OLD.a=1 OR OLD.b=2) BEGIN SELECT CASE WHEN 1 THEN 2 END; END"; got != want {
		t.Fatalf("guard = %q", got)
	}
	got, err = guardTriggerWhen("t", "CREATE TRIGGER t AFTER DELETE ON x BEGIN SELECT 1; END", "OLD.ledger<>1")
	scopeMust(t, err)
	if want := "CREATE TRIGGER t AFTER DELETE ON x WHEN OLD.ledger<>1 BEGIN SELECT 1; END"; got != want {
		t.Fatalf("guard = %q", got)
	}
	if _, err := guardTriggerWhen("t", "no body", "g"); err == nil {
		t.Fatal("missing BEGIN did not fail")
	}
}

func TestAdmissionTriggerAlreadyRetired(t *testing.T) {
	filtered := "CREATE TRIGGER r AFTER DELETE ON resource_access_admission_roots BEGIN DELETE FROM s WHERE NOT EXISTS(SELECT 1 FROM resource_access_admission_graph WHERE ledger IN (0,2) AND parent_kind=OLD.kind); END"
	if !admissionTriggerAlreadyRetired("r", filtered, "") {
		t.Fatal("ledger-filtered trigger was not treated as retired")
	}
	if admissionTriggerAlreadyRetired("r", strings.Replace(filtered, "WHERE ledger IN (0,2) AND parent_kind=", "WHERE parent_kind=", 1), "") {
		t.Fatal("unfiltered graph read was treated as retired")
	}
	if admissionTriggerAlreadyRetired("r", filtered, "OLD.ledger<>1") {
		t.Fatal("unguarded cascade was treated as retired")
	}
	guarded, err := guardTriggerWhen("r", filtered, "OLD.ledger<>1")
	scopeMust(t, err)
	if !admissionTriggerAlreadyRetired("r", guarded, "OLD.ledger<>1") {
		t.Fatal("guarded cascade was not treated as retired")
	}
	if admissionTriggerAlreadyRetired("admission_key_delete", "CREATE TRIGGER k AFTER DELETE ON x BEGIN DELETE FROM y WHERE origin='compact' AND via_id=OLD.key_id; END", "") {
		t.Fatal("unrewritten key cascade was treated as retired")
	}
	if admissionTriggerAlreadyRetired("b", "CREATE TRIGGER b AFTER INSERT ON x BEGIN INSERT INTO y SELECT 1 FROM resource_access_admission_rebuild; END", "") {
		t.Fatal("unfiltered rebuild read was treated as retired")
	}
}
