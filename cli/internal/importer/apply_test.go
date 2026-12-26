package importer

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyRejectsPathTraversalInPlanObjectKindOrKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		obj  PlanObject
	}{
		{name: "key traversal", obj: PlanObject{Kind: "doc", Key: "../../escape", Create: map[string]any{"title": "bad"}}},
		{name: "kind traversal", obj: PlanObject{Kind: "../escape", Key: "doc-1", Create: map[string]any{"title": "bad"}}},
		{name: "key slash", obj: PlanObject{Kind: "doc", Key: "sub/doc-1", Create: map[string]any{"title": "bad"}}},
		{name: "key backslash", obj: PlanObject{Kind: "doc", Key: `sub\doc-1`, Create: map[string]any{"title": "bad"}}},
		{name: "empty key", obj: PlanObject{Kind: "doc", Key: "", Create: map[string]any{"title": "bad"}}},
		{name: "dotdot key", obj: PlanObject{Kind: "doc", Key: "..", Create: map[string]any{"title": "bad"}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			planPath := filepath.Join(dir, "plan.json")
			outDir := filepath.Join(dir, "out")
			if err := writeJSON(planPath, ImportPlan{Objects: []PlanObject{tc.obj}}); err != nil {
				t.Fatal(err)
			}
			_, err := Apply(ApplyOptions{PlanPath: planPath, OutDir: outDir}, nil)
			if err == nil || !strings.Contains(err.Error(), "invalid plan object") {
				t.Fatalf("expected invalid plan object error, got %v", err)
			}
		})
	}
}
