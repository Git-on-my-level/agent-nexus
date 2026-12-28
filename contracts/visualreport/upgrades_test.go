package visualreport

import (
	"encoding/json"
	"strings"
	"testing"
)

func baseSnapshot(panels []any, layout map[string]any) []byte {
	root := map[string]any{
		"kind":           Kind,
		"schema_version": Version,
		"title":          "Fleet Telemetry",
		"summary":        "Interactive snapshot",
		"generated_at":   "2026-12-28T12:00:00Z",
		"projects": []any{
			map[string]any{
				"id":      "fleet",
				"title":   "Fleet",
				"summary": "Telemetry",
				"outcome": "Healthy",
			},
		},
		"sources": []any{},
		"panels":  panels,
	}
	if layout != nil {
		root["layout"] = layout
	}
	raw, err := json.Marshal(root)
	if err != nil {
		panic(err)
	}
	return raw
}

func makePanel(id, typ string, data map[string]any) map[string]any {
	return map[string]any{
		"id":          id,
		"project_id":  "fleet",
		"type":        typ,
		"title":       strings.ToUpper(id),
		"author":      "fleetctl",
		"provenance":  "reported",
		"observed_at": "2026-12-28T12:00:00Z",
		"freshness":   "current",
		"source_ids":  []any{},
		"data":        data,
	}
}

func TestSwitchLayoutValidation(t *testing.T) {
	costPanel := makePanel("cost", "metric", map[string]any{"value": 120, "unit": "USD"})
	tokensPanel := makePanel("tokens", "metric", map[string]any{"value": 42000, "unit": "tokens"})
	trendPanel := makePanel("trend", "metric-chart", map[string]any{
		"label":        "Daily spend",
		"unit":         "USD",
		"illustrative": false,
		"points": []any{
			map[string]any{"label": "D1", "value": 10},
			map[string]any{"label": "D2", "value": 12},
		},
	})

	t.Run("branch mode", func(t *testing.T) {
		raw := baseSnapshot([]any{costPanel, tokensPanel}, map[string]any{
			"type":    "switch",
			"id":      "metric-mode",
			"label":   "Metric",
			"default": "tokens",
			"items": []any{
				map[string]any{"id": "cost", "label": "Cost ($)", "children": []any{map[string]any{"type": "panel", "panel_id": "cost"}}},
				map[string]any{"id": "tokens", "label": "Tokens", "children": []any{map[string]any{"type": "panel", "panel_id": "tokens"}}},
			},
		})
		if res := ValidateSnapshot(raw); !res.Valid {
			t.Fatalf("expected valid branch switch, got: %v", res.Errors)
		}
		if res := Validate(raw); !res.Valid {
			t.Fatalf("Validate should also accept branch switch, got: %v", res.Errors)
		}
	})

	t.Run("shared children with slice_last and nested switch", func(t *testing.T) {
		raw := baseSnapshot([]any{costPanel, tokensPanel, trendPanel}, map[string]any{
			"type":    "switch",
			"id":      "window",
			"label":   "Window",
			"default": "14d",
			"items": []any{
				map[string]any{"id": "7d", "label": "7d", "slice_last": 7},
				map[string]any{"id": "14d", "label": "14d", "slice_last": 14},
				map[string]any{"id": "30d", "label": "30d", "slice_last": 30},
			},
			"children": []any{
				map[string]any{"type": "panel", "panel_id": "trend"},
				map[string]any{
					"type": "switch",
					"id":   "unit",
					"items": []any{
						map[string]any{"id": "usd", "label": "USD", "children": []any{map[string]any{"type": "panel", "panel_id": "cost"}}},
						map[string]any{"id": "tok", "label": "Tokens", "children": []any{map[string]any{"type": "panel", "panel_id": "tokens"}}},
					},
				},
			},
		})
		if res := ValidateSnapshot(raw); !res.Valid {
			t.Fatalf("expected valid nested slice_last switch, got: %v", res.Errors)
		}
	})

	invalid := []struct {
		name   string
		layout map[string]any
		want   string
	}{
		{
			name: "missing both node children and item children",
			layout: map[string]any{
				"type":  "switch",
				"id":    "w",
				"items": []any{map[string]any{"id": "a", "label": "A", "slice_last": 7}},
			},
			want: "requires children",
		},
		{
			name: "conflicting node children and item children",
			layout: map[string]any{
				"type":     "switch",
				"id":       "w",
				"children": []any{map[string]any{"type": "panel", "panel_id": "cost"}},
				"items": []any{
					map[string]any{"id": "a", "label": "A", "children": []any{map[string]any{"type": "panel", "panel_id": "tokens"}}},
				},
			},
			want: "cannot combine per-item children with shared switch children",
		},
		{
			name: "invalid default id",
			layout: map[string]any{
				"type":     "switch",
				"id":       "w",
				"default":  "nope",
				"children": []any{map[string]any{"type": "panel", "panel_id": "cost"}},
				"items":    []any{map[string]any{"id": "a", "label": "A"}},
			},
			want: "must reference an item id in this switch",
		},
		{
			name: "slice_last zero",
			layout: map[string]any{
				"type":     "switch",
				"id":       "w",
				"children": []any{map[string]any{"type": "panel", "panel_id": "cost"}},
				"items":    []any{map[string]any{"id": "a", "label": "A", "slice_last": 0}},
			},
			want: "must be an integer between 1 and 200",
		},
		{
			name: "slice_last float",
			layout: map[string]any{
				"type":     "switch",
				"id":       "w",
				"children": []any{map[string]any{"type": "panel", "panel_id": "cost"}},
				"items":    []any{map[string]any{"id": "a", "label": "A", "slice_last": 7.5}},
			},
			want: "must be an integer",
		},
		{
			name: "duplicate switch id",
			layout: map[string]any{
				"type": "stack",
				"children": []any{
					map[string]any{
						"type":     "switch",
						"id":       "dup",
						"children": []any{map[string]any{"type": "panel", "panel_id": "cost"}},
						"items":    []any{map[string]any{"id": "a", "label": "A"}},
					},
					map[string]any{
						"type":     "switch",
						"id":       "dup",
						"children": []any{map[string]any{"type": "panel", "panel_id": "tokens"}},
						"items":    []any{map[string]any{"id": "b", "label": "B"}},
					},
				},
			},
			want: "switch groups need unique identifiers",
		},
	}

	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			res := ValidateSnapshot(baseSnapshot([]any{costPanel, tokensPanel}, tc.layout))
			if res.Valid {
				t.Fatalf("expected invalid switch, got valid")
			}
			if !strings.Contains(strings.Join(res.Errors, "; "), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, res.Errors)
			}
		})
	}
}

func TestFoldLayoutValidation(t *testing.T) {
	p := makePanel("notes", "explanation", map[string]any{"text": "All clear."})

	raw := baseSnapshot([]any{p}, map[string]any{
		"type":        "fold",
		"label":       "Raw methodology & anomalies",
		"description": "4 items need attention",
		"badge":       "4 flags",
		"tone":        "warning",
		"open":        false,
		"children":    []any{map[string]any{"type": "panel", "panel_id": "notes"}},
	})
	if res := ValidateSnapshot(raw); !res.Valid {
		t.Fatalf("expected valid fold, got: %v", res.Errors)
	}

	badTone := baseSnapshot([]any{p}, map[string]any{
		"type":     "fold",
		"label":    "Details",
		"tone":     "neutral",
		"children": []any{map[string]any{"type": "panel", "panel_id": "notes"}},
	})
	if res := ValidateSnapshot(badTone); res.Valid {
		t.Fatal("expected invalid fold tone to fail")
	}

	missingLabel := baseSnapshot([]any{p}, map[string]any{
		"type":     "fold",
		"children": []any{map[string]any{"type": "panel", "panel_id": "notes"}},
	})
	if res := ValidateSnapshot(missingLabel); res.Valid {
		t.Fatal("expected fold without label to fail")
	}
}

func TestTableCellMeterAndPillValidation(t *testing.T) {
	for _, panelType := range []string{"table", "evidence-table"} {
		t.Run(panelType+" valid mixed cells", func(t *testing.T) {
			p := makePanel("tbl", panelType, map[string]any{
				"columns": []any{"Account", "5h Utilization", "Status", "Zero"},
				"rows": []any{
					map[string]any{
						"cells": []any{
							"codex-main",
							map[string]any{"meter": 0.9, "label": "90%", "tone": "danger"},
							map[string]any{"pill": "limit first", "tone": "danger"},
							map[string]any{"meter": 0},
						},
						"source_ids": []any{},
					},
					map[string]any{
						"cells": []any{
							"claude-pro",
							map[string]any{"meter": 1.0, "tone": "positive"},
							map[string]any{"pill": "healthy"},
							"plain",
						},
						"source_ids": []any{},
					},
				},
			})
			if res := ValidateSnapshot(baseSnapshot([]any{p}, nil)); !res.Valid {
				t.Fatalf("expected valid %s cells, got: %v", panelType, res.Errors)
			}
		})
	}

	badCells := []struct {
		name string
		cell any
	}{
		{name: "meter below zero", cell: map[string]any{"meter": -0.01}},
		{name: "meter above one", cell: map[string]any{"meter": 1.05}},
		{name: "meter string", cell: map[string]any{"meter": "0.5"}},
		{name: "both meter and pill", cell: map[string]any{"meter": 0.5, "pill": "x"}},
		{name: "empty pill", cell: map[string]any{"pill": "   "}},
		{name: "invalid tone", cell: map[string]any{"pill": "ok", "tone": "critical"}},
		{name: "unknown key", cell: map[string]any{"pill": "ok", "extra": true}},
		{name: "empty object", cell: map[string]any{}},
		{name: "number cell", cell: 42},
	}

	for _, tc := range badCells {
		t.Run(tc.name, func(t *testing.T) {
			p := makePanel("tbl", "table", map[string]any{
				"columns": []any{"Col"},
				"rows":    []any{map[string]any{"cells": []any{tc.cell}, "source_ids": []any{}}},
			})
			if res := ValidateSnapshot(baseSnapshot([]any{p}, nil)); res.Valid {
				t.Fatalf("expected cell %#v to be rejected", tc.cell)
			}
		})
	}
}

func TestChartLineDashedAfterValidation(t *testing.T) {
	nowMs := int64(1798497600000)
	t.Run("valid on time xAxis", func(t *testing.T) {
		p := makePanel("limits", "chart", map[string]any{
			"option": map[string]any{
				"xAxis": map[string]any{"type": "time", "min": nowMs - 3600_000, "max": nowMs + 3600_000},
				"yAxis": map[string]any{"type": "value"},
				"series": []any{
					map[string]any{
						"type":        "line",
						"name":        "codex (5h)",
						"dashedAfter": nowMs,
						"data": []any{
							[]any{nowMs - 1800_000, 35},
							[]any{nowMs, 60},
							[]any{nowMs + 1800_000, 90},
						},
					},
				},
			},
		})
		if res := ValidateSnapshot(baseSnapshot([]any{p}, nil)); !res.Valid {
			t.Fatalf("expected valid time dashedAfter, got: %v", res.Errors)
		}
	})

	t.Run("valid on value xAxis", func(t *testing.T) {
		p := makePanel("proj", "chart", map[string]any{
			"option": map[string]any{
				"xAxis": map[string]any{"type": "value"},
				"yAxis": map[string]any{"type": "value"},
				"series": []any{
					map[string]any{
						"type":        "line",
						"name":        "pace",
						"dashedAfter": 10,
						"data":        []any{[]any{5, 20}, []any{10, 40}, []any{15, 70}},
					},
				},
			},
		})
		if res := ValidateSnapshot(baseSnapshot([]any{p}, nil)); !res.Valid {
			t.Fatalf("expected valid value dashedAfter, got: %v", res.Errors)
		}
	})

	bad := []struct {
		name  string
		xAxis map[string]any
		typ   string
		val   any
		data  []any
	}{
		{
			name:  "rejected on category xAxis",
			xAxis: map[string]any{"type": "category", "data": []any{"Mon", "Tue"}},
			typ:   "line",
			val:   1,
			data:  []any{10, 20},
		},
		{
			name:  "rejected on bar series",
			xAxis: map[string]any{"type": "value"},
			typ:   "bar",
			val:   10,
			data:  []any{[]any{5, 10}, []any{15, 20}},
		},
		{
			name:  "invalid epoch on time xAxis",
			xAxis: map[string]any{"type": "time"},
			typ:   "line",
			val:   9e15,
			data:  []any{[]any{nowMs, 50}},
		},
		{
			name:  "string value on value xAxis",
			xAxis: map[string]any{"type": "value"},
			typ:   "line",
			val:   "now",
			data:  []any{[]any{1, 10}},
		},
	}

	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			p := makePanel("bad", "chart", map[string]any{
				"option": map[string]any{
					"xAxis": tc.xAxis,
					"yAxis": map[string]any{"type": "value"},
					"series": []any{
						map[string]any{
							"type":        tc.typ,
							"name":        "s",
							"dashedAfter": tc.val,
							"data":        tc.data,
						},
					},
				},
			})
			if res := ValidateSnapshot(baseSnapshot([]any{p}, nil)); res.Valid {
				t.Fatalf("expected %s to fail validation", tc.name)
			}
		})
	}
}
