package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

// grantHost is one enrolled machine with a human administrator, so tests can
// mint host agents (the only principals asks.* grants are valid for).
type grantHost struct {
	env           authIntegrationEnv
	url, human    string
	hostID, keyID string
	priv          ed25519.PrivateKey
	db            *sql.DB
}

type grantAgent struct{ id, actorID, token string }

func newGrantHost(t *testing.T, slug string) grantHost {
	t.Helper()
	env, human := accessTestEnv(t)
	h := grantHost{env: env, url: env.server.URL, human: human, db: env.workspace.DB()}
	status, p := hostHTTP(t, "POST", h.url+"/auth/hosts/enrollment-tokens", human, map[string]any{"label": "grant test", "expires_at": time.Now().Add(20 * time.Minute).UTC().Format(time.RFC3339)})
	hostStatus(t, status, 201, p)
	secret := p["token"].(string)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	public := base64.StdEncoding.EncodeToString(pub)
	nonce := base64.RawURLEncoding.EncodeToString(pub[:16])
	status, p = hostHTTP(t, "POST", h.url+"/auth/hosts/enrollments/headless", "", map[string]any{"public_key": public, "requested_slug": slug, "os_user": "test", "hostname": "test", "discovered_adapters": []string{"claude"}, "request_nonce": nonce, "adoptions": []any{}, "enrollment_token": secret, "signature": hostSign(priv, "anx-host-headless-enroll|"+nonce+"|"+slug+"|"+public)})
	hostStatus(t, status, 201, p)
	host := p["host"].(map[string]any)
	h.hostID, h.keyID, h.priv = host["id"].(string), host["key_id"].(string), priv
	return h
}

func (h grantHost) assert(t *testing.T, name string) (int, map[string]any) {
	t.Helper()
	signed := time.Now().UTC().Format(time.RFC3339Nano)
	return hostHTTP(t, "POST", h.url+"/auth/token", "", map[string]any{"grant_type": "host_assertion", "host_id": h.hostID, "key_id": h.keyID, "agent_name": name, "signed_at": signed, "signature": hostSign(h.priv, "anx-host-agent-token|"+h.hostID+"|"+h.keyID+"|"+name+"|"+signed)})
}

func (h grantHost) agent(t *testing.T, name string) grantAgent {
	t.Helper()
	status, p := h.assert(t, name)
	hostStatus(t, status, 200, p)
	agent := p["agent"].(map[string]any)
	return grantAgent{id: agent["id"].(string), actorID: agent["actor_id"].(string), token: p["tokens"].(map[string]any)["access_token"].(string)}
}

func (h grantHost) grants(t *testing.T, agentID string) string {
	t.Helper()
	status, p := hostHTTP(t, "GET", h.url+"/hosts/"+h.hostID, h.human, nil)
	hostStatus(t, status, 200, p)
	for _, raw := range p["host"].(map[string]any)["agents"].([]any) {
		if row := raw.(map[string]any); row["id"] == agentID {
			return fmt.Sprint(row["grants"])
		}
	}
	t.Fatalf("agent %s missing from host", agentID)
	return ""
}

func (h grantHost) setGrants(t *testing.T, agentID, key string, body map[string]any) (int, map[string]any) {
	t.Helper()
	body["request_key"] = key
	return hostHTTP(t, "PUT", h.url+"/auth/principals/"+agentID+"/grants", h.human, body)
}

func (h grantHost) auditCount(t *testing.T, eventType, subject string) int {
	t.Helper()
	var n int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM auth_audit_events WHERE event_type=? AND subject_agent_id=?`, eventType, subject).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAccessRequestMultiGrantMergesAndCanBeAskedAgain(t *testing.T) {
	t.Parallel()
	requireIntegrationTest(t)
	h := newGrantHost(t, "grant-merge")
	pm := h.agent(t, "grok-bot-pm")
	other := h.agent(t, "grok-bot-dev")

	// A grant the person set by hand survives approval of a later request.
	status, p := h.setGrants(t, pm.id, "seed-triage", map[string]any{"grants": []string{"asks.triage"}})
	hostStatus(t, status, 200, p)

	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, map[string]any{"grants": []string{"asks.triage", "asks.answer_under_ruling", "access.admin"}, "reason": "Run the nightly backlog sweep"})
	hostStatus(t, status, 200, p)
	request := p["request"].(map[string]any)
	id := request["id"].(string)
	// Held grants are dropped; the rest are asked for together.
	if fmt.Sprint(request["grants"]) != "[access.admin asks.answer_under_ruling]" || request["grant"] != "access.admin" || request["status"] != "pending" {
		t.Fatalf("multi-grant request: %#v", request)
	}
	if request["host_id"] != h.hostID || request["agent_name"] != "grok-bot-pm" || request["expires_at"] == "" {
		t.Fatalf("request host and expiry: %#v", request)
	}

	// A repeat while pending, even for fewer grants, returns the same request.
	for _, body := range []map[string]any{
		{"grants": []string{"asks.answer_under_ruling", "access.admin"}, "reason": "Different words"},
		{"grant": "auth-admin", "reason": "Alias spelling"},
	} {
		status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, body)
		hostStatus(t, status, 200, p)
		if p["request"].(map[string]any)["id"] != id || p["request"].(map[string]any)["reason"] != "Run the nightly backlog sweep" {
			t.Fatalf("pending dedupe rewrote the request: %#v", p)
		}
	}
	if h.auditCount(t, "access_request_submitted", pm.id) != 1 {
		t.Fatal("submit audit missing or duplicated by retries")
	}

	// Another agent cannot list, read, approve or deny it.
	status, p = hostHTTP(t, "GET", h.url+"/auth/access-requests", other.token, nil)
	hostStatus(t, status, 403, p)
	status, p = hostHTTP(t, "GET", h.url+"/asks/"+url.PathEscape("access-request:"+id), other.token, nil)
	hostStatus(t, status, 404, p)
	for _, token := range []string{other.token, pm.token} {
		for _, verb := range []string{"approve", "deny"} {
			status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests/"+id+"/"+verb, token, nil)
			hostStatus(t, status, 403, p)
		}
	}

	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests/"+id+"/approve", h.human, map[string]any{})
	hostStatus(t, status, 200, p)
	if p["request"].(map[string]any)["status"] != "approved" {
		t.Fatalf("approval: %#v", p)
	}
	// Approval adds; it never replaces.
	if got := h.grants(t, pm.id); got != "[access.admin asks.triage asks.answer_under_ruling]" {
		t.Fatalf("merge after approval: %s", got)
	}
	var changed string
	if err := h.db.QueryRow(`SELECT metadata_json FROM auth_audit_events WHERE event_type='agent_grants_changed' AND subject_agent_id=? AND json_extract(metadata_json,'$.access_request_id')=?`, pm.id, id).Scan(&changed); err != nil {
		t.Fatalf("approval grant audit: %v", err)
	}
	if !strings.Contains(changed, `"previous_grants":["asks.triage"]`) {
		t.Fatalf("grant audit lacks previous grants: %s", changed)
	}
	if h.auditCount(t, "access_request_approved", pm.id) != 1 {
		t.Fatal("approve audit missing")
	}

	// Nothing left to ask for.
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, map[string]any{"grants": []string{"asks.triage"}, "reason": "Again"})
	hostStatus(t, status, 409, p)
	if p["error"].(map[string]any)["code"] != "already_granted" {
		t.Fatalf("already granted: %#v", p)
	}

	// After a revoke the agent may ask again, and a denial with a reason
	// reaches it; it may ask again after that too.
	status, p = h.setGrants(t, pm.id, "revoke-admin", map[string]any{"grants": []string{"asks.triage", "asks.answer_under_ruling"}})
	hostStatus(t, status, 200, p)
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, map[string]any{"grants": []string{"access.admin"}, "reason": "Approve CI hosts"})
	hostStatus(t, status, 200, p)
	second := p["request"].(map[string]any)["id"].(string)
	if second == id {
		t.Fatal("a decided request blocked a new one")
	}
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests/"+second+"/approve", h.human, map[string]any{"reason": "only deny takes one"})
	hostStatus(t, status, 400, p)
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests/"+second+"/deny", h.human, map[string]any{"reason": "Use the release bot instead"})
	hostStatus(t, status, 200, p)
	denied := p["request"].(map[string]any)
	if denied["status"] != "denied" || denied["decision_reason"] != "Use the release bot instead" {
		t.Fatalf("denial: %#v", denied)
	}
	status, p = hostHTTP(t, "GET", h.url+"/asks/"+url.PathEscape("access-request:"+second), pm.token, nil)
	hostStatus(t, status, 200, p)
	response := p["response"].(map[string]any)
	if response["outcome"] != "rejected" || !strings.Contains(anyString(response["response_text"]), "Use the release bot instead") {
		t.Fatalf("agent cannot read the denial reason: %#v", p)
	}
	if got := h.grants(t, pm.id); got != "[asks.triage asks.answer_under_ruling]" {
		t.Fatalf("denial changed grants: %s", got)
	}
	if h.auditCount(t, "access_request_denied", pm.id) != 1 {
		t.Fatal("deny audit missing")
	}
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, map[string]any{"grants": []string{"access.admin"}, "reason": "Asking again"})
	hostStatus(t, status, 200, p)
	if p["request"].(map[string]any)["id"] == second {
		t.Fatal("a denied request was returned instead of a new one")
	}
}

func TestAccessRequestGrantRules(t *testing.T) {
	t.Parallel()
	requireIntegrationTest(t)
	h := newGrantHost(t, "grant-rules")
	adapter := h.agent(t, "claude")
	standalone := seedAccessTestAgent(t, h.env, "access.standalone")
	// The seed helper derives its agent on a host; detach it to get an agent
	// no host key can claim.
	if _, err := h.db.Exec(`DELETE FROM host_agents WHERE agent_id=?`, standalone.AgentID); err != nil {
		t.Fatal(err)
	}

	status, p := hostHTTP(t, "POST", h.url+"/auth/access-requests", adapter.token, map[string]any{"grants": []string{"access.admin"}, "reason": "Administer"})
	hostStatus(t, status, 400, p)
	if p["error"].(map[string]any)["code"] != "adapter_admin_refused" {
		t.Fatalf("adapter admin request: %#v", p)
	}
	// An adapter may still ask for the ask grants.
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", adapter.token, map[string]any{"grants": []string{"asks.triage"}, "reason": "Triage"})
	hostStatus(t, status, 200, p)
	// asks.* grants are only for host agents.
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", standalone.AccessToken, map[string]any{"grants": []string{"asks.triage"}, "reason": "Triage"})
	hostStatus(t, status, 400, p)
	for _, body := range []map[string]any{
		{"grants": []string{}, "reason": "Empty"},
		{"grants": []string{"asks.triage", "made.up"}, "reason": "Unknown"},
		{"grants": "asks.triage", "reason": "Not a list"},
		{"reason": "No grant"},
	} {
		status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", adapter.token, body)
		hostStatus(t, status, 400, p)
	}
}

func TestAccessRequestExpiry(t *testing.T) {
	t.Parallel()
	requireIntegrationTest(t)
	h := newGrantHost(t, "grant-expiry")
	pm := h.agent(t, "grok-bot-pm")
	status, p := hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, map[string]any{"grants": []string{"asks.triage"}, "reason": "Nightly sweep"})
	hostStatus(t, status, 200, p)
	request := p["request"].(map[string]any)
	id, inboxID := request["id"].(string), request["inbox_item_id"].(string)
	expires, err := time.Parse(time.RFC3339, request["expires_at"].(string))
	if err != nil || expires.Sub(time.Now()) < 13*24*time.Hour || expires.Sub(time.Now()) > 15*24*time.Hour {
		t.Fatalf("expiry %v %v", expires, err)
	}
	if _, err := h.db.Exec(`UPDATE access_requests SET expires_at='2000-01-01T00:00:00Z' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	// Past its expiry it stops counting and listing even before the sweep.
	status, p = hostHTTP(t, "GET", h.url+"/auth/access/summary", h.human, nil)
	hostStatus(t, status, 200, p)
	if p["pending_access_request_count"] != float64(0) {
		t.Fatalf("expired request still counted: %#v", p)
	}
	status, p = hostHTTP(t, "GET", h.url+"/auth/access-requests", h.human, nil)
	hostStatus(t, status, 200, p)
	if len(p["requests"].([]any)) != 0 {
		t.Fatalf("expired request still listed: %#v", p)
	}
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests/"+id+"/approve", h.human, nil)
	hostStatus(t, status, 409, p)
	if p["error"].(map[string]any)["code"] != "access_request_expired" {
		t.Fatalf("approving an expired request: %#v", p)
	}
	status, p = hostHTTP(t, "POST", h.url+"/inbox/"+url.PathEscape(inboxID)+"/respond", h.human, map[string]any{"response_text": "ok", "outcome": "approved", "notify_mode": "none"})
	hostStatus(t, status, 409, p)
	if got := h.grants(t, pm.id); got != "[]" {
		t.Fatalf("expired approval granted: %s", got)
	}

	store := h.env.primitiveStore.(*primitives.Store)
	if err := store.ExpireAccessRequests(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	stored, err := store.GetAccessRequest(context.Background(), id)
	if err != nil || stored.Status != "expired" || stored.DecidedAt == "" {
		t.Fatalf("swept request: %#v %v", stored, err)
	}
	var status2 string
	if err := h.db.QueryRow(`SELECT status FROM access_requests WHERE id=?`, id).Scan(&status2); err != nil || status2 != "expired" {
		t.Fatalf("stored status %q %v", status2, err)
	}
	if h.auditCount(t, "access_request_expired", pm.id) != 1 {
		t.Fatal("expiry audit missing")
	}
	// The requester's await ends as expired; the Inbox item is gone.
	status, p = hostHTTP(t, "GET", h.url+"/asks/"+url.PathEscape("access-request:"+id), pm.token, nil)
	hostStatus(t, status, 200, p)
	if p["status"] != "expired" {
		t.Fatalf("await outcome after expiry: %#v", p)
	}
	var open int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM derived_inbox_items WHERE id=?`, inboxID).Scan(&open); err != nil || open != 0 {
		t.Fatalf("expired request left an Inbox item: %d %v", open, err)
	}
	// A second sweep is a no-op, and the agent can ask again.
	if err := store.ExpireAccessRequests(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if h.auditCount(t, "access_request_expired", pm.id) != 1 {
		t.Fatal("expiry recorded twice")
	}
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, map[string]any{"grants": []string{"asks.triage"}, "reason": "Asking again"})
	hostStatus(t, status, 200, p)
	if p["request"].(map[string]any)["id"] == id || p["request"].(map[string]any)["status"] != "pending" {
		t.Fatalf("re-request after expiry: %#v", p)
	}
	// Creating a request closes the caller's own overdue requests first.
	again := p["request"].(map[string]any)["id"].(string)
	if _, err := h.db.Exec(`UPDATE access_requests SET expires_at='2000-01-01T00:00:00Z' WHERE id=?`, again); err != nil {
		t.Fatal(err)
	}
	status, p = hostHTTP(t, "POST", h.url+"/auth/access-requests", pm.token, map[string]any{"grants": []string{"asks.triage"}, "reason": "Third time"})
	hostStatus(t, status, 200, p)
	if err := h.db.QueryRow(`SELECT status FROM access_requests WHERE id=?`, again).Scan(&status2); err != nil || status2 != "expired" {
		t.Fatalf("own overdue request not closed on create: %q %v", status2, err)
	}
}

func TestGrantWritesConflictAdapterAndArchive(t *testing.T) {
	t.Parallel()
	requireIntegrationTest(t)
	h := newGrantHost(t, "grant-writes")
	adapter := h.agent(t, "claude")
	persona := h.agent(t, "ck-omi-audit")

	// expected_grants makes the write conditional; omitting it keeps the
	// older unconditional replace.
	status, p := h.setGrants(t, persona.id, "first", map[string]any{"grants": []string{"asks.triage"}, "expected_grants": []string{}})
	hostStatus(t, status, 200, p)
	if fmt.Sprint(p["previous_grants"]) != "[]" || fmt.Sprint(p["grants"]) != "[asks.triage]" {
		t.Fatalf("conditional write: %#v", p)
	}
	status, p = h.setGrants(t, persona.id, "stale", map[string]any{"grants": []string{"asks.triage", "access.admin"}, "expected_grants": []string{}})
	hostStatus(t, status, 409, p)
	errBody := p["error"].(map[string]any)
	if errBody["code"] != "grants_conflict" || fmt.Sprint(errBody["details"].(map[string]any)["current_grants"]) != "[asks.triage]" {
		t.Fatalf("stale write: %#v", p)
	}
	if got := h.grants(t, persona.id); got != "[asks.triage]" {
		t.Fatalf("stale write changed grants: %s", got)
	}
	status, p = h.setGrants(t, persona.id, "unconditional", map[string]any{"grants": []string{"asks.triage", "asks.answer_under_ruling"}})
	hostStatus(t, status, 200, p)

	// Adapters never gain access.admin, through either writer.
	status, p = h.setGrants(t, adapter.id, "adapter-admin", map[string]any{"grants": []string{"access.admin"}})
	hostStatus(t, status, 400, p)
	if p["error"].(map[string]any)["code"] != "adapter_admin_refused" {
		t.Fatalf("adapter grant: %#v", p)
	}
	status, p = hostHTTP(t, "POST", h.url+"/auth/admins/"+adapter.id+"/grant", h.human, nil)
	hostStatus(t, status, 400, p)
	// One that already holds it (granted before this rule) keeps it until a
	// person removes it, and can still be edited around it.
	if _, err := h.db.Exec(`UPDATE agents SET metadata_json=json_set(metadata_json,'$.grants',json('["access.admin"]'),'$.auth_admin',json('true')) WHERE id=?`, adapter.id); err != nil {
		t.Fatal(err)
	}
	if got := h.grants(t, adapter.id); got != "[access.admin]" {
		t.Fatalf("legacy adapter admin not shown: %s", got)
	}
	status, p = h.setGrants(t, adapter.id, "adapter-keep", map[string]any{"grants": []string{"access.admin", "asks.triage"}, "expected_grants": []string{"access.admin"}})
	hostStatus(t, status, 200, p)
	status, p = h.setGrants(t, adapter.id, "adapter-remove", map[string]any{"grants": []string{"asks.triage"}})
	hostStatus(t, status, 200, p)
	if got := h.grants(t, adapter.id); got != "[asks.triage]" {
		t.Fatalf("adapter admin not removable: %s", got)
	}

	// Archive clears grants; the archived agent's grants stay removable but
	// cannot be added; restore does not bring them back.
	archiveURL := h.url + "/hosts/" + h.hostID + "/agents/ck-omi-audit/archive"
	status, p = hostHTTP(t, "POST", archiveURL, h.human, nil)
	hostStatus(t, status, 200, p)
	if got := h.grants(t, persona.id); got != "[]" {
		t.Fatalf("archive kept grants: %s", got)
	}
	var reason string
	if err := h.db.QueryRow(`SELECT json_extract(metadata_json,'$.reason') FROM auth_audit_events WHERE event_type='agent_grants_changed' AND subject_agent_id=? ORDER BY occurred_at_sort_key DESC LIMIT 1`, persona.id).Scan(&reason); err != nil || reason != "archived" {
		t.Fatalf("archive grant audit: %q %v", reason, err)
	}
	status, p = h.setGrants(t, persona.id, "archived-add", map[string]any{"grants": []string{"asks.triage"}})
	hostStatus(t, status, 409, p)
	if p["error"].(map[string]any)["code"] != "agent_archived" {
		t.Fatalf("archived add: %#v", p)
	}
	status, p = h.setGrants(t, persona.id, "archived-clear", map[string]any{"grants": []string{}})
	hostStatus(t, status, 200, p)
	// An archive from before this rule may still hold grants: removing them
	// works, and restore clears what is left rather than reviving it.
	if _, err := h.db.Exec(`UPDATE agents SET metadata_json=json_set(metadata_json,'$.grants',json('["access.admin","asks.triage"]'),'$.auth_admin',json('true')) WHERE id=?`, persona.id); err != nil {
		t.Fatal(err)
	}
	status, p = h.setGrants(t, persona.id, "archived-remove", map[string]any{"grants": []string{"asks.triage"}, "expected_grants": []string{"access.admin", "asks.triage"}})
	hostStatus(t, status, 200, p)
	status, p = hostHTTP(t, "POST", h.url+"/auth/admins/"+persona.id+"/grant", h.human, nil)
	hostStatus(t, status, 409, p)
	status, p = hostHTTP(t, "POST", h.url+"/hosts/"+h.hostID+"/agents/ck-omi-audit/restore", h.human, nil)
	hostStatus(t, status, 200, p)
	if got := h.grants(t, persona.id); got != "[]" {
		t.Fatalf("restore revived grants: %s", got)
	}

	// A host assertion that reuses an inactive name never revives admin.
	sweep := h.agent(t, "duty-officer")
	if _, err := h.db.Exec(`UPDATE agents SET metadata_json=json_set(metadata_json,'$.grants',json('["access.admin"]'),'$.auth_admin',json('true')) WHERE id=?`, sweep.id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE host_agents SET archived_at=?,archived_reason='inactive' WHERE agent_id=?`, time.Now().UTC().Format(time.RFC3339Nano), sweep.id); err != nil {
		t.Fatal(err)
	}
	reused := h.agent(t, "duty-officer")
	if reused.id != sweep.id {
		t.Fatal("reuse minted a new principal")
	}
	if got := h.grants(t, sweep.id); got != "[]" {
		t.Fatalf("reuse unarchive revived grants: %s", got)
	}
	status, p = hostHTTP(t, "GET", h.url+"/auth/admins", reused.token, nil)
	hostStatus(t, status, 403, p)
}

func TestHostsShowGrantsOnlyToAdministrators(t *testing.T) {
	t.Parallel()
	requireIntegrationTest(t)
	h := newGrantHost(t, "grant-visibility")
	holder := h.agent(t, "omi")
	reader := h.agent(t, "grok-bot-pm")
	status, p := h.setGrants(t, holder.id, "holder", map[string]any{"grants": []string{"asks.triage"}})
	hostStatus(t, status, 200, p)
	read := func(token string) []any {
		t.Helper()
		status, p := hostHTTP(t, "GET", h.url+"/hosts", token, nil)
		hostStatus(t, status, 200, p)
		return p["hosts"].([]any)[0].(map[string]any)["agents"].([]any)
	}
	for _, raw := range read(reader.token) {
		if _, ok := raw.(map[string]any)["grants"]; ok {
			t.Fatalf("plain agent saw grants: %#v", raw)
		}
	}
	status, p = hostHTTP(t, "GET", h.url+"/hosts/"+h.hostID, reader.token, nil)
	hostStatus(t, status, 200, p)
	for _, raw := range p["host"].(map[string]any)["agents"].([]any) {
		if _, ok := raw.(map[string]any)["grants"]; ok {
			t.Fatalf("plain agent saw grants on host read: %#v", raw)
		}
	}
	seen := false
	for _, raw := range read(h.human) {
		row := raw.(map[string]any)
		if _, ok := row["grants"]; !ok {
			t.Fatalf("human missing grants: %#v", row)
		}
		if row["id"] == holder.id && fmt.Sprint(row["grants"]) == "[asks.triage]" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("human did not see the holder's grant")
	}
	// An auth-admin agent is an administrator reader too.
	status, p = hostHTTP(t, "POST", h.url+"/auth/admins/"+reader.id+"/grant", h.human, nil)
	hostStatus(t, status, 200, p)
	for _, raw := range read(reader.token) {
		if _, ok := raw.(map[string]any)["grants"]; !ok {
			t.Fatalf("auth-admin agent missing grants: %#v", raw)
		}
	}
}
