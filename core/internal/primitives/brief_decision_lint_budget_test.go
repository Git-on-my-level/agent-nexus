package primitives_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	p "agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/testutil/perfguard"
)

func TestPerformanceBriefDecisionLintReadBudget(t *testing.T) {
	if testing.Short() || os.Getenv("ANX_PERFORMANCE_TEST") != "1" {
		t.Skip("set ANX_PERFORMANCE_TEST=1 for the decision lint read budget")
	}
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	db := ws.DB()
	store := p.NewTestStore(db, ws.Layout().ArtifactContentDir)
	card, err := store.CreateWork(ctx, "requester", "", map[string]any{"title": "Decision lint budget"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
		INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json)
		SELECT 'decision-'||i,'decision-'||i,'human_attention_requested','2026-12-01T00:00:00Z','requester',?,'[]',
		json_object('payload',json_object('kind','ask','title','Decision '||i,'recipient_actor_id','reader')) FROM n`, p.BriefSectionLimit, card["thread_id"]); err != nil {
		t.Fatal(err)
	}
	const lint = `{"policy_version":1,"mode":"warn","findings":[{"code":"missing_by","severity":"error","level":"warn","message":"Supply an explicit decision deadline."}]}`
	if _, err = db.Exec(`INSERT INTO ask_lint_findings(ask_id,policy_version,mode,codes,findings_json,created_at)
		SELECT ask_id,1,'warn','missing_by',?,'2026-12-01T00:00:00Z' FROM brief_asks`, lint); err != nil {
		t.Fatal(err)
	}
	pool, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store = p.NewTestStore(pool, ws.Layout().ArtifactContentDir)
	scope := p.WithRequestAccessScope(ctx, p.AccessScope{ActorID: "reader"})
	reader := p.BriefReader{ActorID: "reader", Kind: "human"}
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	for _, unrelated := range []int{0, 4096} {
		if unrelated > 0 {
			if _, err = db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
				INSERT INTO ask_lint_findings(ask_id,policy_version,mode,codes,findings_json,created_at)
				SELECT 'unrelated-'||i,1,'warn','missing_by',?,'2026-12-01T00:00:00Z' FROM n`, unrelated, lint); err != nil {
				t.Fatal(err)
			}
		}
		for _, tc := range []struct {
			name string
			asks int
			read func(context.Context) error
		}{
			{"brief", p.BriefSectionLimit, func(ctx context.Context) error {
				_, err := store.Brief(ctx, reader, now)
				return err
			}},
			{"page-50", p.BriefSectionLimit, func(ctx context.Context) error {
				_, _, _, err := store.BriefDecisionPage(ctx, reader, now, p.BriefSectionLimit, "")
				return err
			}},
			{"page-1", 1, func(ctx context.Context) error {
				_, _, _, err := store.BriefDecisionPage(ctx, reader, now, 1, "")
				return err
			}},
			{"permalink", 1, func(ctx context.Context) error {
				_, err := store.BriefDecision(ctx, reader, now, "decision-1")
				return err
			}},
		} {
			t.Run(fmt.Sprintf("%d/%s", unrelated, tc.name), func(t *testing.T) {
				readCtx, closeRead, err := store.BeginResourceRead(scope)
				if err != nil {
					t.Fatal(err)
				}
				defer closeRead()
				capture.Start()
				err = tc.read(readCtx)
				statements, _, _ := capture.Stop()
				if err != nil {
					t.Fatal(err)
				}
				var reads []perfguard.Statement
				for _, stmt := range statements {
					if strings.Contains(stmt.SQL, "ask_lint_findings") {
						reads = append(reads, stmt)
					}
				}
				if len(reads) != 1 {
					t.Fatalf("got %d lint lookups, want one per decision page", len(reads))
				}
				assertBriefDecisionLintReadBudget(t, ctx, pool, capture, reads[0], tc.asks)
			})
		}
	}
}

func assertBriefDecisionLintReadBudget(t *testing.T, ctx context.Context, db *sql.DB, capture *perfguard.Capture, stmt perfguard.Statement, asks int) {
	t.Helper()
	plan, err := perfguard.Explain(ctx, db, stmt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(plan, "\n"), "sqlite_autoindex_ask_lint_findings_1 (ask_id=?)") {
		t.Fatalf("lint lookup did not seek by ask ID: %v", plan)
	}
	capture.Start()
	rows, err := db.QueryContext(ctx, stmt.SQL, stmt.Args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	_, queries, rowCount := capture.Stop()
	work := capture.Work()
	if err := capture.WorkError(); err != nil {
		t.Fatal(err)
	}
	if queries != 1 || rowCount != asks || work.FullScanSteps != 0 || work.VMSteps > uint64(150+80*asks) {
		t.Fatalf("lint lookup for %d asks: queries=%d rows=%d work=%+v", asks, queries, rowCount, work)
	}
	t.Logf("lint lookup: queries=%d rows=%d VM=%d full scans=%d", queries, rowCount, work.VMSteps, work.FullScanSteps)
}
