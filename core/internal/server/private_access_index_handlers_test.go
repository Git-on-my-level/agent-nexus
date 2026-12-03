package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/resourceaccess"
)

func TestPrivateAccessIndexStatusRequiresHumanSessionAndRejectsPut(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	db := ws.DB()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	human := seedHumanPrincipalForLockoutTest(t, ctx, db, "index-human", "index-human-actor", "index.human", "index-human-token")
	agent := seedMachinePrincipalForLockoutTest(t, ctx, db, "index-agent", "index-agent-actor", "index.agent", "index-agent-token")
	service := seedMachinePrincipalForLockoutTest(t, ctx, db, "index-service", "index-service-actor", "index.service", "index-service-token")
	exec(`UPDATE agents SET metadata_json='{"principal_kind":"agent","auth_admin":true,"grants":["access.admin"]}' WHERE id=?`, agent.AgentID)
	exec(`UPDATE agents SET metadata_json='{"principal_kind":"service","auth_admin":true,"grants":["access.admin"]}' WHERE id=?`, service.AgentID)
	authStore := auth.NewStore(db)
	for _, seed := range []lockoutPrincipalSeed{agent, service} {
		principal, err := authStore.AuthenticateAccessToken(ctx, seed.AccessToken)
		if err != nil || !slices.Contains(principal.Grants, auth.GrantAccessAdmin) {
			t.Fatalf("fixture lacks an access.admin bearer: %+v, %v", principal, err)
		}
	}
	exec(`INSERT INTO threads(id,handle,body_json,updated_at,updated_by) VALUES('index-root','index-root',?,'2026-01-01T00:00:00Z',?)`,
		fmt.Sprintf(`{"pm_actor_id":%q}`, human.ActorID), human.ActorID)
	exec(`INSERT INTO events(id,type,ts,actor_id) VALUES('index-event','custom','2026-01-01T00:00:00Z',?)`, human.ActorID)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}

	store := primitives.NewStore(db, nil, ws.Layout().ArtifactContentDir)
	handler := NewHandler("private-access-index-test", WithAuthStore(authStore), WithPrimitiveStore(store))
	request := func(method, token, body string, want int) auth.PrivateAccessIndexStatus {
		t.Helper()
		r := httptest.NewRequest(method, "/auth/access/index", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s status=%d want=%d: %s", method, w.Code, want, w.Body)
		}
		if method == http.MethodPut && w.Header().Get("Allow") != http.MethodGet {
			t.Fatalf("PUT Allow header = %q, want GET", w.Header().Get("Allow"))
		}
		var status auth.PrivateAccessIndexStatus
		if want == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
				t.Fatal(err)
			}
		}
		return status
	}
	request(http.MethodGet, "", "", http.StatusUnauthorized)
	for _, nonhuman := range []lockoutPrincipalSeed{agent, service} {
		request(http.MethodGet, nonhuman.AccessToken, "", http.StatusForbidden)
	}
	request(http.MethodPut, "", `{"mode":"off"}`, http.StatusMethodNotAllowed)
	request(http.MethodPut, human.AccessToken, `{"mode":"off"}`, http.StatusMethodNotAllowed)

	status := request(http.MethodGet, human.AccessToken, "", http.StatusOK)
	if status.Mode != "off" || status.PendingGeneration == nil || *status.PendingGeneration < 1 || status.Scan == nil || status.Scan.BatchesCompleted != 0 {
		t.Fatalf("initial status: %+v, scan=%+v", status, status.Scan)
	}
	generation := *status.PendingGeneration
	if done, err := ws.MaintainPrivateAccessBatch(ctx); err != nil || done {
		t.Fatalf("first seed batch done=%v: %v", done, err)
	}
	status = request(http.MethodGet, human.AccessToken, "", http.StatusOK)
	if status.PendingGeneration == nil || *status.PendingGeneration != generation || status.Scan == nil ||
		status.Scan.BatchesCompleted != 1 || !status.Scan.CursorStarted || status.Scan.Phase != 0 {
		t.Fatalf("seed progress: %+v, scan=%+v", status, status.Scan)
	}

	for i := 0; !status.Ready.Closure; i++ {
		if done, err := ws.MaintainPrivateAccessBatch(ctx); done || err != nil || i >= 100 {
			t.Fatalf("closure seeding did not finish: %t, %v", done, err)
		}
		status = request(http.MethodGet, human.AccessToken, "", http.StatusOK)
	}
	if !status.Ready.Roots || status.Ready.Scan || status.Ready.Provenance {
		t.Fatalf("readiness after seed: %+v", status)
	}
	if state, err := auth.SetPrivateAccessIndexMode(ctx, db, "compare"); err != nil || state.Mode != "compare" {
		t.Fatalf("enable compare for GET fixture: %+v, %v", state, err)
	}
	drain := func(batch func(context.Context) (bool, error)) {
		t.Helper()
		for i := 0; ; i++ {
			done, err := batch(ctx)
			if err != nil || i >= 100 {
				t.Fatalf("phase did not finish after %d batches: %v", i, err)
			}
			if done {
				return
			}
		}
	}
	// Ownership comparisons start with a seeded closure, even while the
	// spelling queue and historical provenance are pending.

	read := primitives.WithRequestAccessScope(primitives.WithPrivateAccessIndex(ctx), primitives.AccessScope{ActorID: human.ActorID})
	if _, err := store.GetEvent(read, "index-event"); err != nil {
		t.Fatal(err)
	}
	before := request(http.MethodGet, human.AccessToken, "", http.StatusOK)
	if before.Compare.Decisions <= status.Compare.Decisions {
		t.Fatalf("comparison did not start after seeding: %+v", before)
	}
	drain(ws.MaintainPrivateAccessBatch)
	status = request(http.MethodGet, human.AccessToken, "", http.StatusOK)
	if !status.Ready.Scan || status.Ready.Provenance || status.PendingGeneration != nil || status.Scan != nil {
		t.Fatalf("scan did not finish independently of provenance: %+v", status)
	}
	// Create a deliberate shadow mismatch and observe it through the ordinary
	// event reader. Compare mode continues to serve the released result.
	exec(`INSERT INTO ra_private_closure VALUES('event','index-event',1,''); DELETE FROM ra_private_change_log; DELETE FROM ra_private_pending_scan`)
	if _, err := store.GetEvent(read, "index-event"); err != nil {
		t.Fatalf("compare altered visibility: %v", err)
	}
	resourceaccess.TakePrivateAccessCompareCounts()
	status = request(http.MethodGet, human.AccessToken, "", http.StatusOK)
	if status.Compare.Decisions <= before.Compare.Decisions ||
		status.Compare.MismatchesByKind["event"] <= before.Compare.MismatchesByKind["event"] || status.Compare.LastMismatchAt == nil {
		t.Fatalf("compare status: %+v", status.Compare)
	}
}
