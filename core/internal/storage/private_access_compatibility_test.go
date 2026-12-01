package storage

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"
)

type releaseASchemaObject struct {
	kind, name, table, ddl string
}

func releaseASchema(t *testing.T, db *sql.DB, releaseA bool) []releaseASchemaObject {
	t.Helper()
	rows, err := db.Query(`SELECT type,name,tbl_name,sql FROM sqlite_schema WHERE sql IS NOT NULL
AND (name GLOB 'ra_private_*')=? ORDER BY type,name`, releaseA)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var objects []releaseASchemaObject
	for rows.Next() {
		var object releaseASchemaObject
		if err := rows.Scan(&object.kind, &object.name, &object.table, &object.ddl); err != nil {
			t.Fatal(err)
		}
		objects = append(objects, object)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return objects
}

func TestPrivateAccessReleaseAdditiveOldLoaderCompatibility(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	root := ws.Layout().RootDir
	// The fenced loader is the strictest pre-release loader: it rejects
	// every unknown authority-ledger version before serving.
	if err := ws.InstallScopeFormatFence(ctx); err != nil {
		t.Fatal(err)
	}
	old := releaseASchema(t, ws.DB(), false)
	var oldDigest string
	if err := ws.DB().QueryRow(`SELECT ledger_digest FROM scope_format_state`).Scan(&oldDigest); err != nil {
		t.Fatal(err)
	}
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	if got := releaseASchema(t, ws.DB(), false); !reflect.DeepEqual(got, old) {
		t.Fatal("Release A changed an existing schema object or trigger")
	}
	newSchema := releaseASchema(t, ws.DB(), true)
	if len(newSchema) == 0 {
		t.Fatal("missing Release A schema")
	}
	for _, object := range newSchema {
		if strings.Contains(object.ddl, "anx_private_access_compare") {
			t.Fatalf("%s depends on a new SQL function during downgrade", object.name)
		}
		switch object.kind {
		case "table", "index", "trigger":
			if !strings.HasPrefix(object.ddl, "CREATE ") {
				t.Fatalf("%s does not use additive DDL", object.name)
			}
		default:
			t.Fatalf("unexpected schema type %s", object.kind)
		}
	}
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	// InitializeWorkspace still takes the pre-release path. It ignores the
	// additive journal and leaves the strict authority digest byte-identical.
	prior, err := InitializeWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer prior.Close()
	var digest string
	if err := prior.DB().QueryRow(`SELECT ledger_digest FROM scope_format_state`).Scan(&digest); err != nil || digest != oldDigest {
		t.Fatalf("prior loader changed the authority ledger: %v", err)
	}
	if _, err := prior.DB().Exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('rollback-thread','rollback-thread','now','owner','{"pm_actor_id":"owner"}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := prior.DB().Exec(`INSERT INTO events(id,handle,type,ts,actor_id,payload_json)
VALUES('rollback-event','rollback-event','custom','2026-01-01T00:00:00Z','owner','{"ref":"thread:rollback-thread"}')`); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := prior.DB().QueryRow(`SELECT owner FROM resource_access_admission_owners
WHERE ledger=2 AND kind='event' AND id='rollback-event'`).Scan(&owner); err != nil || owner != "owner" {
		t.Fatalf("prior access writer owner=%q: %v", owner, err)
	}
	if got := releaseASchema(t, prior.DB(), false); !reflect.DeepEqual(got, old) {
		t.Fatal("old definitions changed after pre-release reopen and write")
	}
}
