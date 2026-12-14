package visualreport

import (
	"encoding/json"
	"strings"
	"testing"
)

func reportWithPanel(t *testing.T, panel map[string]any) []byte {
	t.Helper()
	root := map[string]any{"kind": Kind, "schema_version": Version, "title": "Schema", "summary": "Examples", "generated_at": "2026-10-01T00:00:00Z", "projects": []any{map[string]any{"id": "project-a", "title": "Project A", "summary": "Examples", "outcome": "Valid"}}, "sources": []any{}, "panels": []any{panel}}
	raw, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSchemaExamplesAreValid(t *testing.T) {
	for _, typ := range PanelTypes() {
		schema, ok := DescribePanel(typ)
		if !ok {
			t.Fatalf("%s: not described", typ)
		}
		if result := Validate(reportWithPanel(t, schema.Example)); !result.Valid {
			t.Errorf("%s example is invalid: %v", typ, result.Errors)
		}
		if schema.Live && typ != "live-timeline" && schema.QueryFields == nil {
			t.Errorf("%s: live type without query fields", typ)
		}
		if !schema.Live && len(schema.Shapes["data"].Required) == 0 {
			t.Errorf("%s: authored type without a data shape", typ)
		}
		for field, note := range schema.QueryFields {
			if note == "" {
				t.Errorf("%s.%s: query field has no description", typ, field)
			}
		}
	}
	if _, ok := DescribePanel("tooltip"); ok {
		t.Fatal("unknown panel type described")
	}
}

// The schema's shapes are the validator's tables: an example that adds a field
// the schema does not list is rejected, and dropping a required field is too.
func TestSchemaShapesMatchValidator(t *testing.T) {
	callout, _ := DescribePanel("callout")
	data := callout.Shapes["data"]
	if strings.Join(data.Required, ",") != "tone,text" || strings.Join(data.Optional, ",") != "label" || len(data.Enums["tone"]) != 4 {
		t.Fatalf("callout shape: %#v", data)
	}
	chart, _ := DescribePanel("chart")
	line := chart.Shapes["data.option.series[type=line]"]
	if !contains(line.Optional, "markLine") || contains(line.Optional, "tooltip") || line.Enums["step"] == nil {
		t.Fatalf("line series shape: %#v", line)
	}
	graph := chart.Shapes["data.option.series[type=graph]"]
	if !contains(graph.Required, "layout") || contains(graph.Optional, "layout") {
		t.Fatalf("graph layout must be listed as required: %#v", graph)
	}
	for _, path := range []string{"data.option", "data.option.legend", "data.option.xAxis[]", "data.option.yAxis[]", "data.option.*Axis[].axisLabel", "data.option.series[type=pie].data[]", "data.option.series[type=sankey].links[]", "data.option.series[type=treemap].data[]"} {
		if _, ok := chart.Shapes[path]; !ok {
			t.Errorf("chart schema omits %s", path)
		}
	}
	asks, _ := DescribePanel("live-asks")
	if len(asks.QueryFields) != len(liveQueryFields["live-asks"]) || asks.QueryFields["answered_within_hours"] == "" {
		t.Fatalf("live-asks query fields: %#v", asks.QueryFields)
	}
	document := DocumentShapes()
	for _, typ := range LayoutNodeTypes() {
		if _, ok := document["layout "+typ]; !ok {
			t.Errorf("document shapes omit layout %s", typ)
		}
	}
	if len(document["panels[]"].Enums["type"]) != len(PanelTypes()) {
		t.Fatalf("panel type enum: %#v", document["panels[]"].Enums)
	}
}
