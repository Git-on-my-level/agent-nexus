package visualreport

import (
	"encoding/json"
	"strings"
	"testing"
)

func entityReportBase() map[string]any {
	return map[string]any{
		"kind":           Kind,
		"schema_version": Version,
		"title":          "Usage limits",
		"summary":        "Cross-panel entity linking test.",
		"generated_at":   "2026-12-31T12:00:00Z",
		"projects": []any{
			map[string]any{"id": "fleet", "title": "Fleet", "summary": "Fleet usage", "outcome": "Healthy"},
		},
		"sources": []any{
			map[string]any{
				"id":          "s1",
				"label":       "Telemetry",
				"kind":        "metrics",
				"url":         "https://example.com/metrics",
				"observed_at": "2026-12-31T12:00:00Z",
			},
		},
		"panels": []any{},
	}
}

func entityPanel(id, typ string, data map[string]any) map[string]any {
	return map[string]any{
		"id":          id,
		"project_id":  "fleet",
		"type":        typ,
		"title":       id,
		"author":      "agent",
		"provenance":  "reported",
		"observed_at": "2026-12-31T12:00:00Z",
		"freshness":   "current",
		"source_ids":  []any{"s1"},
		"data":        data,
	}
}

func TestEntityFieldAcceptedAcrossInteractivePanels(t *testing.T) {
	report := entityReportBase()
	report["panels"] = []any{
		entityPanel("strip", "metric-strip", map[string]any{
			"items": []any{
				map[string]any{"label": "Closest", "value": "92%", "detail": "claude-1", "entity": "claude-1"},
				map[string]any{"label": "Lowest", "value": "14%", "detail": "codex-2"},
			},
		}),
		entityPanel("tbl", "table", map[string]any{
			"columns": []any{"Account", "Usage"},
			"rows": []any{
				map[string]any{"cells": []any{"claude-1", "92%"}, "source_ids": []any{"s1"}, "entity": "claude-1"},
				map[string]any{"cells": []any{"codex-2", "14%"}, "source_ids": []any{"s1"}},
			},
		}),
		entityPanel("evtbl", "evidence-table", map[string]any{
			"columns": []any{"Account", "Status"},
			"rows": []any{
				map[string]any{"cells": []any{"antigravity", "ok"}, "source_ids": []any{"s1"}, "entity": "antigravity"},
			},
		}),
		entityPanel("cmp", "comparison", map[string]any{
			"items": []any{
				map[string]any{
					"title": "Claude 1", "summary": "Primary", "verdict": "recommended", "entity": "claude-1",
					"attributes": []any{map[string]any{"label": "Usage", "value": "92%"}},
				},
				map[string]any{
					"title": "Codex 2", "summary": "Backup", "verdict": "neutral", "entity": "codex-2",
					"attributes": []any{map[string]any{"label": "Usage", "value": "14%"}},
				},
			},
		}),
		entityPanel("cartesian", "chart", map[string]any{
			"option": map[string]any{
				"xAxis": map[string]any{"type": "category", "data": []any{"Mon", "Tue"}},
				"yAxis": map[string]any{"type": "value"},
				"series": []any{
					map[string]any{"type": "line", "name": "claude-1 (weekly)", "entity": "claude-1", "data": []any{50, 92}},
					map[string]any{"type": "bar", "name": "codex-2 (weekly)", "entity": "codex-2", "data": []any{10, 14}},
					map[string]any{"type": "scatter", "name": "antigravity", "entity": "antigravity", "data": []any{20, 30}},
				},
			},
		}),
		entityPanel("pie", "chart", map[string]any{
			"option": map[string]any{
				"series": []any{
					map[string]any{
						"type": "pie", "name": "Share",
						"data": []any{
							map[string]any{"name": "Claude", "value": 60, "entity": "claude-1"},
							map[string]any{"name": "Codex", "value": 40, "entity": "codex-2"},
						},
					},
				},
			},
		}),
		entityPanel("graph", "chart", map[string]any{
			"option": map[string]any{
				"series": []any{
					map[string]any{
						"type": "graph", "name": "Deps", "layout": "circular",
						"categories": []any{
							map[string]any{"name": "Claude", "entity": "claude-1"},
							map[string]any{"name": "Codex", "entity": "codex-2"},
						},
						"data": []any{
							map[string]any{"id": "a", "name": "A", "category": 0},
							map[string]any{"id": "b", "name": "B", "category": 1},
						},
						"links": []any{map[string]any{"source": "a", "target": "b"}},
					},
				},
			},
		}),
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	res := Validate(raw)
	if !res.Valid {
		t.Fatalf("expected valid report with entity fields, got errors: %v", res.Errors)
	}
}

func TestEntityFieldValidationRejectsBadValues(t *testing.T) {
	tooLong := strings.Repeat("a", 81)
	badValues := []struct {
		name string
		val  any
	}{
		{"empty", ""},
		{"whitespace", "   \t\n"},
		{"too_long", tooLong},
		{"number", 42},
		{"null", nil},
	}
	for _, tc := range badValues {
		t.Run("table_"+tc.name, func(t *testing.T) {
			r := entityReportBase()
			r["panels"] = []any{
				entityPanel("tbl", "table", map[string]any{
					"columns": []any{"A"},
					"rows":    []any{map[string]any{"cells": []any{"x"}, "source_ids": []any{"s1"}, "entity": tc.val}},
				}),
			}
			raw, _ := json.Marshal(r)
			if res := Validate(raw); res.Valid {
				t.Fatalf("expected table entity=%v to fail validation", tc.val)
			}
		})
		t.Run("series_"+tc.name, func(t *testing.T) {
			r := entityReportBase()
			r["panels"] = []any{
				entityPanel("c", "chart", map[string]any{
					"option": map[string]any{
						"xAxis":  map[string]any{"type": "category", "data": []any{"Mon"}},
						"yAxis":  map[string]any{"type": "value"},
						"series": []any{map[string]any{"type": "line", "name": "s", "entity": tc.val, "data": []any{1}}},
					},
				}),
			}
			raw, _ := json.Marshal(r)
			if res := Validate(raw); res.Valid {
				t.Fatalf("expected series entity=%v to fail validation", tc.val)
			}
		})
		t.Run("metric_strip_"+tc.name, func(t *testing.T) {
			r := entityReportBase()
			r["panels"] = []any{
				entityPanel("m", "metric-strip", map[string]any{
					"items": []any{map[string]any{"label": "L", "value": "1", "detail": "", "entity": tc.val}},
				}),
			}
			raw, _ := json.Marshal(r)
			if res := Validate(raw); res.Valid {
				t.Fatalf("expected metric-strip entity=%v to fail validation", tc.val)
			}
		})
	}
}

func TestDescribePanelExposesEntityInSchema(t *testing.T) {
	checks := []struct {
		panel string
		shape string
	}{
		{"table", "data.rows[]"},
		{"evidence-table", "data.rows[]"},
		{"metric-strip", "data.items[]"},
		{"comparison", "data.items[]"},
		{"chart", "data.option.series[type=line]"},
		{"chart", "data.option.series[type=bar]"},
		{"chart", "data.option.series[type=scatter]"},
		{"chart", "data.option.series[type=pie].data[]"},
		{"chart", "data.option.series[type=graph].categories[]"},
	}
	for _, c := range checks {
		s, ok := DescribePanel(c.panel)
		if !ok {
			t.Fatalf("missing panel schema %s", c.panel)
		}
		shape, ok := s.Shapes[c.shape]
		if !ok {
			t.Fatalf("missing shape %s on %s", c.shape, c.panel)
		}
		if !contains(shape.Optional, "entity") {
			t.Fatalf("shape %s on %s missing optional entity: %+v", c.shape, c.panel, shape.Optional)
		}
	}
}
