package visualreport

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	MaxEmbeddedPanels = 4
	MaxEmbeddedBytes  = 64 * 1024
)

// ValidationResult is the outcome of checking panels outside a report.
type ValidationResult struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors"`
}

// embeddedDefaults fills the report bookkeeping that an embedded panel may
// omit. Keep it in step with askVisualPanels in web-ui/src/lib/askVisuals.js.
func embeddedDefaults(index int) map[string]any {
	return map[string]any{
		"id": fmt.Sprintf("visual-%d", index+1), "project_id": "ask", "author": "agent", "provenance": "reported",
		"observed_at": nil, "freshness": "unknown", "source_ids": []any{},
	}
}

// json.Marshal escapes these characters when a stored panel is encoded. Count
// them as authored, so storing a panel cannot push it over the limit.
var authoredSize = strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&", `\u2028`, "\u2028", `\u2029`, "\u2029")

// ValidateEmbeddedPanels checks panels attached to another record, such as an
// ask, with the snapshot rules dashboards use. Each panel needs type, title and
// static data. There is no report around them, so bindings to sources or views
// have nothing to resolve against and are rejected.
func ValidateEmbeddedPanels(raw []json.RawMessage) ValidationResult {
	v := validator{errors: []string{}}
	size := 0
	for _, panel := range raw {
		size += len(authoredSize.Replace(string(panel)))
	}
	switch {
	case len(raw) > MaxEmbeddedPanels:
		v.add("panels", fmt.Sprintf("must be an array with 0–%d items", MaxEmbeddedPanels))
	case size > MaxEmbeddedBytes:
		v.add("panels", "exceed the 64 KiB size limit")
	}
	if len(raw) == 0 || len(v.errors) > 0 {
		return ValidationResult{Valid: len(v.errors) == 0, Errors: v.errors}
	}
	panels, projects, seen := []any{}, []any{}, map[string]bool{}
	for i, content := range raw {
		path := fmt.Sprintf("panels[%d]", i)
		var panel map[string]any
		if json.Unmarshal(content, &panel) != nil || panel == nil {
			v.add(path, "must be an object")
			continue
		}
		for _, field := range []string{"source", "fallback", "query"} {
			if _, exists := panel[field]; exists {
				v.add(path+"."+field, "is not available in an embedded panel; use static data")
			}
		}
		for field, value := range embeddedDefaults(i) {
			if _, exists := panel[field]; !exists {
				panel[field] = value
			}
		}
		if id, ok := panel["project_id"].(string); ok && !seen[id] {
			seen[id] = true
			projects = append(projects, map[string]any{"id": id, "title": "Ask", "summary": "Ask", "outcome": "Ask"})
		}
		panels = append(panels, panel)
	}
	if len(v.errors) == 0 {
		v.report(map[string]any{
			"kind": Kind, "schema_version": float64(Version), "title": "Ask", "summary": "Ask",
			"generated_at": "2000-01-01T00:00:00Z", "projects": projects, "sources": []any{}, "panels": panels,
		}, true)
	}
	return ValidationResult{Valid: len(v.errors) == 0, Errors: v.errors}
}
