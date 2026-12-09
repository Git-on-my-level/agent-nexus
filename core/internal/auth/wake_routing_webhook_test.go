package auth

import (
	"context"
	"testing"
	"time"

	"agent-nexus-core/internal/storage"
)

func TestDescribeWakeRoutingStandingWebhook(t *testing.T) {
	t.Parallel()
	now := time.Date(2099, 3, 20, 12, 1, 0, 0, time.UTC)
	agent := func(p AuthPrincipalSummary) AuthPrincipalSummary {
		p.ActorID, p.Username, p.PrincipalKind = "actor-a", "worker-a", string(PrincipalKindAgent)
		return p
	}
	for name, tc := range map[string]struct {
		principal AuthPrincipalSummary
		online    bool
		state     string
		summary   string
	}{
		"hostless webhook":           {agent(AuthPrincipalSummary{WebhookOnline: true}), true, WakeRoutingStateOnline, "Online via webhook as @worker-a."},
		"hostless disabled legacy":   {agent(AuthPrincipalSummary{WebhookOnline: true, Registration: &AgentRegistration{Handle: "worker-a", ActorID: "actor-a", Status: "disabled"}}), true, WakeRoutingStateOnline, "Online via webhook as @worker-a."},
		"hostless without webhook":   {agent(AuthPrincipalSummary{}), false, WakeRoutingStateUnregistered, ""},
		"hosted webhook only":        {agent(AuthPrincipalSummary{HostID: "h", WebhookOnline: true}), true, WakeRoutingStateOnline, "Online via webhook as @worker-a."},
		"hosted bridge wins":         {agent(AuthPrincipalSummary{HostID: "h", WebhookOnline: true, HostBridgeOnline: true}), true, WakeRoutingStateOnline, "Online as @worker-a."},
		"hosted excluded webhook":    {agent(AuthPrincipalSummary{HostID: "h", WebhookOnline: true, HostExcluded: true}), false, WakeRoutingStateDisabled, "Agent name is excluded on its host."},
		"hosted revoked webhook":     {agent(AuthPrincipalSummary{HostID: "h", WebhookOnline: true, HostRevoked: true}), false, WakeRoutingStateOffline, "Host is revoked."},
		"revoked webhook":            {agent(AuthPrincipalSummary{WebhookOnline: true, Revoked: true}), false, WakeRoutingStateRevoked, "Revoked agent principals cannot be tagged."},
		"hosted offline, no webhook": {agent(AuthPrincipalSummary{HostID: "h"}), false, WakeRoutingStateOffline, "Host bridge is offline."},
	} {
		got := DescribeWakeRouting(tc.principal, "ws_main", now)
		if got.Online != tc.online || got.State != tc.state || (tc.summary != "" && got.Summary != tc.summary) {
			t.Errorf("%s: %#v", name, got)
		}
		if tc.online && !got.Taggable {
			t.Errorf("%s: online but not taggable", name)
		}
	}
}

// A hostless agent's standing webhook is reported by the same bounded host
// statement; host bridge presence is never inferred from it.
func TestPrincipalForActorReportsStandingWebhook(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	for _, q := range []string{
		`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('a1','solo','solo-actor','2026-01-01','2026-01-01','{}'),('a2','quiet','quiet-actor','2026-01-01','2026-01-01','{}')`,
		`INSERT INTO ask_subscriptions(id,actor_id,ask_id,kind,label,endpoint,created_at,enabled) VALUES('s1','solo-actor','','webhook','w','https://hooks.example.com/a','2026-01-01',1),('s2','quiet-actor','','webhook','w','https://hooks.example.com/b','2026-01-01',0),('s3','quiet-actor','ask-1','webhook','w','https://hooks.example.com/c','2026-01-01',1)`,
	} {
		if _, err := ws.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s := NewStore(ws.DB())
	solo, err := s.PrincipalForActor(ctx, "solo-actor")
	if err != nil || !solo.WebhookOnline || solo.HostBridgeOnline || solo.HostID != "" {
		t.Fatalf("solo %+v %v", solo, err)
	}
	if got := DescribeWakeRouting(solo, "ws_main", time.Now()); !got.Online || got.Summary != "Online via webhook as @solo." {
		t.Fatalf("routing %#v", got)
	}
	quiet, err := s.PrincipalForActor(ctx, "quiet-actor")
	if err != nil || quiet.WebhookOnline {
		t.Fatalf("disabled or ask-bound webhook counted: %+v %v", quiet, err)
	}
	// Revoking an agent's host clears WebhookOnline and sets HostRevoked.
	for _, q := range []string{
		`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at,revoked_at) VALUES('h-rev','rev-host','Revoked','u','rev','[]','2026-01-01','2026-01-02')`,
		`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('a-rev','worker.rev-host','rev-host-actor','2026-01-01','2026-01-01','{}')`,
		`INSERT INTO host_agents(host_id,name,agent_id,identity_kind) VALUES('h-rev','worker','a-rev','derived')`,
		`INSERT INTO ask_subscriptions(id,actor_id,ask_id,kind,label,endpoint,created_at,enabled) VALUES('s-rev','rev-host-actor','','webhook','w','https://hooks.example.com/r','2026-01-01',1)`,
	} {
		if _, err := ws.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	revHosted, err := s.PrincipalForActor(ctx, "rev-host-actor")
	if err != nil || !revHosted.HostRevoked || revHosted.WebhookOnline || revHosted.HostBridgeOnline {
		t.Fatalf("revoked host must clear webhook online: %+v %v", revHosted, err)
	}
	if got := DescribeWakeRouting(revHosted, "ws_main", time.Now()); got.Online || got.State != WakeRoutingStateOffline {
		t.Fatalf("revoked host routing %#v", got)
	}
	// Global kill switch suppresses WebhookOnline for hostless agents too.
	t.Setenv("ANX_WAKE_WEBHOOKS", "off")
	soloOff, err := s.PrincipalForActor(ctx, "solo-actor")
	if err != nil || soloOff.WebhookOnline {
		t.Fatalf("kill switch did not suppress WebhookOnline: %+v %v", soloOff, err)
	}
}
