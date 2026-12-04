package storage

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
)

func TestPrivateAccessMatcherWithoutAdmissionTables(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	db := ws.DB()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	dropAdmissionMatcherFixture(t, db)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := installPrivateAccessMatcher(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	owner := func(kind, id string, want bool) {
		t.Helper()
		var got bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ra_private_closure WHERE kind=? AND id=? AND owner='alice')`, kind, id).Scan(&got)
		if err != nil || got != want {
			t.Fatalf("%s:%s inherited=%t, want %t: %v", kind, id, got, want, err)
		}
	}
	exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES('root','private root','now','alice','{"pm_actor_id":"alice"}')`)
	exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES('public','public','now','alice','{}')`)
	insertEvent := `INSERT INTO events(id,handle,type,ts,actor_id,thread_id,payload_json) VALUES(?,?,'custom','2026-01-01T00:00:00Z','alice','public',?)`
	exec(insertEvent, "first", "first", `{"text":"See thread:private root before continuing"}`)
	exec(insertEvent, "second", "second", `{"ref":"event:first"}`)
	exec(insertEvent, "unrelated", "unrelated", `{"text":"unrelated"}`)
	owner("event", "first", true)
	owner("event", "second", true)
	owner("event", "unrelated", false)

	exec(`UPDATE events SET payload_json='{"refs":["thread:root","event:second"]}' WHERE id='first'`)
	owner("event", "first", true)
	owner("event", "second", true)
	// A cycle does not keep its former restriction when the root edge retracts.
	exec(`UPDATE events SET payload_json='{"ref":"event:second"}' WHERE id='first'`)
	owner("event", "first", false)
	owner("event", "second", false)
	owner("thread", "root", true)
	exec(`DELETE FROM threads WHERE id='root'`)
	owner("thread", "root", false)
}

func TestPrivateAccessLatePMStoreAndIndependentReadiness(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	readiness := func(roots, closure bool) {
		t.Helper()
		status, err := ReadPrivateAccessDropStatus(ctx, ws.Layout().RootDir)
		scopeMust(t, err)
		if status.RootsReady != roots || status.ClosureReady != closure || status.ScanReady != closure {
			t.Fatalf("unexpected readiness: %+v", status)
		}
	}
	readiness(false, false)
	for range 20 {
		var stage int
		scopeMust(t, ws.DB().QueryRow(`SELECT stage FROM ra_private_independent`).Scan(&stage))
		if stage == privateAccessScanSources {
			break
		}
		_, err := ws.MaintainPrivateAccessBatch(ctx)
		scopeMust(t, err)
	}
	readiness(true, false)
	drainPrivateAccessMatcher(t, ws, false)
	readiness(true, true)
	exec := func(query string) {
		t.Helper()
		_, err := ws.DB().ExecContext(ctx, query)
		scopeMust(t, err)
	}
	exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}')`)
	tx, err := ws.DB().BeginTx(ctx, nil)
	scopeMust(t, err)
	defer tx.Rollback()
	const pmSchema = `CREATE TABLE pm_records(kind TEXT,id TEXT,body BLOB,PRIMARY KEY(kind,id))`
	_, err = tx.ExecContext(ctx, pmSchema)
	scopeMust(t, err)
	scopeMust(t, resourceaccess.InstallPMAccess(ctx, tx, false))
	_, err = tx.ExecContext(ctx, `INSERT INTO pm_records VALUES('decision','id','{"ref":"thread:private"}')`)
	scopeMust(t, err)
	scopeMust(t, tx.Commit())
	check := func(want bool) {
		t.Helper()
		var got bool
		scopeMust(t, ws.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_closure
WHERE kind='pm' AND id='id' AND owner='owner')`).Scan(&got))
		if got != want {
			t.Fatalf("PM record restricted=%t want %t", got, want)
		}
	}
	check(true)
	exec(`UPDATE pm_records SET body='{}' WHERE id='id'`)
	check(false)
	exec(`UPDATE pm_records SET body='{"ref":"thread:private"}' WHERE id='id'`)
	check(true)
	exec(`DELETE FROM pm_records WHERE id='id'`)
	check(false)

	// A late import can supply PM rows before their writer is installed.
	drainPrivateAccessMatcher(t, ws, false)
	exec(`DROP TABLE pm_records; ` + pmSchema + `;
INSERT INTO pm_records VALUES('decision','id','{"ref":"thread:private"}');`)
	status, err := ReadPrivateAccessDropStatus(ctx, ws.Layout().RootDir)
	scopeMust(t, err)
	if status.ScanReady {
		t.Fatal("scan reported ready before the imported PM rows were checked")
	}
	drainPrivateAccessMatcher(t, ws, false)
	readiness(true, true)
	check(true)
}

func dropAdmissionMatcherFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.Query(`SELECT type,name,sql FROM sqlite_schema
WHERE (type='trigger' OR type='table') AND sql IS NOT NULL ORDER BY type DESC,name`)
	if err != nil {
		t.Fatal(err)
	}
	var drops []string
	for rows.Next() {
		var kind, name, program string
		if err := rows.Scan(&kind, &name, &program); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		if kind == "table" {
			program = name
		}
		if strings.Contains(program, "resource_access_admission_") {
			drops = append(drops, "DROP "+kind+" IF EXISTS "+quoteSQLiteIdent(name))
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	for _, drop := range drops {
		if _, err := db.Exec(drop); err != nil {
			t.Fatalf("%s: %v", drop, err)
		}
	}
}

func TestPrivateAccessIndependentScanResumesWithoutAdmission(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	exec := func(query string) {
		t.Helper()
		_, err := ws.DB().ExecContext(ctx, query)
		scopeMust(t, err)
	}
	exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES
('protected','protected','now','alice','{}'),('public','public','now','alice','{}')`)
	exec(`INSERT INTO events(id,handle,type,ts,actor_id,thread_id,payload_json) VALUES
('prior','prior','custom','2026-01-01T00:00:00Z','alice','public','{"ref":"thread:late alias"}'),
('parent','parent','custom','2026-01-01T00:00:00Z','alice','public','{"ref":"event:prior"}')`)
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	dropAdmissionMatcherFixture(t, ws.DB())
	for i := 0; i < 5; i++ {
		_, err := ws.MaintainPrivateAccessBatch(ctx)
		scopeMust(t, err)
	}
	// Finish from the durable stage using a new workspace worker handle.
	resumed := &Workspace{db: ws.DB()}
	var enabled bool
	scopeMust(t, resumed.DB().QueryRow(`SELECT enabled FROM ra_private_independent`).Scan(&enabled))
	if !enabled {
		t.Fatal("independent writer was not enabled")
	}
	drainPrivateAccessMatcher(t, resumed, false)
	exec(`UPDATE threads SET body_json='{"pm_actor_id":"alice"}' WHERE id='protected'`)
	exec(`INSERT INTO resource_handle_aliases(resource_type,resource_id,alias_handle,canonical_handle,created_at,created_by,reason)
VALUES('thread','protected','late alias','protected','now','alice','')`)
	drainPrivateAccessMatcher(t, resumed, false)
	assert := func(want int) {
		t.Helper()
		var count int
		scopeMust(t, ws.DB().QueryRow(`SELECT count(*) FROM ra_private_closure WHERE kind='event' AND owner='alice'`).Scan(&count))
		if count != want {
			t.Fatalf("event labels %d, want %d", count, want)
		}
	}
	assert(2)
	exec(`DELETE FROM resource_handle_aliases WHERE alias_handle='late alias'`)
	drainPrivateAccessMatcher(t, resumed, false)
	assert(0)
	var stale int
	scopeMust(t, ws.DB().QueryRow(`SELECT count(*) FROM ra_private_matches m WHERE NOT EXISTS(
SELECT 1 FROM ra_private_closure c WHERE (c.kind,c.id)=(m.target_kind,m.target_id))`).Scan(&stale))
	if stale != 0 {
		t.Fatalf("retired spellings retain %d edges", stale)
	}
}

func drainPrivateAccessMatcher(t *testing.T, ws *Workspace, provenance bool) {
	t.Helper()
	ctx := context.Background()
	if provenance {
		for range 1000 {
			done, err := ws.MaintainPrivateAccessProvenanceBatch(ctx)
			scopeMust(t, err)
			if done {
				break
			}
		}
	}
	for range 1000 {
		done, err := ws.MaintainPrivateAccessBatch(ctx)
		scopeMust(t, err)
		if done {
			return
		}
	}
	t.Fatal("private access scan did not finish")
}

func TestPrivateAccessRevisionParentRename(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	drainPrivateAccessMatcher(t, ws, false)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := ws.DB().ExecContext(ctx, query, args...)
		scopeMust(t, err)
	}
	exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('root','root','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO cards(id,handle,title,column_key,refs_json,created_at,created_by,updated_at,updated_by)
VALUES('c','old-card','Card','ready','["thread:root"]','now','owner','now','owner');
INSERT INTO card_revisions(revision_id,card_id,revision_number,artifact_id,created_at,created_by)
VALUES('cr','c',1,'ca','now','owner');
INSERT INTO documents(id,handle,title,head_revision_id,head_revision_number,refs_json,created_at,created_by,updated_at,updated_by)
VALUES('d','old-document','Document','dr',1,'["thread:root"]','now','owner','now','owner');
INSERT INTO document_revisions(revision_id,document_id,revision_number,artifact_id,created_at,created_by)
VALUES('dr','d',1,'da','now','owner');`)
	insert := func(id, ref string) {
		t.Helper()
		exec(`INSERT INTO events(id,handle,type,ts,actor_id,payload_json)
VALUES(?,?,'custom','2026-01-01T00:00:00Z','owner',json_object('ref',?))`, id, id, ref)
	}
	check := func(id string, want bool) {
		t.Helper()
		var got bool
		scopeMust(t, ws.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='event' AND id=? AND owner='owner')`, id).Scan(&got))
		if got != want {
			t.Fatalf("event %s: restricted=%t want %t", id, got, want)
		}
	}
	for _, kind := range []string{"card", "document"} {
		insert(kind+"-old", kind+"_revision:old-"+kind+"-r1")
		insert(kind+"-prior", kind+"_revision:new-"+kind+"-r1")
	}
	drainPrivateAccessMatcher(t, ws, false)
	for _, kind := range []string{"card", "document"} {
		check(kind+"-old", true)
		check(kind+"-prior", false)
		exec("UPDATE "+kind+"s SET handle=?", "new-"+kind)
		insert(kind+"-written", kind+"_revision:new-"+kind+"-r1")
		check(kind+"-written", true)
	}
	drainPrivateAccessMatcher(t, ws, false)
	for _, kind := range []string{"card", "document"} {
		check(kind+"-old", false)
		check(kind+"-prior", true)
	}
}

func TestPrivateAccessPreparedDraftUpgradesMatcherAndRescans(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	drainPrivateAccessMatcher(t, ws, false)
	exec := func(query string) {
		t.Helper()
		_, err := ws.DB().ExecContext(ctx, query)
		scopeMust(t, err)
	}
	for _, name := range append(privateAccessSeriesMatcherTriggers(), privateAccessRevisionParentTriggers()[1:]...) {
		exec("DROP TRIGGER " + quoteSQLiteIdent(strings.Fields(name)[2]))
	}
	exec(`DROP VIEW ra_private_republish_revision;
INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO series_labels(series,labels) VALUES('draft','{}');
INSERT INTO series_daily(series,labels,day,n,last_ts,last_state) VALUES('draft','{}',0,1,1,'thread:private');`)
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	var stage int
	scopeMust(t, ws.DB().QueryRow(`SELECT stage FROM ra_private_independent`).Scan(&stage))
	if stage != privateAccessScanReset {
		t.Fatalf("upgraded matcher did not rewind its old cursor: stage=%d", stage)
	}
	drainPrivateAccessMatcher(t, ws, false)
	var repaired bool
	scopeMust(t, ws.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_closure
WHERE kind='series' AND id=json_array('draft','{}') AND owner='owner')`).Scan(&repaired))
	if !repaired {
		t.Fatal("the old draft's series contribution was not recovered")
	}
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	status, err := ReadPrivateAccessDropStatus(ctx, ws.Layout().RootDir)
	scopeMust(t, err)
	if !status.ScanReady {
		t.Fatal("idempotent startup reset the repaired scan")
	}
}
