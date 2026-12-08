package primitives

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func attentionFixture(t *testing.T) (*Store, context.Context) {
	t.Helper()
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	for _, id := range []string{"human", "other", "placer", "preferred"} {
		kind := "agent"
		if id == "human" || id == "other" {
			kind = "human"
		}
		_, err = ws.DB().Exec(`INSERT INTO actors(id,display_name,created_at) VALUES(?,?,?)`, id, id, time.Now().Format(time.RFC3339Nano))
		if err != nil {
			t.Fatal(err)
		}
		_, err = ws.DB().Exec(`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES(?,?,?,?,?,?)`, id+"-id", id, id, time.Now().Format(time.RFC3339Nano), time.Now().Format(time.RFC3339Nano), `{"principal_kind":"`+kind+`"}`)
		if err != nil {
			t.Fatal(err)
		}
	}
	return s, ctx
}
func TestAttentionVisitsScopesTransitionsAndOrdering(t *testing.T) {
	s, ctx := attentionFixture(t)
	now := time.Now().UTC()
	initial := AttentionSnapshot{"card:a": {Title: "Loop", State: "working", Plan: map[string]any{"step": "todo"}, Metric: 0.8}}
	for _, scope := range []string{"builtin:initiatives", "document:first"} {
		if err := s.RecordAttentionVisit(ctx, "actor:human", scope, initial, now); err != nil {
			t.Fatal(err)
		}
	}
	current := AttentionSnapshot{"card:a": {Title: "Loop", State: "blocked", Plan: map[string]any{"step": "done"}, Metric: 0.9}}
	changes, err := s.AttentionVisitChanges(ctx, "actor:human", "document:first", current, false)
	if err != nil || len(changes.Items) != 3 || len(changes.ChangedRefs) != 1 {
		t.Fatal(changes, err)
	}
	if err = s.RecordAttentionVisit(ctx, "actor:human", "document:first", current, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	repeat, err := s.AttentionVisitChanges(ctx, "actor:human", "document:first", current, false)
	if err != nil || *repeat.Since != *changes.Since || len(repeat.Items) != 3 {
		t.Fatal(repeat, err)
	}
	for _, pair := range [][2]string{{"actor:other", "document:first"}, {"actor:human", "document:second"}, {"actor:human", "builtin:overview"}} {
		d, err := s.AttentionVisitChanges(ctx, pair[0], pair[1], current, false)
		if err != nil || d.Since != nil || len(d.Items) != 0 {
			t.Fatal(d, err)
		}
	}
	// Decoder normalization avoids false typed-struct vs JSON-map changes.
	raw, _ := json.Marshal(initial)
	var decoded AttentionSnapshot
	json.Unmarshal(raw, &decoded)
	d, err := s.AttentionVisitChanges(ctx, "actor:human", "builtin:initiatives", decoded, false)
	if err != nil || len(d.Items) != 0 {
		t.Fatal(d, err)
	}
}
func TestAttentionWorkSnapshotCapturesRealLoopMetricMoves(t *testing.T) {
	s, ctx := attentionFixture(t)
	w, err := s.CreateWork(ctx, "placer", "", map[string]any{"title": "Measured loop", "goal": map[string]any{"metric": "score", "direction": "up"}})
	if err != nil {
		t.Fatal(err)
	}
	run := func(id string, value float64) {
		t.Helper()
		_, err := s.AppendEvent(ctx, "placer", map[string]any{"type": "run_recorded", "summary": "Measured", "refs": []string{anyStringValue(w["ref"])}, "payload": map[string]any{"run_id": id, "outcome": "measured", "metrics": map[string]any{"score": value}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	run("first", 0.8)
	now := time.Now().UTC()
	before, truncated, err := s.AttentionWorkSnapshot(ctx, now)
	if err != nil || truncated {
		t.Fatal(before, truncated, err)
	}
	if before[anyStringValue(w["ref"])].Metric != 0.8 {
		t.Fatal("missing actual goal value", before)
	}
	if err = s.RecordAttentionVisit(ctx, "actor:human", "builtin:initiatives", before, now); err != nil {
		t.Fatal(err)
	}
	run("next", 0.9)
	after, truncated, err := s.AttentionWorkSnapshot(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	changes, err := s.AttentionVisitChanges(ctx, "actor:human", "builtin:initiatives", after, truncated)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, change := range changes.Items {
		if change.Kind == "metric_moved" && change.From == 0.8 && change.To == 0.9 {
			found = true
		}
	}
	if !found {
		t.Fatal(changes)
	}
}
