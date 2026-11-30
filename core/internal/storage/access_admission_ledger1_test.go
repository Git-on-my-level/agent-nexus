package storage

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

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
		`INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('card','dependent','card:private')`,
	} {
		_, err := db.Exec(q)
		scopeMust(t, err)
	}
	for _, table := range admissionLedger1Tables[:5] {
		if migration163Count(t, db, table.name, table.retired) == 0 {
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
	assertAdmissionLedger1Gone(t, db)
	checkVisibility(db)
	if got := ownerSnapshot(db); got != owners {
		t.Errorf("surviving owners changed: before=%s after=%s", owners, got)
	}
	if got := lifecycleSnapshot(db); got != lifecycle {
		t.Errorf("surviving lifecycle positions changed: before=%s after=%s", lifecycle, got)
	}

	// Remove and recreate the compact dependency, then move the private root
	// through an owner transfer. Both paths maintain only the surviving ledgers.
	_, err = db.Exec(`DELETE FROM resource_access_edges WHERE source_kind='card' AND source_id='dependent' AND target_ref='card:private'`)
	scopeMust(t, err)
	stranger := primitives.WithRequestAccessScope(ctx, primitives.AccessScope{ActorID: "stranger", PMActorID: "pm"})
	if !primitives.NewTestStore(db, root).CanAccessResource(stranger, "card", "dependent") {
		t.Fatal("deleting last compact dependency did not make the card public")
	}
	_, err = db.Exec(`INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('card','dependent','card:private')`)
	scopeMust(t, err)
	_, err = db.Exec(`UPDATE threads SET body_json='{"pm_actor_id":"stranger"}' WHERE id='private-thread'`)
	scopeMust(t, err)
	if !primitives.NewTestStore(db, root).CanAccessResource(stranger, "card", "dependent") {
		t.Fatal("owner transfer did not update surviving compact admission")
	}
	assertAdmissionLedger1Gone(t, db)
}

func TestMigration163ResumesAfterCommittedDelete(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db := mainHistoryDatabase(t, root, admissionLedger1Version-1)
	defer db.Close()
	// Repeated origins give the link table more than one deletion chunk, while
	// sharing a graph row keeps the setup small.
	_, err := db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<?)
		INSERT INTO resource_access_admission_links(origin,origin_id,parent_kind,parent_id,child_kind,child_id,ledger)
		SELECT 'exact',CAST(i AS TEXT),'card','parent','card','child',1 FROM n`, admissionLedger1Batch+1)
	scopeMust(t, err)

	index := slices.IndexFunc(migrations, func(m migration) bool { return m.Version == admissionLedger1Version })
	if index < 0 {
		t.Fatalf("missing migration %d", admissionLedger1Version)
	}
	m := migrations[index]
	interrupt := errors.New("stop after committed delete")
	checkpoint := m.BetweenChunks
	m.BetweenChunks = func(ctx context.Context, db *sql.DB) error {
		if err := checkpoint(ctx, db); err != nil {
			return err
		}
		if migration163Count(t, db, "resource_access_admission_links", "ledger=1") < admissionLedger1Batch+1 {
			return interrupt
		}
		return nil
	}
	if err := applyMigration(ctx, db, m); !errors.Is(err, interrupt) {
		t.Fatalf("migration did not stop between chunks: %v", err)
	}

	if remaining := migration163Count(t, db, "resource_access_admission_links", "ledger=1"); remaining != 1 {
		t.Fatalf("first chunk left %d retired links, want 1", remaining)
	}
	if graph := migration163Count(t, db, "resource_access_admission_graph", "ledger=1 AND contributions=?", admissionLedger1Batch+1); graph != 1 {
		t.Fatal("link deletion cascaded into the graph")
	}
	if recorded := migration163Count(t, db, "schema_migrations", "version=163"); recorded != 0 {
		t.Fatal("partially deleted ledger was recorded as retired")
	}

	scopeMust(t, db.Close())
	ws, err := InitializeWorkspace(ctx, root)
	scopeMust(t, err)
	defer ws.Close()
	assertAdmissionLedger1Gone(t, ws.DB())
	if recorded := migration163Count(t, ws.DB(), "schema_migrations", "version=163"); recorded != 1 {
		t.Fatal("resumed migration did not record retirement")
	}
}

func TestMigration163RejectsMissingCompactPath(t *testing.T) {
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
	if err := applyMigrations(context.Background(), db); err == nil || !strings.Contains(err.Error(), "compact admission links differ") {
		t.Fatalf("expected migration 163 to refuse the missing compact path, got %v", err)
	}
	if recorded := migration163Count(t, db, "schema_migrations", "version=163"); recorded != 0 {
		t.Fatal("migration recorded despite the missing compact path")
	}
}

func assertAdmissionLedger1Gone(t *testing.T, db *sql.DB) {
	t.Helper()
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
