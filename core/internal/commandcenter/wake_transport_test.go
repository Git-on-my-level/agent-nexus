package commandcenter_test

import (
	"context"
	"testing"
	"time"

	cc "agent-nexus-core/internal/commandcenter"
)

// Standing webhooks make an eligible agent wake-online without touching
// bridge_online; a fresh bridge wake job wins when both are active.
func TestWakeTransportBridgeAndWebhookPresence(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	at := now.Format(time.RFC3339Nano)
	for _, q := range []string{
		`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<150) INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) SELECT printf('cold-%03d',i),printf('cold-%03d',i),printf('cold-%03d',i),'2026-01-01','2026-01-01','{}' FROM n`,
		`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES
		 ('both','both.ws','both','2026-01-01','2026-01-01','{}'),
		 ('hook','zz-hook','hook','2026-01-01','2026-01-01','{}'),
		 ('revoked','revoked','revoked','2026-01-01','2026-01-01','{}'),
		 ('archived','archived.ws','archived','2026-01-01','2026-01-01','{}'),
		 ('excluded','excluded.ws','excluded','2026-01-01','2026-01-01','{}'),
		 ('disabled','disabled','disabled','2026-01-01','2026-01-01','{}'),
		 ('bridge','bridge.ws','bridge','2026-01-01','2026-01-01','{}')`,
		`UPDATE agents SET revoked_at='2026-12-01' WHERE id='revoked'`,
		`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('h','ws','Host','test','host','[]','2026-01-01')`,
		`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('h','both','both','derived'),('h','archived','archived','derived'),('h','excluded','excluded','derived'),('h','bridge','bridge','derived')`,
		`UPDATE host_agents SET archived_at='2026-12-01' WHERE name='archived'`,
		`INSERT INTO host_exclusions(host_id,name) VALUES('h','excluded')`,
		`INSERT INTO host_bridge_jobs VALUES('h','both','wake',1,1),('h','bridge','wake',1,1)`,
		`INSERT INTO ask_subscriptions(id,actor_id,ask_id,kind,label,endpoint,created_at,enabled) VALUES
		 ('s1','both','','webhook','w','https://hooks.example.com/a','2026-01-01',1),
		 ('s2','hook','','webhook','w','https://hooks.example.com/b','2026-01-01',1),
		 ('s3','revoked','','webhook','w','https://hooks.example.com/c','2026-01-01',1),
		 ('s4','archived','','webhook','w','https://hooks.example.com/d','2026-01-01',1),
		 ('s5','excluded','','webhook','w','https://hooks.example.com/e','2026-01-01',1),
		 ('s6','disabled','','webhook','w','https://hooks.example.com/f','2026-01-01',0),
		 ('s7','cold-001','ask-1','webhook','w','https://hooks.example.com/g','2026-01-01',1)`,
	} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO host_bridge_presence VALUES('h','test',1,1,'test',?,?,?)`, at, at, now.Add(time.Minute).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	// A recently active cold agent must still rank below webhook-online agents.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) VALUES('e1','message_posted',?,'cold-002','[]','{}')`, at); err != nil {
		t.Fatal(err)
	}
	want := map[string][3]any{
		"both":     {true, true, cc.WakeTransportBridge},
		"hook":     {false, true, cc.WakeTransportWebhook},
		"bridge":   {true, false, cc.WakeTransportBridge},
		"revoked":  {false, false, ""},
		"archived": {false, false, ""},
		"excluded": {false, false, ""},
		"disabled": {false, false, ""},
		"cold-001": {false, false, ""},
	}
	actors := []string{}
	for id := range want {
		actors = append(actors, id)
	}
	rows, err := s.RosterForActors(ctx, actors, 100, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(want) {
		t.Fatalf("rows %d", len(rows))
	}
	for _, row := range rows {
		w := want[row.ActorID]
		if row.BridgeOnline != w[0] || row.WebhookOnline != w[1] || row.WakeTransport != w[2] {
			t.Errorf("%s bridge=%v webhook=%v transport=%q, want %v", row.ActorID, row.BridgeOnline, row.WebhookOnline, row.WakeTransport, w)
		}
	}
	page, total, err := s.RecipientRosterPage(ctx, now, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 100 || total < 150 {
		t.Fatalf("page %d total %d", len(page), total)
	}
	online := map[string]bool{}
	for _, row := range page[:3] {
		online[row.ActorID] = true
	}
	if !online["both"] || !online["hook"] || !online["bridge"] || page[3].ActorID != "cold-002" {
		t.Fatalf("online partition: %v %v %v %v", page[0].ActorID, page[1].ActorID, page[2].ActorID, page[3].ActorID)
	}
	if cc.WakeTransport(true, true) != "bridge" || cc.WakeTransport(false, true) != "webhook" || cc.WakeTransport(false, false) != "" {
		t.Fatal("transport precedence")
	}
}
