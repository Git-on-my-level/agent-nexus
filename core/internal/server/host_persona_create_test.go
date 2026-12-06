package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"
)

func TestHostAssertionCreateFalseRejectsUnknownPersona(t *testing.T) {
	t.Parallel()
	requireIntegrationTest(t)
	env := newAuthIntegrationEnv(t, authIntegrationOptions{bootstrapToken: testBootstrapToken, allowPasskeyDevBypass: true})
	url := env.server.URL
	status, p := hostHTTP(t, "POST", url+"/auth/passkey/dev/register", "", map[string]any{"display_name": "Admin", "bootstrap_token": testBootstrapToken})
	hostStatus(t, status, 201, p)
	admin := p["tokens"].(map[string]any)["access_token"].(string)
	status, p = hostHTTP(t, "POST", url+"/auth/hosts/enrollment-tokens", admin, map[string]any{"label": "create test", "expires_at": time.Now().Add(20 * time.Minute).UTC().Format(time.RFC3339)})
	hostStatus(t, status, 201, p)
	secret := p["token"].(string)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	public := base64.StdEncoding.EncodeToString(pub)
	nonce := base64.RawURLEncoding.EncodeToString(pub[:16])
	slug := "create-host"
	status, p = hostHTTP(t, "POST", url+"/auth/hosts/enrollments/headless", "", map[string]any{"public_key": public, "requested_slug": slug, "os_user": "test", "hostname": "test", "discovered_adapters": []string{"codex"}, "request_nonce": nonce, "adoptions": []any{}, "enrollment_token": secret, "signature": hostSign(priv, "anx-host-headless-enroll|"+nonce+"|"+slug+"|"+public)})
	hostStatus(t, status, 201, p)
	host := p["host"].(map[string]any)
	hostID, keyID := host["id"].(string), host["key_id"].(string)
	grant := func(name string, create *bool) (int, map[string]any) {
		signed := time.Now().UTC().Format(time.RFC3339Nano)
		body := map[string]any{"grant_type": "host_assertion", "host_id": hostID, "key_id": keyID, "agent_name": name, "signed_at": signed, "signature": hostSign(priv, "anx-host-agent-token|"+hostID+"|"+keyID+"|"+name+"|"+signed)}
		if create != nil {
			body["create"] = *create
		}
		return hostHTTP(t, "POST", url+"/auth/token", "", body)
	}
	no := false
	status, p = grant("known", nil)
	hostStatus(t, status, 200, p)
	status, p = grant("known", &no)
	hostStatus(t, status, 200, p)
	if _, ok := p["registered"]; ok {
		t.Fatalf("existing persona registered again: %#v", p)
	}
	status, p = grant("missing", &no)
	hostStatus(t, status, 404, p)
	if p["error"].(map[string]any)["code"] != "persona_unknown" {
		t.Fatalf("missing persona: %#v", p)
	}
	status, p = grant("missing", nil)
	hostStatus(t, status, 200, p)
	if p["registered"] != true {
		t.Fatalf("omitted create did not register: %#v", p)
	}
}
