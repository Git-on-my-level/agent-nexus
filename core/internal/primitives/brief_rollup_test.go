package primitives

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestBriefRollupFullIsByteIdentical(t *testing.T) {
	full := sampleBriefRollup()
	before, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	applyBriefRollup(false, full)
	after, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("full rollup changed:\n%s\n%s", before, after)
	}
}

func TestBriefRollupSummaryCapsOrdersAndDropsWorkstreams(t *testing.T) {
	full := sampleBriefRollup()
	applyBriefRollup(true, full)
	if full.Total != 12 || full.PastPromise != 2 || full.NeedingViewer != 2 {
		t.Fatalf("scalars changed: %+v", full)
	}
	if full.ByState["moving"] != 12 || full.EarliestPromiseAt == nil || *full.EarliestPromiseAt != "2026-01-01T00:00:00Z" {
		t.Fatalf("counts or promise changed: %+v", full)
	}
	if len(full.Workstreams) != 0 || !full.HasMore {
		t.Fatalf("workstreams=%d has_more=%v", len(full.Workstreams), full.HasMore)
	}
	if len(full.Children) != briefRollupChildCap {
		t.Fatalf("children=%d", len(full.Children))
	}
	want := []string{"c1", "c3", "c7", "c0", "c2", "c4", "c5", "c6", "c8", "c9"}
	for i, ref := range want {
		child := full.Children[i]
		if child.Ref != ref || child.Rollup != nil {
			t.Fatalf("child %d = %+v", i, child)
		}
	}
	raw, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(raw) {
		t.Fatal("invalid json")
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	streams, ok := decoded["workstreams"].([]any)
	if !ok || len(streams) != 0 {
		t.Fatalf("workstreams json = %#v", decoded["workstreams"])
	}
}

func TestBriefRollupSummaryKeepsHasMoreAndEmptyWorkstreams(t *testing.T) {
	kept := &WorkRollup{Total: 1, ByState: map[string]int{"moving": 1}, Children: []WorkChild{{Ref: "only", State: "moving", Rollup: emptyWorkRollup()}}, Workstreams: []WorkChild{}}
	applyBriefRollup(true, kept)
	if kept.HasMore || len(kept.Children) != 1 || kept.Children[0].Rollup != nil || len(kept.Workstreams) != 0 {
		t.Fatalf("small rollup = %+v", kept)
	}
	hidden := &WorkRollup{Total: 3, HasMore: true, ByState: map[string]int{}, Children: []WorkChild{{Ref: "visible", State: "moving"}}, Workstreams: []WorkChild{}}
	applyBriefRollup(true, hidden)
	if !hidden.HasMore || len(hidden.Children) != 1 {
		t.Fatalf("hidden children lost has_more: %+v", hidden)
	}
}

func applyBriefRollup(summary bool, rollup *WorkRollup) {
	if summary {
		summarizeBriefRollup(rollup)
	}
}

func sampleBriefRollup() *WorkRollup {
	children := make([]WorkChild, 12)
	for i := range children {
		children[i] = WorkChild{Ref: fmt.Sprintf("c%d", i), Title: "t", State: "moving", Rollup: emptyWorkRollup()}
	}
	children[1].PastPromise = true
	children[1].NeedsViewer = true
	children[3].PastPromise = true
	children[7].NeedsViewer = true
	at := "2026-01-01T00:00:00Z"
	return &WorkRollup{
		Total:             12,
		ByState:           map[string]int{"moving": 12},
		PastPromise:       2,
		NeedingViewer:     2,
		Workstreams:       []WorkChild{{Ref: "ws", Title: "stream", State: "moving", Rollup: emptyWorkRollup()}},
		Children:          children,
		EarliestPromiseAt: &at,
	}
}
