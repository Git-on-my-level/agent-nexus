package visualreport

import (
	"encoding/json"
	"strings"
	"testing"
)

func validateWave2(t *testing.T, report map[string]any) []string {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	return Validate(raw).Errors
}

func TestSparkTableCellsValidation(t *testing.T) {
	report := entityReportBase()
	report["panels"] = []any{
		entityPanel("tbl", "table", map[string]any{
			"columns": []any{"Service", "7d Trend", "Budget"},
			"rows": []any{
				map[string]any{
					"cells": []any{
						"worker-1",
						map[string]any{"spark": []any{12, 18, 15, 29, 44}, "label": "+24%", "tone": "positive"},
						map[string]any{"meter": 0.72, "label": "72%", "tone": "warning"},
					},
					"source_ids": []any{"s1"},
				},
				map[string]any{
					"cells": []any{
						"worker-2",
						map[string]any{"spark": []any{5, 5}},
						map[string]any{"pill": "healthy", "tone": "positive"},
					},
					"source_ids": []any{"s1"},
				},
			},
		}),
	}
	if errs := validateWave2(t, report); len(errs) != 0 {
		t.Fatalf("expected valid spark cells, got %v", errs)
	}

	tooLong := make([]any, 31)
	for i := range tooLong {
		tooLong[i] = float64(i)
	}
	badCases := []struct {
		name string
		cell any
		want string
	}{
		{"too-short", map[string]any{"spark": []any{1}}, "2–30 items"},
		{"too-long", map[string]any{"spark": tooLong}, "2–30 items"},
		{"bad-tone", map[string]any{"spark": []any{1, 2}, "tone": "loud"}, "must be one of"},
		{"long-label", map[string]any{"spark": []any{1, 2}, "label": strings.Repeat("a", 41)}, "at most 40"},
		{"mutually-exclusive-meter", map[string]any{"spark": []any{1, 2}, "meter": 0.5}, "{spark, label?, tone?}"},
		{"mutually-exclusive-pill", map[string]any{"spark": []any{1, 2}, "pill": "ok"}, "{spark, label?, tone?}"},
		{"non-numeric-point", map[string]any{"spark": []any{1, "x"}}, "finite number"},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			rep := entityReportBase()
			rep["panels"] = []any{
				entityPanel("tbl", "table", map[string]any{
					"columns": []any{"Trend"},
					"rows":    []any{map[string]any{"cells": []any{tc.cell}, "source_ids": []any{"s1"}}},
				}),
			}
			errs := validateWave2(t, rep)
			if len(errs) == 0 {
				t.Fatalf("expected error containing %q, got none", tc.want)
			}
			joined := strings.Join(errs, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("expected error containing %q, got:\n%s", tc.want, joined)
			}
		})
	}
}

func TestMetricStripDeltaValidation(t *testing.T) {
	report := entityReportBase()
	report["panels"] = []any{
		entityPanel("strip", "metric-strip", map[string]any{
			"items": []any{
				map[string]any{
					"label":      "Spend",
					"value":      "$30.6k",
					"detail":     "Last 30d",
					"delta":      "+18% WoW",
					"delta_tone": "positive",
				},
				map[string]any{
					"label":  "Errors",
					"value":  "0.4%",
					"detail": "Gateway",
					"delta":  "flat",
				},
			},
		}),
	}
	if errs := validateWave2(t, report); len(errs) != 0 {
		t.Fatalf("expected valid metric-strip delta, got %v", errs)
	}

	badItems := []struct {
		name string
		item map[string]any
		want string
	}{
		{
			"delta-tone-without-delta",
			map[string]any{"label": "A", "value": "1", "detail": "d", "delta_tone": "positive"},
			"requires delta",
		},
		{
			"delta-too-long",
			map[string]any{"label": "A", "value": "1", "detail": "d", "delta": strings.Repeat("x", 33)},
			"at most 32",
		},
		{
			"delta-empty",
			map[string]any{"label": "A", "value": "1", "detail": "d", "delta": "   "},
			"nonempty",
		},
		{
			"invalid-delta-tone",
			map[string]any{"label": "A", "value": "1", "detail": "d", "delta": "+2%", "delta_tone": "danger"},
			"must be one of",
		},
	}
	for _, tc := range badItems {
		t.Run(tc.name, func(t *testing.T) {
			rep := entityReportBase()
			rep["panels"] = []any{
				entityPanel("strip", "metric-strip", map[string]any{
					"items": []any{tc.item},
				}),
			}
			errs := validateWave2(t, rep)
			if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, errs)
			}
		})
	}
}

func TestChartValueAxisFormatValidation(t *testing.T) {
	for _, fmtName := range []string{"usd", "compact", "percent", "bytes", "duration"} {
		t.Run("valid-"+fmtName, func(t *testing.T) {
			rep := entityReportBase()
			rep["panels"] = []any{
				entityPanel("c", "chart", map[string]any{
					"option": map[string]any{
						"xAxis": map[string]any{"type": "category", "data": []any{"Mon", "Tue"}},
						"yAxis": map[string]any{"type": "value", "format": fmtName},
						"series": []any{
							map[string]any{"type": "bar", "name": "Cost", "data": []any{1200, 30625}},
						},
					},
				}),
			}
			if errs := validateWave2(t, rep); len(errs) != 0 {
				t.Fatalf("expected format %q to pass, got %v", fmtName, errs)
			}
		})
	}

	badCharts := []struct {
		name   string
		option map[string]any
		want   string
	}{
		{
			"format-on-category-axis",
			map[string]any{
				"xAxis":  map[string]any{"type": "category", "data": []any{"A", "B"}, "format": "usd"},
				"yAxis":  map[string]any{"type": "value"},
				"series": []any{map[string]any{"type": "bar", "name": "S", "data": []any{1, 2}}},
			},
			"value axes only",
		},
		{
			"format-with-formatter",
			map[string]any{
				"xAxis": map[string]any{"type": "category", "data": []any{"A", "B"}},
				"yAxis": map[string]any{
					"type":      "value",
					"format":    "usd",
					"axisLabel": map[string]any{"formatter": "${value}"},
				},
				"series": []any{map[string]any{"type": "bar", "name": "S", "data": []any{1, 2}}},
			},
			"cannot be combined with axisLabel.formatter",
		},
		{
			"unknown-format",
			map[string]any{
				"xAxis":  map[string]any{"type": "category", "data": []any{"A", "B"}},
				"yAxis":  map[string]any{"type": "value", "format": "eur"},
				"series": []any{map[string]any{"type": "bar", "name": "S", "data": []any{1, 2}}},
			},
			"must be one of",
		},
	}
	for _, tc := range badCharts {
		t.Run(tc.name, func(t *testing.T) {
			rep := entityReportBase()
			rep["panels"] = []any{entityPanel("c", "chart", map[string]any{"option": tc.option})}
			errs := validateWave2(t, rep)
			if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, errs)
			}
		})
	}
}

func TestChartReferenceLinesValidation(t *testing.T) {
	nowMs := float64(1798497600000)
	rep := entityReportBase()
	rep["panels"] = []any{
		entityPanel("c", "chart", map[string]any{
			"option": map[string]any{
				"xAxis": map[string]any{"type": "time"},
				"yAxis": []any{
					map[string]any{"type": "value", "format": "percent"},
					map[string]any{"type": "value", "format": "usd", "position": "right"},
				},
				"referenceLines": []any{
					map[string]any{"name": "Now", "xAxis": nowMs},
					map[string]any{"name": "100% limit", "yAxis": 100},
					map[string]any{"name": "Budget cap", "yAxis": 5000, "yAxisIndex": 1},
				},
				"series": []any{
					map[string]any{
						"type": "line",
						"name": "claude-1",
						"data": []any{[]any{nowMs - 3600000, 40}, []any{nowMs, 82}},
					},
					map[string]any{
						"type":       "line",
						"name":       "Spend",
						"yAxisIndex": 1,
						"data":       []any{[]any{nowMs - 3600000, 2200}, []any{nowMs, 4100}},
					},
				},
			},
		}),
	}
	if errs := validateWave2(t, rep); len(errs) != 0 {
		t.Fatalf("expected valid referenceLines, got %v", errs)
	}

	bad := []struct {
		name   string
		option map[string]any
		want   string
	}{
		{
			"on-pie-chart",
			map[string]any{
				"referenceLines": []any{map[string]any{"name": "Cap", "yAxis": 50}},
				"series": []any{
					map[string]any{"type": "pie", "name": "Share", "data": []any{map[string]any{"name": "A", "value": 10}}},
				},
			},
			"cartesian chart",
		},
		{
			"both-axes",
			map[string]any{
				"xAxis":          map[string]any{"type": "value"},
				"yAxis":          map[string]any{"type": "value"},
				"referenceLines": []any{map[string]any{"name": "Bad", "xAxis": 1, "yAxis": 2}},
				"series":         []any{map[string]any{"type": "line", "name": "S", "data": []any{[]any{1, 2}}}},
			},
			"exactly one of xAxis or yAxis",
		},
		{
			"category-axis",
			map[string]any{
				"xAxis":          map[string]any{"type": "category", "data": []any{"Mon", "Tue"}},
				"yAxis":          map[string]any{"type": "value"},
				"referenceLines": []any{map[string]any{"name": "Now", "xAxis": "Mon"}},
				"series":         []any{map[string]any{"type": "bar", "name": "S", "data": []any{1, 2}}},
			},
			"value or time axis",
		},
		{
			"missing-secondary-axis",
			map[string]any{
				"xAxis":          map[string]any{"type": "category", "data": []any{"Mon", "Tue"}},
				"yAxis":          map[string]any{"type": "value"},
				"referenceLines": []any{map[string]any{"name": "Cap", "yAxis": 50, "yAxisIndex": 1}},
				"series":         []any{map[string]any{"type": "bar", "name": "S", "data": []any{1, 2}}},
			},
			"matching axis",
		},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			rep := entityReportBase()
			rep["panels"] = []any{entityPanel("c", "chart", map[string]any{"option": tc.option})}
			errs := validateWave2(t, rep)
			if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, errs)
			}
		})
	}
}

func TestWave2FieldsPublishedInDescribePanel(t *testing.T) {
	checks := []struct {
		panel string
		want  []string
	}{
		{"table", []string{`"spark"`, `"link"`, `"label"`, `"tone"`}},
		{"metric-strip", []string{`"delta"`, `"delta_tone"`}},
		{"chart", []string{`"format"`, `"referenceLines"`, `"yAxisIndex"`}},
	}
	for _, tc := range checks {
		doc, ok := DescribePanel(tc.panel)
		if !ok {
			t.Fatalf("DescribePanel(%q) not found", tc.panel)
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatalf("marshal schema for %q: %v", tc.panel, err)
		}
		text := string(raw)
		for _, needle := range tc.want {
			if !strings.Contains(text, needle) {
				t.Errorf("DescribePanel(%q) missing %s", tc.panel, needle)
			}
		}
	}
}

func TestLinkTableCellsValidation(t *testing.T) {
	report := entityReportBase()
	report["panels"] = []any{
		entityPanel("tbl", "table", map[string]any{
			"columns": []any{"Initiative", "Go to"},
			"rows": []any{
				map[string]any{
					"cells": []any{
						"Churn",
						map[string]any{"link": "https://app.t3.codes/threads/env1/thread-1", "label": "SCA-10465"},
					},
					"source_ids": []any{"s1"},
				},
			},
		}),
	}
	if errs := validateWave2(t, report); len(errs) != 0 {
		t.Fatalf("expected valid https link cell, got %v", errs)
	}

	badCases := []struct {
		name string
		cell any
		want string
	}{
		{"http-rejected", map[string]any{"link": "http://example.com/a", "label": "HTTP"}, "HTTPS URL"},
		{"javascript-rejected", map[string]any{"link": "javascript:alert(1)", "label": "XSS"}, "HTTPS URL"},
		{"credentials-rejected", map[string]any{"link": "https://user:pass@example.com/a", "label": "Creds"}, "HTTPS URL"},
		{"missing-label", map[string]any{"link": "https://example.com/a"}, "missing"},
		{"empty-label", map[string]any{"link": "https://example.com/a", "label": "   "}, "nonempty"},
		{"long-label", map[string]any{"link": "https://example.com/a", "label": strings.Repeat("a", 81)}, "at most 80"},
		{"extra-field", map[string]any{"link": "https://example.com/a", "label": "OK", "tone": "info"}, "unsupported"},
		{"mutually-exclusive-pill", map[string]any{"link": "https://example.com/a", "label": "OK", "pill": "x"}, "{link, label}"},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			rep := entityReportBase()
			rep["panels"] = []any{
				entityPanel("tbl", "table", map[string]any{
					"columns": []any{"Go to"},
					"rows":    []any{map[string]any{"cells": []any{tc.cell}, "source_ids": []any{"s1"}}},
				}),
			}
			errs := validateWave2(t, rep)
			if len(errs) == 0 || !strings.Contains(strings.Join(errs, " "), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, errs)
			}
		})
	}
}
