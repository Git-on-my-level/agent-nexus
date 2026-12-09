package commandcenter_test

import (
	"context"
	"testing"
	"time"
)

func TestRecipientRosterRanksBeforeLimit(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	at := now.Format(time.RFC3339Nano)
	for _, q := range []string{
		`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<825) INSERT INTO actors(id,display_name,tags_json,created_at,metadata_json) SELECT printf('actor-%03d',i),'agent','[]','2026-01-01','{}' FROM n`,
		`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) SELECT id,id,id,'2026-01-01','2026-01-01','{}' FROM actors WHERE id LIKE 'actor-%'`,
		`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('h','workstation','Host','test','host','[]','2026-01-01')`,
		`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('h','live','actor-825','derived'),('h','archived','actor-824','derived')`,
		`UPDATE host_agents SET archived_at='2026-12-01' WHERE name='archived'`,
		`UPDATE agents SET revoked_at='2026-12-01' WHERE id='actor-001'`,
		`INSERT INTO host_bridge_jobs VALUES('h','actor-825','wake',1,1),('h','actor-824','wake',1,1)`,
	} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO host_bridge_presence VALUES('h','test',1,1,'test',?,?,?)`, at, at, now.Add(time.Minute).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"actor-823", "actor-822"} {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES(?,'message_posted',?,?,'[]','{}')`, id, at, id); err != nil {
			t.Fatal(err)
		}
		at = now.Add(-time.Hour).Format(time.RFC3339Nano)
	}
	rows, err := s.RecipientRoster(ctx, now, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 100 || rows[0].ID != "actor-825" || !rows[0].BridgeOnline || rows[1].ID != "actor-823" || rows[2].ID != "actor-822" {
		t.Fatalf("rank or cap: %d, %v", len(rows), rows[:min(3, len(rows))])
	}
	for _, row := range rows {
		if row.ID == "actor-824" || row.ID == "actor-001" {
			t.Fatalf("inactive recipient %s", row.ID)
		}
	}
}

func TestRecipientRosterPageSearchesAndCounts(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for _, q := range []string{
		`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<150) INSERT INTO actors(id,display_name,tags_json,created_at,metadata_json) SELECT printf('actor-%03d',i),'agent','[]','2026-01-01','{}' FROM n`,
		`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) SELECT id,id,id,'2026-01-01','2026-01-01','{}' FROM actors WHERE id LIKE 'actor-%'`,
		`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('h','workstation-pro-local','Build-Box Café','test','host','[]','2026-01-01')`,
		`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('h','codex','actor-150','derived'),('h','claude','actor-149','derived')`,
		`UPDATE host_agents SET archived_at='2026-12-01' WHERE name='claude'`,
		`UPDATE agents SET revoked_at='2026-12-01' WHERE id='actor-001'`,
	} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	rows, total, err := s.RecipientRosterPage(ctx, now, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	// 150 agents less one revoked and one archived.
	if len(rows) != 100 || total != 148 {
		t.Fatalf("unfiltered page: rows=%d total=%d", len(rows), total)
	}
	for _, q := range []string{"  BUILD-BOX ", "café", "CAFÉ", "workstation", "codex"} {
		rows, total, err = s.RecipientRosterPage(ctx, now, 100, q)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || total != 1 || rows[0].ID != "actor-150" || rows[0].HostDisplay == nil || *rows[0].HostDisplay != "Build-Box Café" {
			t.Fatalf("%q: rows=%v total=%d", q, rows, total)
		}
	}
	rows, total, err = s.RecipientRosterPage(ctx, now, 100, "actor-14")
	if err != nil {
		t.Fatal(err)
	}
	// actor-140..148 match; actor-149 is archived.
	if len(rows) != 9 || total != 9 {
		t.Fatalf("substring: rows=%d total=%d", len(rows), total)
	}
	if rows, total, err = s.RecipientRosterPage(ctx, now, 100, "no-such-agent"); err != nil || len(rows) != 0 || total != 0 {
		t.Fatalf("no match: rows=%v total=%d err=%v", rows, total, err)
	}
}
