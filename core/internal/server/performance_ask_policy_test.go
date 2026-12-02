package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/testutil/perfguard"
)

func TestAskPolicyProposalPageBudget(t *testing.T) {
	f := newAskPolicyFixture(t)
	// An unrelated private resource keeps scoped candidate checks active.
	round4PrivateCard(t, f.store, f.other.ActorID)
	db := f.ws.DB()
	if _, err := db.Exec(`WITH RECURSIVE seq(n) AS (
		VALUES(0) UNION ALL SELECT n+1 FROM seq WHERE n+1<4096
	)
	INSERT INTO events(id,handle,type,ts,actor_id)
	SELECT 'scale-event-'||n,'scale-event-'||n,'message_posted',?,? FROM seq`, perfguard.Timestamp, f.human.ActorID); err != nil {
		t.Fatal(err)
	}
	seedPerformanceAskPolicies(t, db, f.human.ActorID)
	pool, capture, err := perfguard.Open("file:" + f.ws.Layout().DatabasePath + "?_pragma=busy_timeout(20000)")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	h := NewHandler("ask-policy-budget", WithPrimitiveStore(primitives.NewStore(pool, nil, "")), WithAuthStore(auth.NewStore(pool)))
	req := httptest.NewRequest(http.MethodGet, "/ask-policy", nil)
	req.Header.Set("Authorization", "Bearer "+f.human.AccessToken)
	w := httptest.NewRecorder()
	capture.Start()
	h.ServeHTTP(w, req)
	_, queries, rows := capture.Stop()
	if err := capture.WorkError(); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("GET /ask-policy returned %d, want 200", w.Code)
	}
	validatePerformanceAskPolicies(t, w.Body.Bytes())
	for _, budget := range performanceBudgets(t) {
		if budget.Method == http.MethodGet && budget.Path == "/ask-policy" {
			steps := capture.Work().VMSteps
			t.Logf("50 proposals with 400 refs: queries=%d rows=%d VM steps=%d", queries, rows, steps)
			if performanceCountsExceeded(budget, queries, rows, steps) {
				t.Fatalf("ask-policy budget exceeded: queries=%d/%d rows=%d/%d VM steps=%d/%d", queries, budget.MaxQueries, rows, budget.MaxRows, steps, budget.MaxVMSteps)
			}
			return
		}
	}
	t.Fatal("missing GET /ask-policy route budget")
}

func seedPerformanceAskPolicies(t *testing.T, db *sql.DB, owner string) {
	t.Helper()
	// The fixture owner can read the first 400 scale events. Populate the full
	// page with distinct refs so deduplication cannot hide evidence fan-out.
	_, err := db.ExecContext(context.Background(), `WITH RECURSIVE refs(n) AS (
		VALUES(0) UNION ALL SELECT n+1 FROM refs WHERE n+1<50*8
	)
	INSERT INTO ask_policy(version,status,rules_json,digest,source_quote,evidence_json,created_by,created_at)
	SELECT n/8+1,'proposed','{}','scale-policy','Scale source quote',
		json_group_array('event:scale-event-'||n),?,?
	FROM refs GROUP BY n/8
	ON CONFLICT(version) DO NOTHING`, owner, perfguard.Timestamp)
	if err != nil {
		t.Fatal(err)
	}
}

func validatePerformanceAskPolicies(t *testing.T, body []byte) {
	t.Helper()
	var page struct {
		Proposed []primitives.AskPolicyVersion `json:"proposed"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Proposed) != 50 {
		t.Fatalf("ask policy fixture returned %d proposals, want 50", len(page.Proposed))
	}
	seen := make(map[string]struct{}, 400)
	for _, p := range page.Proposed {
		if len(p.Evidence) != 8 || p.SourceQuote != "Scale source quote" {
			t.Fatalf("proposal %d returned %d evidence refs and quote %q", p.Version, len(p.Evidence), p.SourceQuote)
		}
		for _, ref := range p.Evidence {
			seen[ref] = struct{}{}
		}
	}
	if len(seen) != 400 {
		t.Fatalf("ask policy fixture returned %d distinct evidence refs, want 400", len(seen))
	}
}
