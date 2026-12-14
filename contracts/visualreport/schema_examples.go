package visualreport

type exObj = map[string]any
type exList = []any

// panelExample returns a minimal valid panel of the given type. Every example
// is validated inside a report by TestSchemaExamplesAreValid, so they cannot
// drift from the validator.
func panelExample(typ string) map[string]any {
	panel := exObj{
		"id": "example-" + typ, "project_id": "project-a", "type": typ, "title": "Example " + typ,
		"author": "agent:example", "provenance": "reported", "observed_at": nil, "freshness": "unknown", "source_ids": exList{},
	}
	if IsLive(typ) {
		panel["freshness"] = "unavailable"
	}
	switch typ {
	case "explanation":
		panel["data"] = exObj{"text": "Why this matters."}
	case "callout":
		panel["data"] = exObj{"tone": "info", "label": "Note", "text": "One sentence a reader must not miss."}
	case "metric":
		panel["data"] = exObj{"value": 42, "unit": "ms"}
	case "metric-strip":
		panel["data"] = exObj{"items": exList{exObj{"label": "p95 latency", "value": "212 ms", "detail": "last 24h", "trend": exList{230, 221, 212}, "trend_label": "falling", "tone": "positive"}}}
	case "comparison":
		item := func(title, verdict string) exObj {
			return exObj{"title": title, "summary": "Trade-off in one line.", "verdict": verdict, "attributes": exList{exObj{"label": "Cost", "value": "Low"}}}
		}
		panel["data"] = exObj{"items": exList{item("Option A", "recommended"), item("Option B", "caution")}}
	case "evidence-table", "table":
		panel["data"] = exObj{"columns": exList{"Check", "Result"}, "rows": exList{exObj{"cells": exList{"Unit tests", "pass"}, "source_ids": exList{}}}}
	case "milestone-timeline":
		panel["data"] = exObj{"items": exList{exObj{"label": "Design", "date": "2026-10-01T00:00:00Z", "status": "complete", "detail": "Reviewed.", "source_ids": exList{}}}}
	case "dependency-diagram":
		panel["data"] = exObj{
			"nodes": exList{exObj{"id": "api", "label": "API", "status": "complete"}, exObj{"id": "ui", "label": "UI", "status": "pending"}},
			"edges": exList{exObj{"from": "api", "to": "ui", "label": "feeds"}},
		}
	case "metric-chart":
		panel["data"] = exObj{"unit": "ms", "label": "p95 latency", "illustrative": false, "points": exList{exObj{"label": "Mon", "value": 230}, exObj{"label": "Tue", "value": 212}}}
	case "artifact-preview":
		panel["data"] = exObj{"label": "Build log", "media_type": "text/plain", "excerpt": "ok  all tests passed", "url": "https://example.com/log"}
	case "chart":
		panel["data"] = exObj{"caption": "Weekly volume", "palette": "categorical", "option": exObj{
			"legend": exObj{"show": true},
			"xAxis":  exObj{"type": "category", "data": exList{"Mon", "Tue", "Wed"}},
			"yAxis":  exObj{"type": "value", "name": "Requests", "axisLabel": exObj{"formatter": "{value} req"}},
			"series": exList{
				exObj{"type": "bar", "name": "Requests", "data": exList{120, 132, 101}},
				exObj{"type": "line", "name": "Target", "data": exList{110, 110, 110}, "markLine": exObj{"data": exList{exObj{"name": "SLO", "yAxis": 125}}}},
			},
		}}
	case "live-collection":
		panel["data"] = exObj{"collection": "initiatives", "status": exList{"at_risk", "stalled"}, "limit": 12}
	case "live-loops":
		panel["data"] = exObj{"health": "failing,stalled", "limit": 12}
	case "live-loop":
		panel["data"] = exObj{"card": "card:example-loop"}
	case "live-cards":
		panel["data"] = exObj{"board_refs": exList{"board:delivery"}, "status": "doing", "sort": "updated", "limit": 10}
	case "live-initiatives":
		panel["data"] = exObj{"project_ref": "topic:example", "limit": 8}
	case "live-asks":
		panel["data"] = exObj{"limit": 8, "include_answered": true, "answered_within_hours": 72}
	case "live-work-mix":
		panel["data"] = exObj{"group_by": "board"}
	case "live-activity":
		panel["data"] = exObj{"limit": 20, "min_impact": "normal"}
	case "live-fleet-health":
		panel["data"] = exObj{}
	case "live-timeline":
		panel["data"] = exObj{}
		panel["source"] = exObj{"series": "deploys", "range": "30d"}
	}
	return panel
}
