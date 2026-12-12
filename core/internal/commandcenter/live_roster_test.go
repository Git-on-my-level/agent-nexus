package commandcenter_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	cc "agent-nexus-core/internal/commandcenter"
	"agent-nexus-core/internal/primitives"
)

// An alternate source exercises the original multi-query enrichment path.
type separateSource struct{ cc.SQLIdentities }

func TestLiveRosterRevisions(t *testing.T) {
	s := fixture(t)
	s.DB.SetMaxOpenConns(1)
	old := cc.NewStore(s.DB, separateSource{cc.SQLIdentities{DB: s.DB}})
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ids := []string{"a", "a", "unknown"}
	read := func(store *cc.Store, page bool) []cc.Summary {
		var rows []cc.Summary
		var err error
		if page {
			var count int
			rows, count, err = store.RecipientRosterPage(ctx, now, 1, "")
			if count != len(rows) {
				t.Fatalf("count %d", count)
			}
		} else {
			rows, err = store.RosterForActors(ctx, ids, 3, now)
		}
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	check := func(step string) {
		t.Helper()
		for _, page := range []bool{false, true} {
			want := read(old, page)
			got := read(s, page)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s page=%v got %+v want %+v", step, page, got, want)
			}
			if len(got) > 0 {
				got[0].Handle = "mutated"
				if got[0].HostSlug != nil {
					*got[0].HostSlug = "bad"
				}
				if r := got[0].ActiveRun; r != nil {
					r.RunID = "bad"
					*r.Model = "bad"
				}
				if !reflect.DeepEqual(read(s, page), want) {
					t.Fatal("shared cached result")
				}
			}
		}
	}
	check("empty")
	for _, q := range []string{
		`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('a','a','a','now','now','{}')`,
		`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('h','ws','Host','test','host','[]','now')`,
		`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('h','codex','a','derived')`,
		`UPDATE hosts SET display_name='Renamed'`,
		`INSERT INTO host_bridge_jobs VALUES('h','a','wake',1,1)`,
		`INSERT INTO host_bridge_presence VALUES('h','test',1,1,'test','now','2025-12-31T23:59:00Z','2026-01-01T00:01:00Z')`,
		`UPDATE host_bridge_jobs SET ready=0`,
		`UPDATE host_bridge_jobs SET ready=1`,
		`UPDATE host_bridge_presence SET expires_at='2025-12-31T23:59:00Z'`,
		`INSERT INTO agent_presence VALUES('a',NULL,'first','2025-12-31T23:59:01Z')`,
		`UPDATE agent_presence SET note='next'`,
		`INSERT INTO runs(id,handle,launcher,external_id,host_id,agent_id,adapter,model,state,liveness,result_collected,labels_json,last_observed_at) VALUES('r','r','test','r','h','a','codex','m','running','alive',0,'[]','2025-12-31T23:59:02Z')`,
		`UPDATE runs SET model='changed'`,
		`INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('e','message_posted','2026-01-01T00:00:00Z','a','[]','{}')`,
		`UPDATE host_agents SET archived_at='now'`,
		`UPDATE agents SET revoked_at='now'`,
	} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
		check(q)
	}
	now = now.Add(time.Hour)
	check("advance")
	now = now.Add(-time.Hour)
	check("rewind")
	ctx = primitives.WithRequestAccessScope(ctx, primitives.AccessScope{ActorID: "other"})
	check("scoped")
}
