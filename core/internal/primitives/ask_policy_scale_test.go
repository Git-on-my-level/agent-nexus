package primitives_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/blob"
	p "agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/testutil/perfguard"
)

func TestPerformanceAskPolicyFilingAndOrient(t *testing.T) {
	if testing.Short() || os.Getenv("ANX_PERFORMANCE_TEST") != "1" {
		t.Skip("set ANX_PERFORMANCE_TEST=1 for the ask policy read budget")
	}
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	db := ws.DB()
	backend := blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir)
	store := p.NewStore(db, backend, ws.Layout().ArtifactContentDir)
	card, err := store.CreateWork(ctx, "requester", "", map[string]any{"title": "Ask policy budget"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO ask_policy(version,status,rules_json,digest,created_by,created_at)
		VALUES(1,'active','{"ask":{"require":["topic","by"]},"lint":{"mode":"warn"}}','fixture','human','2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	pool, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store = p.NewStore(pool, backend, ws.Layout().ArtifactContentDir)
	scope := p.WithAccessScope(ctx, p.AccessScope{ActorID: "requester"})
	makeAsk := func(title string) map[string]any {
		return map[string]any{"type": "human_attention_requested", "thread_id": card["thread_id"], "summary": title,
			"refs": []string{fmt.Sprint(card["ref"])}, "payload": map[string]any{"kind": "ask", "title": title,
				"subject_ref": card["ref"], "requester_actor_id": "requester", "response_proposals": []string{"Proceed", "Wait"}}}
	}
	if _, err = store.AppendTaskAttentionEvent(scope, "requester", makeAsk("Warm policy and filing")); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{0, 4096} {
		if size > 0 {
			_, err = db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<4096)
				INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json)
				SELECT 'unrelated-ask-'||i,'unrelated-ask-'||i,'human_attention_requested','2026-01-01T00:00:00Z','other',?,'[]',
				json_object('payload',json_object('kind','ask','title','Unrelated '||i,'subject_ref','card:other')) FROM n`, card["thread_id"])
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, tc := range []struct {
			name                string
			maxQueries, maxRows int
			maxVM               uint64
			run                 func() error
		}{
			{"filing", 40, 256, 50000, func() error {
				_, e := store.AppendTaskAttentionEvent(scope, "requester", makeAsk(fmt.Sprintf("Measured filing %d", size)))
				return e
			}},
			{"dry_run", 16, 192, 50000, func() error {
				_, e := store.DryRunAsk(scope, auth.Principal{ActorID: "requester", PrincipalKind: "agent"}, makeAsk("Lint a sample"), "", time.Now())
				return e
			}},
			{"orient", 80, 512, 50000, func() error {
				_, e := store.Brief(p.WithReadTickSnapshot(scope), p.BriefReader{ActorID: "requester", Kind: "agent"}, time.Now())
				return e
			}},
		} {
			t.Run(fmt.Sprintf("%d/%s", size, tc.name), func(t *testing.T) {
				capture.Start()
				if err := tc.run(); err != nil {
					t.Fatal(err)
				}
				statements, queries, rows := capture.Stop()
				work := capture.Work()
				t.Logf("queries=%d rows=%d VM=%d fullscan=%d", queries, rows, work.VMSteps, work.FullScanSteps)
				if err := capture.WorkError(); err != nil {
					t.Fatal(err)
				}
				if queries > tc.maxQueries || rows > tc.maxRows || work.VMSteps > tc.maxVM {
					t.Fatalf("read budget exceeded: queries=%d rows=%d work=%+v", queries, rows, work)
				}
				for _, stmt := range statements {
					if _, err := perfguard.Explain(ctx, db, stmt); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
