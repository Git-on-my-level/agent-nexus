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

func TestPrivateAccessIndexAdminRequiresHumanSessionAndAuditsChanges(t *testing.T) {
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
	// Mode strings are administrative input, even if they also name private resources.
	exec(`INSERT INTO threads(id,handle,body_json,updated_at,updated_by) VALUES('compare','compare',?,'2026-01-01T00:00:00Z',?)`,
		fmt.Sprintf(`{"pm_actor_id":%q}`, agent.ActorID), agent.ActorID)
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
		if want == http.StatusConflict && !strings.Contains(w.Body.String(), `"code":"index_not_ready"`) {
			t.Fatalf("readiness response: %s", w.Body)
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
		request(http.MethodPut, nonhuman.AccessToken, `{"mode":"on"}`, http.StatusForbidden)
		request(http.MethodPut, nonhuman.AccessToken, `invalid body`, http.StatusForbidden)
	}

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

	epoch := func() int64 {
		t.Helper()
		var version int64
		if err := db.QueryRowContext(ctx, `SELECT version FROM resource_access_epoch WHERE singleton=1`).Scan(&version); err != nil {
			t.Fatal(err)
		}
		return version
	}
	firstEpoch := epoch()
	request(http.MethodPut, human.AccessToken, `{"mode":"ON"}`, http.StatusBadRequest)
	request(http.MethodPut, human.AccessToken, `{"mode":"compare"}`, http.StatusConflict)
	request(http.MethodPut, human.AccessToken, `{"mode":"on"}`, http.StatusConflict)
	if epoch() != firstEpoch {
		t.Fatal("readiness rejection changed the authorization epoch")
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
	if status := request(http.MethodPut, human.AccessToken, `{"mode":"compare"}`, http.StatusOK); status.Mode != "compare" || status.Scan == nil {
		t.Fatalf("compare status: %+v", status)
	}
	changedEpoch := epoch()
	request(http.MethodPut, human.AccessToken, `{"mode":"compare"}`, http.StatusOK)
	if changedEpoch != firstEpoch+1 || epoch() != changedEpoch {
		t.Fatalf("mode writes advanced the epoch %d -> %d -> %d", firstEpoch, changedEpoch, epoch())
	}
	var prior, mode, actor string
	var auditCount int
	if err := db.QueryRowContext(ctx, `SELECT count(*),coalesce(max(json_extract(metadata_json,'$.previous_mode')),''),
coalesce(max(json_extract(metadata_json,'$.mode')),''),coalesce(max(actor_actor_id),'')
FROM auth_audit_events WHERE event_type='private_access_index_mode_changed'`).Scan(&auditCount, &prior, &mode, &actor); err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 || prior != "off" || mode != "compare" || actor != human.ActorID {
		t.Fatalf("audit count=%d old=%q new=%q actor=%q", auditCount, prior, mode, actor)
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
	request(http.MethodPut, human.AccessToken, `{"mode":"on"}`, http.StatusConflict)
	drain(ws.MaintainPrivateAccessProvenanceBatch)
	exec(`INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2) ON CONFLICT DO NOTHING`)
	request(http.MethodPut, human.AccessToken, `{"mode":"on"}`, http.StatusConflict)

	drain(ws.MaintainPrivateAccessBatch)
	before = request(http.MethodGet, human.AccessToken, "", http.StatusOK)
	if !before.Ready.Scan || !before.Ready.Provenance {
		t.Fatalf("readiness after both phases: %+v", before)
	}

	exec(`CREATE TRIGGER fail_private_access_audit BEFORE INSERT ON auth_audit_events
WHEN NEW.event_type='private_access_index_mode_changed' BEGIN SELECT RAISE(ABORT,'audit fixture'); END`)
	request(http.MethodPut, human.AccessToken, `{"mode":"on"}`, http.StatusInternalServerError)
	if status := request(http.MethodGet, human.AccessToken, "", http.StatusOK); status.Mode != "compare" || epoch() != changedEpoch {
		t.Fatalf("failed audit committed a mode change: %+v", status)
	}
	exec(`DROP TRIGGER fail_private_access_audit`)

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
	if status := request(http.MethodPut, human.AccessToken, `{"mode":"on"}`, http.StatusOK); status.Mode != "on" {
		t.Fatalf("on status: %+v", status)
	}
	if status := request(http.MethodPut, human.AccessToken, `{"mode":"off"}`, http.StatusOK); status.Mode != "off" {
		t.Fatalf("rollback status: %+v", status)
	}
}
