package primitives

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
)

func accessRequestFixture(t *testing.T, ctx context.Context) (*storage.Workspace, auth.Principal) {
	t.Helper()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	actor := auth.Principal{AgentID: "requester", ActorID: "requester-actor", Username: "Requester", PrincipalKind: string(auth.PrincipalKindAgent)}
	if _, err := ws.DB().ExecContext(ctx, `INSERT INTO agents(id,actor_id,username,metadata_json,created_at,updated_at) VALUES(?,?,?,'{"principal_kind":"agent"}','now','now')`, actor.AgentID, actor.ActorID, actor.Username); err != nil {
		t.Fatal(err)
	}
	return ws, actor
}

func TestCreateAccessRequestReplaysAfterConcurrentInsert(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, actor := accessRequestFixture(t, ctx)
	// Production writers use BEGIN IMMEDIATE. Use deferred transactions here
	// to force both requests to read before either attempts the first write.
	dsn := url.URL{Scheme: "file", Path: ws.Layout().DatabasePath}
	db, err := sql.Open("sqlite", dsn.String()+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s := NewTestStore(db, ws.Layout().ArtifactContentDir)
	ready := make(chan struct{}, 2)
	start := make(chan struct{})
	type result struct {
		request AccessRequest
		err     error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			firstWrite := true
			requestCtx := resourceaccess.WithPolicy(ctx, resourceaccess.Policy{
				Read: func(query string) string { return query },
				Check: func(ctx context.Context, _ resourceaccess.QueryRower, _ any) error {
					if firstWrite {
						firstWrite = false
						ready <- struct{}{}
						select {
						case <-start:
						case <-ctx.Done():
							return ctx.Err()
						}
					}
					return nil
				},
			})
			request, err := s.CreateAccessRequest(requestCtx, actor, []string{auth.GrantAccessAdmin}, "Same request")
			results <- result{request, err}
		}()
	}
	for range 2 {
		select {
		case <-ready:
		case r := <-results:
			t.Fatalf("request ended before reaching the write: %+v", r)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.request.ID == "" || first.request.ID != second.request.ID {
		t.Fatalf("expected two replies for one request: %+v, %+v", first, second)
	}
	var requests, events, audits int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM access_requests),
		(SELECT count(*) FROM events WHERE type='human_attention_requested'),
		(SELECT count(*) FROM auth_audit_events WHERE event_type='access_request_submitted')`).Scan(&requests, &events, &audits); err != nil || requests != 1 || events != 1 || audits != 1 {
		t.Fatalf("stored %d requests, %d source events, and %d audits: %v", requests, events, audits, err)
	}
}

func TestAccessRequestExpiryContinuesAfterLostResolutionClaim(t *testing.T) {
	ctx := context.Background()
	ws, actor := accessRequestFixture(t, ctx)
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	grants := []string{auth.GrantAccessAdmin}
	contended, err := s.CreateAccessRequest(ctx, actor, grants, "Competing decision")
	if err != nil {
		t.Fatal(err)
	}
	db := ws.DB()
	if _, err := db.ExecContext(ctx, `UPDATE access_requests SET expires_at='2000-01-01T00:00:00Z' WHERE id=?`, contended.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO access_requests(id,principal_id,actor_id,username,grants_json,reason,created_at,expires_at,request_event_id,inbox_item_id)
		SELECT 'orphaned',principal_id,actor_id,username,grants_json,'Missing source',created_at,'2000-01-02T00:00:00Z','missing-event','missing-inbox' FROM access_requests WHERE id=?`, contended.ID); err != nil {
		t.Fatal(err)
	}
	// Inject the lost claim just after the automatic withdrawal event is written.
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER simulate_competing_response BEFORE INSERT ON human_attention_request_resolutions
		WHEN NEW.request_event_id=(SELECT request_event_id FROM access_requests WHERE reason='Competing decision')
		BEGIN SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatal(err)
	}
	newRequest, err := s.CreateAccessRequest(ctx, actor, grants, "Fresh request")
	if err != nil || newRequest.Status != "pending" || newRequest.ID == contended.ID {
		t.Fatalf("new request: %+v, %v", newRequest, err)
	}
	if err := s.ExpireAccessRequests(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	var status, decidedAt string
	if err := db.QueryRowContext(ctx, `SELECT status,decided_at FROM access_requests WHERE id='orphaned'`).Scan(&status, &decidedAt); err != nil || status != "expired" || decidedAt == "" {
		t.Fatalf("orphaned request status = %q, decided_at = %q, err = %v", status, decidedAt, err)
	}
	var withdrawals, audits int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM events WHERE type='human_attention_withdrawn' AND json_extract(payload_json,'$.payload.request_event_id')=?),
		(SELECT count(*) FROM auth_audit_events WHERE event_type='access_request_expired' AND json_extract(metadata_json,'$.request_id')='orphaned')`, strings.TrimPrefix(contended.RequestEventRef, "event:")).Scan(&withdrawals, &audits); err != nil || withdrawals != 0 || audits != 1 {
		t.Fatalf("stored %d competing withdrawals and %d orphan expiry audits: %v", withdrawals, audits, err)
	}
}
