package authcli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

func TestServiceEndpointsAndPathEscaping(t *testing.T) {
	t.Parallel()

	var lastMethod, lastRawPath, lastQuery, lastAuth string
	var lastBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastRawPath = r.URL.EscapedPath()
		lastQuery = r.URL.RawQuery
		lastAuth = r.Header.Get("Authorization")
		lastBody = nil
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&lastBody)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/auth/bootstrap/status":
			_, _ = w.Write([]byte(`{"bootstrap_registration_available":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/auth/invites":
			_, _ = w.Write([]byte(`{"invites":[{"id":"inv-1","kind":"human","created_at":"2026-05-01T00:00:00Z"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/auth/invites":
			_, _ = w.Write([]byte(`{"invite":{"id":"inv-2","kind":"agent","created_at":"2026-05-01T00:00:00Z"},"token":"tok-abc"}`))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.EscapedPath(), "/auth/invites/") && strings.HasSuffix(r.URL.EscapedPath(), "/revoke"):
			_, _ = w.Write([]byte(`{"invite":{"id":"inv/x?y=1","kind":"agent","revoked_at":"2026-05-01T01:00:00Z"}}`))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.EscapedPath(), "/auth/principals/") && strings.HasSuffix(r.URL.EscapedPath(), "/revoke"):
			_, _ = w.Write([]byte(`{"principal":{"agent_id":"ag/1?bad=1","revoked":true},"revocation":{"mode":"immediate","allow_human_lockout":true}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/auth/principals":
			_, _ = w.Write([]byte(`{"principals":[{"agent_id":"ag-1","username":"alice"}],"active_human_principal_count":1,"next_cursor":"cur-2"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/auth/audit":
			_, _ = w.Write([]byte(`{"events":[{"event_id":"ev-1","event_type":"invite_created","occurred_at":"2026-05-01T00:00:00Z"}],"next_cursor":"ev-cur"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"missing"}}`))
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	svc := New(config.Resolved{
		BaseURL:     srv.URL,
		AccessToken: "secret-token",
		AgentID:     "self-agent",
		Timeout:     5 * time.Second,
	})

	// BootstrapStatus does not require an access token.
	unauth := New(config.Resolved{BaseURL: srv.URL, Timeout: 5 * time.Second})
	bs, err := unauth.BootstrapStatus(ctx)
	if err != nil || !bs.BootstrapRegistrationAvailable {
		t.Fatalf("BootstrapStatus: %+v err=%v", bs, err)
	}
	if lastAuth != "" {
		t.Fatalf("expected no auth header on BootstrapStatus, got %q", lastAuth)
	}

	// Missing token on authenticated endpoint returns auth_required.
	if _, err := unauth.ListInvites(ctx); err == nil || errnorm.Normalize(err).Code != "auth_required" {
		t.Fatalf("expected auth_required, got %v", err)
	}

	// ListInvites & CreateInvite.
	invList, err := svc.ListInvites(ctx)
	if err != nil || len(invList.Invites) != 1 || invList.Invites[0].ID != "inv-1" {
		t.Fatalf("ListInvites: %+v err=%v", invList, err)
	}
	if lastAuth != "Bearer secret-token" {
		t.Fatalf("expected bearer header, got %q", lastAuth)
	}
	created, err := svc.CreateInvite(ctx, "agent")
	if err != nil || created.Token != "tok-abc" || lastBody["kind"] != "agent" {
		t.Fatalf("CreateInvite: %+v body=%v err=%v", created, lastBody, err)
	}

	// RevokeInvite escapes path segments containing slashes/queries.
	if _, err := svc.RevokeInvite(ctx, "  "); err == nil || errnorm.Normalize(err).Kind != errnorm.KindUsage {
		t.Fatalf("expected usage error for blank inviteID, got %v", err)
	}
	revInv, err := svc.RevokeInvite(ctx, "inv/x?y=1")
	if err != nil || revInv.Invite.RevokedAt == "" {
		t.Fatalf("RevokeInvite: %+v err=%v", revInv, err)
	}
	if lastRawPath != "/auth/invites/inv%2Fx%3Fy=1/revoke" || lastQuery != "" {
		t.Fatalf("inviteID was not path-escaped: rawPath=%q query=%q", lastRawPath, lastQuery)
	}

	// RevokePrincipal rejects blank and self-revocation, and escapes special IDs.
	if _, err := svc.RevokePrincipal(ctx, "", RevokeOptions{}); err == nil || errnorm.Normalize(err).Kind != errnorm.KindUsage {
		t.Fatalf("expected usage error for blank agentID, got %v", err)
	}
	if _, err := svc.RevokePrincipal(ctx, "self-agent", RevokeOptions{}); err == nil || errnorm.Normalize(err).Kind != errnorm.KindUsage {
		t.Fatalf("expected self-revocation usage error, got %v", err)
	}
	revP, err := svc.RevokePrincipal(ctx, "ag/1?bad=1", RevokeOptions{AllowHumanLockout: true, HumanLockoutReason: "  ops  "})
	if err != nil || !revP.Principal.Revoked || lastBody["human_lockout_reason"] != "ops" {
		t.Fatalf("RevokePrincipal: %+v body=%v err=%v", revP, lastBody, err)
	}
	if lastRawPath != "/auth/principals/ag%2F1%3Fbad=1/revoke" || lastQuery != "" {
		t.Fatalf("agentID was not path-escaped: rawPath=%q query=%q", lastRawPath, lastQuery)
	}

	// ListPrincipals and ListAudit pass query params and normalize nil audit metadata.
	prins, err := svc.ListPrincipals(ctx, 25, " pcur ")
	if err != nil || prins.ActiveHumanPrincipalCount != 1 || prins.NextCursor != "cur-2" {
		t.Fatalf("ListPrincipals: %+v err=%v", prins, err)
	}
	if lastMethod != http.MethodGet || !strings.Contains(lastQuery, "limit=25") || !strings.Contains(lastQuery, "cursor=pcur") {
		t.Fatalf("unexpected ListPrincipals query: method=%s query=%q", lastMethod, lastQuery)
	}

	audit, err := svc.ListAudit(ctx, 10, "acur")
	if err != nil || len(audit.Events) != 1 || audit.Events[0].Metadata == nil {
		t.Fatalf("ListAudit: %+v err=%v", audit, err)
	}
}
