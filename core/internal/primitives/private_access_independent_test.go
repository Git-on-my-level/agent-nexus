package primitives

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestPrivateAccessSettledSelectorWithoutLegacyTables(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	privateAccessExec(t, ws, `INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private project','now','owner','{"pm_actor_id":"owner"}')`)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	for _, test := range []struct{ actor, value string }{
		{"stranger", "thread:private"},
		{"stranger", "Read **thread:private project** today"},
		{"stranger", "Read **thread:private project-X** today"},
		{"owner", "thread:private"},
	} {
		legacy := WithRequestAccessScope(ctx, AccessScope{ActorID: test.actor})
		private := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: test.actor})
		want := store.CheckResourceValues(legacy, test.value)
		privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
		got := store.CheckResourceValues(private, test.value)
		if !errors.Is(got, want) {
			t.Fatalf("selector %s as %s: want %v, got %v", test.value, test.actor, want, got)
		}
	}
	privateAccessExec(t, ws, `DROP TABLE resource_access_admission_spellings;
DROP TABLE resource_access_admission_owners;`)
	denied := WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "stranger"})
	if err := store.CheckResourceValues(denied, "Read **thread:private project** today"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("standalone selector escaped the independent proof: %v", err)
	}
}

func TestPrivateAccessIndependentRandomizedWriteParity(t *testing.T) {
	ctx := context.Background()
	open := func() *storage.Workspace {
		t.Helper()
		ws := privateaccessfixture.Open(ctx, t)
		if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
			t.Fatal(err)
		}
		privateAccessDrain(t, ws)
		return ws
	}
	legacy, independent := open(), open()
	privateaccessfixture.Prepare(t, independent)
	privateAccessDrain(t, independent)
	write := func(query string, args ...any) {
		t.Helper()
		privateAccessExec(t, legacy, query, args...)
		privateAccessExec(t, independent, query, args...)
	}
	write(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json) VALUES
('root','root','now','owner','{"pm_actor_id":"owner"}'),
('other','other','now','other','{"pm_actor_id":"other"}')`)
	const alias = `INSERT INTO resource_handle_aliases(id,resource_type,resource_id,alias_handle,canonical_handle,created_at)
VALUES('alias','thread','root','late alias','root','now') ON CONFLICT DO NOTHING`
	for i := range 8 {
		id := fmt.Sprint("event-", i)
		write(`INSERT INTO events(id,handle,type,ts,actor_id,payload_json)
VALUES(?,?,'custom','2026-01-01T00:00:00Z','owner','{}')`, id, id)
	}
	rng := rand.New(rand.NewSource(596))
	var last []string
	for step := range 24 {
		switch rng.Intn(5) {
		case 0:
			write(alias)
		case 1:
			write(`DELETE FROM resource_handle_aliases WHERE id='alias'`)
		case 2:
			owners := []any{"", "owner", "other", 17}
			write(`UPDATE threads SET body_json=json_object('pm_actor_id',?) WHERE id='root'`, owners[rng.Intn(len(owners))])
		default:
			n := rng.Intn(8)
			id := fmt.Sprint("event-", n)
			refs := []string{"", "thread:root", "thread:other", "See **thread:late alias** today", fmt.Sprint("event-", (n+1)%8)}
			write(`UPDATE events SET payload_json=json_object('ref',?) WHERE id=?`, refs[rng.Intn(len(refs))], id)
		}
		privateAccessDrain(t, legacy)
		privateAccessDrain(t, independent)
		for _, table := range []string{"roots", "closure"} {
			want := privateAccessParityRows(t, legacy, table)
			got := privateAccessParityRows(t, independent, table)
			if table == "closure" {
				last = got
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("step %d %s: independent=%v, legacy=%v", step, table, got, want)
			}
		}
	}
	if len(last) == 0 {
		t.Fatal("randomized fixture must retain a restricted vertex")
	}
	privateAccessExec(t, independent, `UPDATE ra_private_control SET mode='compare'`)
	if err := independent.VerifyPrivateAccessLegacyParity(ctx); err != nil {
		t.Fatal(err)
	}
	var verified bool
	if err := independent.DB().QueryRow(`SELECT legacy_parity_epoch=(SELECT version FROM resource_access_epoch)
FROM ra_private_independent`).Scan(&verified); err != nil || !verified {
		t.Fatalf("parity readiness was not recorded: %v", err)
	}
	privateAccessExec(t, independent, `UPDATE threads SET body_json='{"pm_actor_id":"new-owner"}' WHERE id='root'`)
	if err := independent.DB().QueryRow(`SELECT legacy_parity_epoch=(SELECT version FROM resource_access_epoch)
FROM ra_private_independent`).Scan(&verified); err != nil || verified {
		t.Fatalf("parity readiness survived an authorization change: %v", err)
	}
}

func privateAccessParityRows(t *testing.T, ws *storage.Workspace, table string) []string {
	t.Helper()
	rows, err := ws.DB().Query(`SELECT json_array(kind,id,unconditional,owner) FROM ra_private_` + table +
		` ORDER BY kind,id,unconditional,owner`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPrivateAccessIndependentSeriesSources(t *testing.T) {
	for _, source := range []struct{ table, columns, values, state string }{
		{"series_points", "ts,state,received_day", "1,?,0", "state"},
		{"series_daily", "day,n,last_ts,last_state", "0,1,1,?", "last_state"},
		{"series_live_daily", "day,n,last_ts,last_state", "0,1,1,?", "last_state"},
	} {
		t.Run(source.table, func(t *testing.T) {
			ctx := context.Background()
			ws := privateaccessfixture.Open(ctx, t)
			if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
				t.Fatal(err)
			}
			exec := func(stmt string, args ...any) { t.Helper(); privateAccessExec(t, ws, stmt, args...) }
			exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('root','root','now','owner','{"pm_actor_id":"owner"}')`)
			if source.table == "series_points" {
				// Exercise raw points independently of the rollup's duplicate contribution.
				exec("DROP TRIGGER series_points_daily_insert")
			}
			insert := "INSERT INTO " + source.table + "(series,labels," + source.columns + ") VALUES(?,'{}'," + source.values + ")"
			for _, name := range []string{"before", "after", "updated"} {
				exec("INSERT INTO series_labels(series,labels) VALUES(?,'{}')", name)
			}
			exec(insert, "before", "thread:root")
			privateAccessDrain(t, ws)
			privateaccessfixture.Prepare(t, ws)
			privateAccessDrain(t, ws)
			check := func(name string, want bool) {
				t.Helper()
				for _, index := range []string{"ra_private_closure", "resource_access_admission_owners"} {
					var got bool
					err := ws.DB().QueryRow("SELECT EXISTS(SELECT 1 FROM "+index+
						" WHERE kind='series' AND id=json_array(?,'{}') AND owner='owner')", name).Scan(&got)
					if err != nil || got != want {
						t.Fatalf("%s %s: restricted=%t want %t: %v", index, name, got, want, err)
					}
				}
			}
			check("before", true)
			exec(insert, "after", "thread:root")
			check("after", true)
			exec(insert, "updated", "public")
			check("updated", false)
			exec("UPDATE " + source.table + " SET " + source.state + "='thread:root' WHERE series='updated'")
			check("updated", true)
			exec("DELETE FROM " + source.table + " WHERE series='after'")
			check("after", true)
			exec("DELETE FROM series_labels WHERE series='after'")
			exec("DELETE FROM resource_access_series_refs WHERE series='after'")
			check("after", false)
		})
	}
}
