package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/plans"
	"agent-nexus-core/internal/primitives"
)

func TestAttentionDocumentSnapshotMergesPlanAndLoopMetric(t *testing.T) {
	requireIntegrationTest(t)
	h := newPrimitivesTestServer(t)
	store := h.primitiveStore.(*primitives.Store)
	ctx := context.Background()
	work, err := store.CreateWork(ctx, "alice", "", map[string]any{"title": "Measured initiative", "goal": map[string]any{"metric": "score", "direction": "up"}})
	if err != nil {
		t.Fatal(err)
	}
	plan := plans.Plan{Steps: []plans.Step{{ID: "build", Title: "Build", After: []string{}}}}
	if err = store.SetCardPlan(ctx, "alice", anyString(work["id"]), anyString(work["updated_at"]), plan); err != nil {
		t.Fatal(err)
	}
	run := func(id string, score float64) {
		t.Helper()
		if _, err := store.AppendEvent(ctx, "alice", map[string]any{"type": "run_recorded", "summary": "Measured", "refs": []string{anyString(work["ref"])}, "payload": map[string]any{"run_id": id, "outcome": "measured", "metrics": map[string]any{"score": score}}}); err != nil {
			t.Fatal(err)
		}
	}
	report := `{"kind":"anx.visual-report","schema_version":1,"title":"Launch","summary":"Progress","generated_at":"2026-10-04T12:00:00Z","projects":[{"id":"launch","title":"Launch","summary":"Ship","outcome":"Delivery"}],"sources":[],"panels":[{"id":"progress","project_id":"launch","type":"live-initiatives","title":"Progress","author":"Test","provenance":"reported","observed_at":null,"freshness":"unknown","source_ids":[],"data":{}},{"id":"loops","project_id":"launch","type":"live-loops","title":"Loops","author":"Test","provenance":"reported","observed_at":null,"freshness":"unknown","source_ids":[],"data":{}}]}`
	doc, _, err := store.CreateDocument(ctx, "alice", map[string]any{"title": "Measured dashboard"}, report, "text", nil)
	if err != nil {
		t.Fatal(err)
	}
	run("before", 0.8)
	scope := "document:" + anyString(doc["id"])
	now := time.Now().UTC()
	request := httptest.NewRequest(http.MethodGet, "/attention/changes", nil)
	opts := handlerOptions{primitiveStore: store}
	before, truncated, err := attentionDashboardSnapshot(request, opts, store, scope, now)
	if err != nil || truncated || len(before) != 1 || before[anyString(work["ref"])].Metric != 0.8 || before[anyString(work["ref"])].Plan == nil {
		t.Fatalf("snapshot=%+v truncated=%v err=%v", before, truncated, err)
	}
	if err = store.RecordAttentionVisit(ctx, "actor:alice", scope, before, now); err != nil {
		t.Fatal(err)
	}
	run("after", 0.9)
	plan.Steps[0].Status = "done"
	raw, _ := json.Marshal(plan)
	if _, err = h.workspace.DB().Exec(`UPDATE card_plans SET body_json=? WHERE card_id=?`, string(raw), work["id"]); err != nil {
		t.Fatal(err)
	}
	after, truncated, err := attentionDashboardSnapshot(request, opts, store, scope, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	changes, err := store.AttentionVisitChanges(ctx, "actor:alice", scope, after, truncated)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, change := range changes.Items {
		kinds[change.Kind] = true
		if change.Kind == "metric_moved" && (change.From != 0.8 || change.To != 0.9) {
			t.Fatal(change)
		}
	}
	if !kinds["metric_moved"] || !kinds["plan_changed"] {
		t.Fatal(changes)
	}
}

func TestAttentionDocumentVisitsHaveIndependentBaselines(t *testing.T) {
	requireIntegrationTest(t)
	h := newPrimitivesTestServer(t)
	store := h.primitiveStore.(*primitives.Store)
	ctx := context.Background()
	work, err := store.CreateWork(ctx, "alice", "", map[string]any{"title": "Dashboard initiative"})
	if err != nil {
		t.Fatal(err)
	}
	plan := plans.Plan{Steps: []plans.Step{{ID: "build", Title: "Build", After: []string{}}}}
	if err = store.SetCardPlan(ctx, "alice", anyString(work["id"]), anyString(work["updated_at"]), plan); err != nil {
		t.Fatal(err)
	}
	report := `{"kind":"anx.visual-report","schema_version":1,"title":"Launch","summary":"Progress","generated_at":"2026-10-04T12:00:00Z","projects":[{"id":"launch","title":"Launch","summary":"Ship","outcome":"Delivery"}],"sources":[],"panels":[{"id":"progress","project_id":"launch","type":"live-initiatives","title":"Progress","author":"Test","provenance":"reported","observed_at":null,"freshness":"unknown","source_ids":[],"data":{}}]}`
	docs := []map[string]any{}
	for _, name := range []string{"first", "second"} {
		doc, _, err := store.CreateDocument(ctx, "alice", map[string]any{"title": name}, report, "text", nil)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, doc)
	}
	call := func(method, scope string) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"scope_ref": scope})
		path := "/attention/visits"
		if method == http.MethodGet {
			path = "/attention/changes?scope_ref=" + scope
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		cacheAuthenticatedPrincipal(req, &auth.Principal{AgentID: "alice", ActorID: "alice", PrincipalKind: "human"})
		opts := handlerOptions{primitiveStore: store}
		attachResourceAccessScope(req, opts)
		out := httptest.NewRecorder()
		if method == http.MethodGet {
			handleAttentionChanges(out, req, opts)
		} else {
			handleAttentionVisit(out, req, opts)
		}
		if out.Code != 200 {
			t.Fatalf("status=%d %s", out.Code, out.Body.String())
		}
		var value map[string]any
		if err = json.Unmarshal(out.Body.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	first, second := anyString(docs[0]["ref"]), anyString(docs[1]["ref"])
	call(http.MethodPost, first)
	if d := call(http.MethodGet, second); d["since"] != nil {
		t.Fatal("visit leaked across dashboards", d)
	}
	plan.Steps[0].Status = "done"
	raw, _ := json.Marshal(plan)
	if _, err = h.workspace.DB().Exec(`UPDATE card_plans SET body_json=?,updated_at='2026-10-23T12:00:00Z' WHERE card_id=?`, string(raw), work["id"]); err != nil {
		t.Fatal(err)
	}
	changed := call(http.MethodGet, first)
	if changed["since"] == nil || len(changed["changed_refs"].([]any)) != 1 {
		t.Fatal(changed)
	}
	again := call(http.MethodGet, first)
	if again["since"] != changed["since"] || len(again["items"].([]any)) == 0 {
		t.Fatal("read advanced baseline", again)
	}
	call(http.MethodPost, first)
	if d := call(http.MethodGet, first); len(d["items"].([]any)) != 0 {
		t.Fatal("seen changes repeated", d)
	}
}
