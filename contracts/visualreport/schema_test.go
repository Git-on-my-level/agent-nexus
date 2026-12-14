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

func TestDiagnosticsNameFields(t *testing.T) {
	example, _ := DescribePanel("chart")
	panel := example.Example
	option := panel["data"].(map[string]any)["option"].(map[string]any)
	option["tooltip"] = map[string]any{}
	option["bad key<script>"] = true
	delete(option, "series")
	errors := strings.Join(Validate(reportWithPanel(t, panel)).Errors, "\n")
	if !strings.Contains(errors, "panels[0].data.option: required fields are missing: series") {
		t.Errorf("missing field not named: %s", errors)
	}
	if !strings.Contains(errors, "panels[0].data.option: contains unsupported fields: tooltip (1 more not shown)") {
		t.Errorf("unsupported fields not named safely: %s", errors)
	}

	source := map[string]any{"id": "s", "label": "Source", "observed_at": nil, "kind": "doc"}
	raw := reportWithPanel(t, map[string]any{"id": "p", "project_id": "project-a", "type": "explanation", "title": "T", "author": "a", "provenance": "reported", "observed_at": nil, "freshness": "unknown", "source_ids": []any{}})
	var root map[string]any
	_ = json.Unmarshal(raw, &root)
	root["sources"] = []any{source}
	raw, _ = json.Marshal(root)
	errors = strings.Join(Validate(raw).Errors, "\n")
	for _, want := range []string{"sources[0]: required fields are missing: url", "panels[0]: required fields are missing: data"} {
		if !strings.Contains(errors, want) {
			t.Errorf("want %q in %s", want, errors)
		}
	}

	if _, err := ParseQuery("live-asks", []byte(`{"limit":5,"status":"open","board":null}`)); err == nil || err.Error() != "unsupported or null query field: board, status" {
		t.Fatalf("query error does not name fields: %v", err)
	}
}

func TestFieldNamesBoundsUntrustedKeys(t *testing.T) {
	keys := []string{strings.Repeat("a", 65), "z", "y", "x", "w", "v", "u", "t", "s", "r"}
	if got := fieldNames(keys); got != ": r, s, t, u, v, w, x, y (2 more not shown)" {
		t.Fatalf("fieldNames = %q", got)
	}
	if got := fieldNames([]string{"<b>"}); got != " (1 more not shown)" {
		t.Fatalf("fieldNames = %q", got)
	}
}

// Ties the advertised layout node types to the ones the validator accepts.
func TestLayoutNodeTypesMatchValidator(t *testing.T) {
	accepts := func(typ string) bool {
		v := validator{}
		v.layout(map[string]any{"type": typ}, map[string]bool{})
		for _, e := range v.errors {
			if strings.Contains(e, "unsupported layout type") {
				return false
			}
		}
		return true
	}
	for _, typ := range LayoutNodeTypes() {
		if !accepts(typ) {
			t.Errorf("schema advertises layout type %q but the validator rejects it", typ)
		}
	}
	if accepts("not-a-layout-type") {
		t.Fatal("validator accepts an unknown layout type")
	}
}

func TestLiveSchemaAlwaysListsQueryFields(t *testing.T) {
	fleet, _ := DescribePanel("live-fleet-health")
	raw, err := json.Marshal(fleet)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"query_fields":{}`) {
		t.Fatalf("live-fleet-health must emit an empty query_fields object: %s", raw)
	}
}
