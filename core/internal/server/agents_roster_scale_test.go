package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"agent-nexus-core/internal/commandcenter"
	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/perfguard"
)

// Exercise the same complete roster that GET /agents requests, including its
// identity lookup. Adding older history must leave the result and work stable.
func TestPerformanceAgentsRosterHistory(t *testing.T) {
	requirePerformanceTest(t)
	checkRosterHistory(t, 1000)
}

func TestAgentsRosterGoldenAndHistory(t *testing.T) {
	checkRosterHistory(t, 3)
}

func checkRosterHistory(t *testing.T, agentCount int) {
	t.Helper()
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	db := ws.DB()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	const series = "WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i+1<?) "
	exec(series+"INSERT INTO actors SELECT printf('roster-%04d',i),'Agent','[]','now','{}' FROM n", agentCount)
	exec(series+"INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) SELECT id,id,id,'now','now','{}' FROM (SELECT printf('roster-%04d',i) id FROM n)", agentCount)
	measured, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer measured.Close()
	store := commandcenter.NewStore(measured, commandcenter.SQLIdentities{DB: measured})
	now := time.Date(2020, 1, 2, 12, 0, 0, 0, time.UTC)
	var first []commandcenter.Summary
	var queries int
	var steps uint64
	for _, batch := range []int{1, 9} {
		// Older rows are for the same returned actors, exercising each history index.
		ts := now.Add(-time.Duration(batch) * time.Minute).Format(time.RFC3339)
		prefix := series + ", fixture AS (SELECT printf('roster-%04d',i%?) agent,printf('history-%d-%05d',?,i) id FROM n) "
		exec(prefix+"INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) SELECT id,'run_recorded',?,agent,'[]','{}' FROM fixture", batch*agentCount, agentCount, batch, ts)
		exec(prefix+"INSERT INTO runs(id,handle,launcher,external_id,host_id,agent_id,adapter,state,liveness,result_collected,labels_json,last_observed_at) SELECT id,id,'fixture',id,'host',agent,'test','completed','stale',0,'[]',? FROM fixture", batch*agentCount, agentCount, batch, ts)
		capture.Start()
		roster, err := store.Roster(ctx, now)
		_, n, _ := capture.Stop()
		work := capture.Work()
		if err != nil || capture.WorkError() != nil || len(roster) != agentCount {
			t.Fatalf("roster=%d err=%v work=%v", len(roster), err, capture.WorkError())
		}
		t.Logf("history batch=%d queries=%d steps=%d", batch, n, work.VMSteps)
		if batch == 1 {
			first, queries, steps = roster, n, work.VMSteps
			actual, _ := json.MarshalIndent(roster[0], "", "  ")
			want, err := os.ReadFile("testdata/agents_roster_golden.json")
			if err != nil || string(actual)+"\n" != string(want) {
				t.Errorf("golden mismatch:\n%s", actual)
			}
			continue
		}
		if !reflect.DeepEqual(first, roster) || queries != n || steps != work.VMSteps {
			t.Fatalf("history changed result or work: %d/%d queries, %d/%d VM steps", queries, n, steps, work.VMSteps)
		}
		var budget struct {
			Queries int
			Steps   uint64
		}
		raw, err := os.ReadFile("testdata/agents_roster_budget.json")
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, &budget); err != nil {
			t.Fatal(err)
		}
		if n > budget.Queries || work.VMSteps > budget.Steps {
			t.Fatalf("budget exceeded: %d queries and %d steps", n, work.VMSteps)
		}
	}
}

func TestOpsHealthServesPublishedWALObservation(t *testing.T) {
	t.Setenv("ANX_SQLITE_WAL_WATCHDOG", "false")
	ws, err := storage.InitializeServingWorkspace(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	h := NewHandler("test", WithAllowLoopbackVerificationReads(true), WithOpsHealthValue("sqlite_wal", ws.WALHealth))
	req := httptest.NewRequest(http.MethodGet, "/ops/health", nil)
	req.RemoteAddr = "127.0.0.1:4242"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var body map[string]json.RawMessage
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &body) != nil {
		t.Fatal(rr.Code, rr.Body.String())
	}
	var health storage.WALHealth
	if err := json.Unmarshal(body["sqlite_wal"], &health); err != nil || health.IntervalSeconds != 0 || health.LogFrames != -1 || health.Pinned {
		t.Fatalf("disabled watchdog published %+v: %v", health, err)
	}
	data, err := os.ReadFile(filepath.Join(ws.Layout().LogsDir, "wal-health.json"))
	if err != nil || !bytes.Equal(bytes.TrimSpace(data), body["sqlite_wal"]) {
		t.Fatal(err, string(body["sqlite_wal"]), string(data))
	}
}
