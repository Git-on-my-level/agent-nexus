package visualreport

import (
	"fmt"
	"strings"
)

// Shape lists the fields one JSON object accepts. The validator reads these
// tables and `anx report schema` prints them, so the published schema cannot
// drift from what is accepted. Enums name the allowed values of a field;
// Notes say in a few words what a field holds when its name does not.
type Shape struct {
	Required []string            `json:"required"`
	Optional []string            `json:"optional"`
	Enums    map[string][]string `json:"enums,omitempty"`
	Notes    map[string]string   `json:"notes,omitempty"`
}

// values returns the allowed values of an enum field. It panics on a field the
// shape does not declare, so a mistyped name fails every test that reaches it.
func (s Shape) values(field string) []string {
	values, ok := s.Enums[field]
	if !ok {
		panic("visualreport: shape declares no enum " + field)
	}
	return values
}

// Report envelope.
var (
	reportShape  = Shape{Required: []string{"kind", "schema_version", "title", "summary", "generated_at", "projects", "sources", "panels"}, Optional: []string{"layout"}, Notes: map[string]string{"kind": Kind, "schema_version": "1", "generated_at": "ISO 8601 timestamp with a timezone"}}
	projectShape = Shape{Required: []string{"id", "title", "summary", "outcome"}, Notes: map[string]string{"id": "identifier; all is reserved"}}
	sourceShape  = Shape{Required: []string{"id", "label", "url", "observed_at", "kind"}, Notes: map[string]string{"url": "absolute http(s) URL with an ASCII hostname", "observed_at": "timestamp or null", "kind": "free text, at most 80 characters"}}
	panelShape   = Shape{
		Required: []string{"id", "project_id", "type", "title", "author", "provenance", "observed_at", "freshness", "source_ids"},
		Optional: []string{"data", "query", "role", "appearance", "density", "source", "fallback", "authored_at", "review_by"},
		Enums: map[string][]string{
			"role": {"primary", "secondary", "context"}, "appearance": {"plain", "soft", "outlined"}, "density": {"compact", "comfortable"},
			"provenance": {"reported", "verified", "illustrative"}, "freshness": {"current", "stale", "unknown", "unavailable"},
		},
		Notes: map[string]string{
			"data":        "the panel type's data object; live panels may name it query instead",
			"source_ids":  "ids from report sources; verified panels need at least one",
			"observed_at": "timestamp or null; current and stale freshness need a timestamp",
			"source":      "series or named Shared Context view binding; data must then be {}",
			"review_by":   "UTC date, zoned timestamp or duration such as 7d; required with authored_at on authored panels",
		},
	}
	ctxShape          = Shape{Required: []string{"circle", "view"}, Notes: map[string]string{"circle": "lowercase circle path", "view": "plain lowercase view identifier"}}
	seriesSourceShape = Shape{Required: []string{"series"}, Optional: []string{"labels", "range", "agg"}, Enums: map[string][]string{"agg": {"last", "avg", "sum", "min", "max", "count"}}, Notes: map[string]string{"series": "series name", "range": "duration such as 30d", "labels": "at most 8 label filters"}}
	fallbackShape     = Shape{Required: []string{"as_of", "data"}, Notes: map[string]string{"data": "a static snapshot in the panel type's data shape"}}
)

// seriesBindableTypes may carry a source instead of static data.
var seriesBindableTypes = []string{"live-timeline", "chart", "metric", "metric-strip", "table", "metric-chart", "evidence-table"}

// Authored panel data.
var (
	explanationData = Shape{Required: []string{"text"}}
	calloutData     = Shape{Required: []string{"tone", "text"}, Optional: []string{"label"}, Enums: map[string][]string{"tone": {"info", "success", "warning", "critical"}}}
	metricData      = Shape{Required: []string{"value"}, Optional: []string{"unit"}, Notes: map[string]string{"value": "number within ±1e12, or text"}}
	metricStripData = Shape{Required: []string{"items"}, Notes: map[string]string{"items": "1–6 items"}}
	metricStripItem = Shape{Required: []string{"label", "value", "detail"}, Optional: []string{"trend", "trend_label", "tone", "entity", "delta", "delta_tone"}, Enums: map[string][]string{"tone": {"neutral", "positive", "negative"}, "delta_tone": {"neutral", "positive", "negative"}}, Notes: map[string]string{"value": "text", "detail": "text, may be empty", "trend": "2–50 numbers", "trend_label": "required with trend", "entity": "optional cross-panel focus key, at most 80 characters", "delta": "optional short delta pill, at most 32 characters", "delta_tone": "optional semantic tone for delta; requires delta"}}
	comparisonData  = Shape{Required: []string{"items"}, Notes: map[string]string{"items": "2–4 items"}}
	comparisonItem  = Shape{Required: []string{"title", "summary", "verdict", "attributes"}, Optional: []string{"entity"}, Enums: map[string][]string{"verdict": {"recommended", "neutral", "caution"}}, Notes: map[string]string{"attributes": "1–10 items", "entity": "optional cross-panel focus key, at most 80 characters"}}
	comparisonAttr  = Shape{Required: []string{"label", "value"}}
	tableData       = Shape{Required: []string{"columns", "rows"}, Notes: map[string]string{"columns": "1–12 strings", "rows": "0–200 rows"}}
	tableRow        = Shape{Required: []string{"cells", "source_ids"}, Optional: []string{"entity"}, Notes: map[string]string{"cells": "one string, {meter, label?, tone?}, {pill, tone?}, {spark, label?, tone?}, or {link, label} per column", "source_ids": "a subset of the panel's source_ids", "entity": "optional cross-panel focus key, at most 80 characters"}}
	tableCellMeter  = Shape{Required: []string{"meter"}, Optional: []string{"label", "tone"}, Enums: map[string][]string{"tone": {"neutral", "info", "positive", "warning", "danger"}}, Notes: map[string]string{"meter": "finite number in 0..1", "label": "optional text, at most 80 characters"}}
	tableCellPill   = Shape{Required: []string{"pill"}, Optional: []string{"tone"}, Enums: map[string][]string{"tone": {"neutral", "info", "positive", "warning", "danger"}}, Notes: map[string]string{"pill": "nonempty text, at most 80 characters"}}
	tableCellSpark  = Shape{Required: []string{"spark"}, Optional: []string{"label", "tone"}, Enums: map[string][]string{"tone": {"neutral", "info", "positive", "warning", "danger"}}, Notes: map[string]string{"spark": "2–30 finite numbers within ±1e12", "label": "optional text, at most 40 characters"}}
	tableCellLink   = Shape{Required: []string{"link", "label"}, Notes: map[string]string{"link": "absolute https URL without credentials and with an ASCII hostname, or a same-origin path under /hosted/inbox, /hosted/o/, /hosted/dashboards, /inbox or /dashboards", "label": "nonempty link text, at most 80 characters"}}
	milestoneData   = Shape{Required: []string{"items"}, Notes: map[string]string{"items": "0–100 items"}}
	milestoneItem   = Shape{Required: []string{"label", "date", "status", "detail", "source_ids"}, Enums: map[string][]string{"status": {"complete", "pending", "unknown"}}, Notes: map[string]string{"date": "timestamp or null", "source_ids": "a subset of the panel's source_ids"}}
	dependencyData  = Shape{Required: []string{"nodes", "edges"}, Notes: map[string]string{"nodes": "0–40 nodes", "edges": "0–80 edges"}}
	dependencyNode  = Shape{Required: []string{"id", "label", "status"}, Enums: map[string][]string{"status": {"complete", "pending", "unknown"}}}
	dependencyEdge  = Shape{Required: []string{"from", "to", "label"}, Notes: map[string]string{"from": "node id", "to": "a different node id", "label": "text, may be empty"}}
	metricChartData = Shape{Required: []string{"unit", "label", "points", "illustrative"}, Notes: map[string]string{"illustrative": "boolean; true exactly when panel provenance is illustrative", "points": "0–200 points"}}
	metricChartPt   = Shape{Required: []string{"label", "value"}, Notes: map[string]string{"value": "number 0–1e12 or null"}}
	artifactData    = Shape{Required: []string{"label", "media_type", "excerpt"}, Optional: []string{"url"}, Enums: map[string][]string{"media_type": {"text/plain", "text/markdown", "application/json"}}}
)

// Chart data: a bounded subset of an ECharts option.
var (
	chartTypes      = []string{"line", "bar", "scatter", "pie", "heatmap", "graph", "sankey", "treemap"}
	chartData       = Shape{Required: []string{"option"}, Optional: []string{"caption", "palette"}, Enums: map[string][]string{"palette": {"ocean", "forest", "sunset", "categorical"}}}
	chartOption     = Shape{Required: []string{"series"}, Optional: []string{"xAxis", "yAxis", "legend", "referenceLines"}, Notes: map[string]string{"series": "1–12 series", "xAxis": "an axis or an array of up to 2", "yAxis": "an axis or an array of up to 2", "referenceLines": "1–6 chart-level structural reference lines (cartesian charts only)"}}
	chartLegend     = Shape{Optional: []string{"show"}}
	chartAxisFields = []string{"name", "data", "position", "inverse", "axisLabel", "min", "max", "scale", "format"}
	chartAxisNotes  = map[string]string{"data": "category axes only: 1–200 unique labels", "min": "value and time axes only", "max": "value and time axes only", "scale": "value and time axes only", "format": "value axes only: semantic formatting for ticks and tooltips; mutually exclusive with axisLabel.formatter"}
	chartXAxis      = Shape{Required: []string{"type"}, Optional: chartAxisFields, Enums: map[string][]string{"type": {"category", "value", "time"}, "position": {"top", "bottom"}, "format": {"usd", "compact", "percent", "bytes", "duration"}}, Notes: chartAxisNotes}
	chartYAxis      = Shape{Required: []string{"type"}, Optional: chartAxisFields, Enums: map[string][]string{"type": {"category", "value", "time"}, "position": {"left", "right"}, "format": {"usd", "compact", "percent", "bytes", "duration"}}, Notes: chartAxisNotes}
	chartAxisLabel  = Shape{Optional: []string{"show", "rotate", "formatter"}, Notes: map[string]string{"rotate": "-90 to 90", "formatter": "value axes only: literal text around one {value}"}}
	chartAreaStyle  = Shape{}
	// chartSeriesFields are the fields each series type accepts beyond type,
	// name and data.
	chartSeriesFields = map[string][]string{
		"line": {"xAxisIndex", "yAxisIndex", "stack", "smooth", "step", "areaStyle", "symbolSize", "markLine", "dashedAfter", "entity"}, "bar": {"xAxisIndex", "yAxisIndex", "stack", "barWidth", "markLine", "entity"},
		"scatter": {"xAxisIndex", "yAxisIndex", "symbolSize", "markLine", "entity"}, "pie": {"radius", "center", "roseType"}, "heatmap": {"xAxisIndex", "yAxisIndex", "showValues"},
		"graph": {"links", "symbolSize", "categories"}, "sankey": {"links", "orient"}, "treemap": nil,
	}
	chartSeriesRequired = map[string][]string{"graph": {"type", "name", "data", "layout"}}
	chartSeriesEnums    = map[string]map[string][]string{
		"line": {"step": {"start", "middle", "end"}}, "pie": {"roseType": {"radius", "area"}}, "graph": {"layout": {"circular", "none"}}, "sankey": {"orient": {"horizontal", "vertical"}},
	}
	chartSeriesNotes = map[string]map[string]string{
		"line":    {"data": "1–200 numbers or null (one per category of the single category axis), or [x, y] pairs", "areaStyle": "{} to fill the area", "dashedAfter": "value or time x-coordinate after which the line renders dashed"},
		"bar":     {"data": "1–200 numbers or null (one per category of the single category axis), or [x, y] pairs", "barWidth": "1–80"},
		"scatter": {"data": "1–200 [x, y] pairs, or numbers with one category axis"},
		"heatmap": {"data": "[column, row, value] tuples indexing two category axes; must be the only series"},
		"pie":     {"data": "1–200 {name, value} points", "radius": "a percentage or [inner, outer]", "center": "[x%, y%]"},
		"graph":   {"data": "1–120 nodes; layout none needs x and y on every node", "links": "0–240 links"},
		"sankey":  {"data": "1–120 {name} nodes", "links": "0–240 acyclic links, at least one positive"},
		"treemap": {"data": "1–200 nodes in total, at most 5 levels deep"},
	}
	chartMarkLine      = Shape{Required: []string{"data"}, Notes: map[string]string{"data": "1–6 lines"}}
	chartMarkLineDatum = Shape{Required: []string{"name"}, Optional: []string{"xAxis", "yAxis"}, Notes: map[string]string{"xAxis": "exactly one of xAxis or yAxis, on a value or time axis"}}
	chartReferenceLine = Shape{Required: []string{"name"}, Optional: []string{"xAxis", "yAxis", "xAxisIndex", "yAxisIndex"}, Notes: map[string]string{"xAxis": "exactly one of xAxis or yAxis, on a value or time axis", "xAxisIndex": "optional axis index 0 or 1", "yAxisIndex": "optional axis index 0 or 1"}}
	chartPiePoint      = Shape{Required: []string{"name", "value"}, Optional: []string{"entity"}, Notes: map[string]string{"entity": "optional cross-panel focus key, at most 80 characters"}}
	chartGraphNode     = Shape{Required: []string{"id", "name"}, Optional: []string{"value", "x", "y", "symbolSize", "category"}, Notes: map[string]string{"category": "index into the series categories"}}
	chartSankeyNode    = Shape{Required: []string{"name"}}
	chartGraphLink     = Shape{Required: []string{"source", "target"}, Optional: []string{"value"}, Notes: map[string]string{"source": "node id", "target": "node id"}}
	chartSankeyLink    = Shape{Required: []string{"source", "target", "value"}, Notes: map[string]string{"source": "node name", "target": "node name"}}
	chartGraphCategory = Shape{Required: []string{"name"}, Optional: []string{"entity"}, Notes: map[string]string{"entity": "optional cross-panel focus key, at most 80 characters"}}
	chartTreeNode      = Shape{Required: []string{"name"}, Optional: []string{"value", "children"}, Notes: map[string]string{"value": "leaves only", "children": "nodes of the same shape"}}
)

// chartSeriesShape is the shape of one series of the given type.
func chartSeriesShape(typ string) Shape {
	required := chartSeriesRequired[typ]
	if required == nil {
		required = []string{"type", "name", "data"}
	}
	optional := []string{}
	for _, field := range chartSeriesFields[typ] {
		if !contains(required, field) {
			optional = append(optional, field)
		}
	}
	return Shape{Required: required, Optional: optional, Enums: chartSeriesEnums[typ], Notes: chartSeriesNotes[typ]}
}

// Layout nodes, in the order the schema lists them.
var (
	layoutNodeTypes  = []string{"panel", "stack", "grid", "section", "tabs", "disclosure", "switch", "fold"}
	layoutNodeShapes = map[string]Shape{
		"panel":      {Required: []string{"type", "panel_id"}, Optional: []string{"span"}},
		"stack":      {Required: []string{"type", "children"}, Optional: []string{"span"}},
		"grid":       {Required: []string{"type", "children"}, Optional: []string{"span", "columns"}, Notes: map[string]string{"columns": "2, 3 or 4; a cap, not a requirement"}},
		"section":    {Required: []string{"type", "title", "children"}, Optional: []string{"span", "description"}},
		"tabs":       {Required: []string{"type", "id", "items"}, Optional: []string{"span"}, Notes: map[string]string{"items": "1–8 tab items"}},
		"disclosure": {Required: []string{"type", "title", "children"}, Optional: []string{"span", "open"}},
		"switch":     {Required: []string{"type", "id", "items"}, Optional: []string{"span", "label", "default", "children"}, Notes: map[string]string{"items": "1–8 switch options", "default": "id of initially active item", "children": "shared subtree when items use slice_last instead of per-item children"}},
		"fold":       {Required: []string{"type", "label", "children"}, Optional: []string{"span", "open", "badge", "tone", "description"}, Enums: map[string][]string{"tone": {"info", "warning", "danger", "positive"}}, Notes: map[string]string{"open": "boolean, defaults to false", "badge": "optional short header badge, at most 80 characters", "description": "optional short subtitle, at most 200 characters"}},
	}
	layoutTabItem    = Shape{Required: []string{"id", "label", "children"}}
	layoutSwitchItem = Shape{Required: []string{"id", "label"}, Optional: []string{"children", "slice_last"}, Notes: map[string]string{"slice_last": "integer 1–200; client-side trailing category slice for chart and metric-chart panels"}}
)

// Live query fields per live panel type, with what each field holds.
var (
	liveQueryFields = map[string][]string{
		"live-collection":   {"collection", "project_ref", "status", "group_by", "limit"},
		"live-loops":        {"board", "health", "limit"},
		"live-loop":         {"card"},
		"live-cards":        {"board_refs", "project_ref", "card_ref", "label", "role", "status", "limit", "sort"},
		"live-initiatives":  {"board_refs", "project_ref", "card_ref", "limit", "sort"},
		"live-asks":         {"limit", "include_answered", "answered_only", "answered_within_hours", "card_ref"},
		"live-work-mix":     {"board_refs", "project_ref", "card_ref", "group_by"},
		"live-activity":     {"limit", "min_impact", "subject_refs", "collection"},
		"live-fleet-health": {},
	}
	querySorts        = []string{"priority", "updated", "title"}
	queryImpacts      = []string{"high", "normal", "low"}
	queryLoopHealth   = []string{"healthy", "stalled", "failing", "overdue", "unknown"}
	queryCollections  = map[string][]string{"initiatives": {"waiting_on_you", "at_risk", "stalled", "on_track"}, "loops": {"failing", "stopped_reporting", "flat", "improving", "unknown"}, "agents": {"stuck", "offline", "idle", "working"}}
	queryActivityKind = []string{"loops", "initiatives"}
)

func queryFieldNote(kind, field string) string {
	switch field {
	case "collection":
		if kind == "live-activity" {
			return "optional: loops or initiatives"
		}
		return "required: initiatives, loops or agents"
	case "status":
		if kind == "live-collection" {
			return "array of up to 8 unique state keys of the collection (see collection_states)"
		}
		return "card status text, at most 128 characters"
	case "group_by":
		if kind == "live-collection" {
			return "project (default) or none"
		}
		return "phase (default) or board"
	case "limit":
		switch kind {
		case "live-collection", "live-loops":
			return "integer 1–48, default 24"
		}
		return "integer 1–100, default 10"
	}
	return map[string]string{
		"project_ref": "topic:<handle>", "card_ref": "card:<handle>", "card": "required card:<handle>", "board": "board:<handle>",
		"board_refs": "array of up to 16 unique board:<handle> refs", "health": "comma-separated: healthy, stalled, failing, overdue, unknown",
		"label": "card label, at most 128 characters", "role": "assignee role, at most 128 characters", "sort": "priority (default), updated or title",
		"include_answered": "boolean", "answered_only": "boolean; implies include_answered", "answered_within_hours": "integer 1–720, default 168",
		"min_impact": "low (default), normal or high", "subject_refs": "array of up to 100 unique refs such as card:<handle>",
	}[field]
}

// PanelSchema describes everything one panel type accepts.
type PanelSchema struct {
	Type             string              `json:"type"`
	Live             bool                `json:"live"`
	SeriesBindable   bool                `json:"series_bindable"`
	Shapes           map[string]Shape    `json:"shapes,omitempty"`
	QueryFields      map[string]string   `json:"query_fields"`
	CollectionStates map[string][]string `json:"collection_states,omitempty"`
	Notes            []string            `json:"notes,omitempty"`
	Example          map[string]any      `json:"example"`
}

// DocumentShapes describes the report envelope, its panels and its layout.
func DocumentShapes() map[string]Shape {
	shapes := map[string]Shape{
		"report": reportShape, "projects[]": projectShape, "sources[]": sourceShape,
		"panels[]": withEnum(panelShape, "type", panelTypes), "panels[].source": {Optional: []string{"ctx", "series", "labels", "range", "agg"}, Enums: seriesSourceShape.Enums, Notes: seriesSourceShape.Notes},
		"panels[].source.ctx": ctxShape, "panels[].fallback": fallbackShape,
		"layout tabs.items[]": layoutTabItem, "layout switch.items[]": layoutSwitchItem,
	}
	for _, typ := range layoutNodeTypes {
		shapes["layout "+typ] = layoutNodeShapes[typ]
	}
	return normalizeShapes(shapes)
}

// LayoutNodeTypes lists the layout node types in display order.
func LayoutNodeTypes() []string { return append([]string(nil), layoutNodeTypes...) }

// DescribePanel returns the schema of one panel type.
func DescribePanel(typ string) (PanelSchema, bool) {
	if !contains(panelTypes, typ) {
		return PanelSchema{}, false
	}
	// QueryFields is always an object: empty means the type accepts no query fields.
	schema := PanelSchema{Type: typ, Live: IsLive(typ), SeriesBindable: contains(seriesBindableTypes, typ), QueryFields: map[string]string{}, Example: panelExample(typ)}
	if fields, live := liveQueryFields[typ]; live {
		for _, field := range fields {
			schema.QueryFields[field] = queryFieldNote(typ, field)
		}
		if typ == "live-collection" {
			schema.CollectionStates = queryCollections
		}
		schema.Notes = append(schema.Notes, "Put the query object in data (or query). Every field is optional unless noted; unknown or null fields are rejected.")
		return schema, true
	}
	if typ == "live-timeline" {
		schema.Shapes = normalizeShapes(map[string]Shape{"source": seriesSourceShape})
		schema.Notes = append(schema.Notes, "Requires a source series binding and data {}. Range at most 90d; agg and fallback are not accepted.")
		return schema, true
	}
	schema.Shapes = normalizeShapes(panelDataShapes(typ))
	if typ == "chart" {
		schema.Notes = append(schema.Notes, "Series types: "+strings.Join(chartTypes, ", ")+". Each is described at data.option.series[type=<type>]. Graph, sankey, treemap and heatmap need a single series; pie cannot share a plot.")
	}
	if schema.SeriesBindable {
		schema.Notes = append(schema.Notes, "May bind source.series or source.ctx instead: set source, data {}, and an optional fallback {as_of, data} in this data shape.")
	}
	return schema, true
}

func panelDataShapes(typ string) map[string]Shape {
	switch typ {
	case "explanation":
		return map[string]Shape{"data": explanationData}
	case "callout":
		return map[string]Shape{"data": calloutData}
	case "metric":
		return map[string]Shape{"data": metricData}
	case "metric-strip":
		return map[string]Shape{"data": metricStripData, "data.items[]": metricStripItem}
	case "comparison":
		return map[string]Shape{"data": comparisonData, "data.items[]": comparisonItem, "data.items[].attributes[]": comparisonAttr}
	case "evidence-table", "table":
		return map[string]Shape{"data": tableData, "data.rows[]": tableRow, "data.rows[].cells[meter]": tableCellMeter, "data.rows[].cells[pill]": tableCellPill, "data.rows[].cells[spark]": tableCellSpark, "data.rows[].cells[link]": tableCellLink}
	case "milestone-timeline":
		return map[string]Shape{"data": milestoneData, "data.items[]": milestoneItem}
	case "dependency-diagram":
		return map[string]Shape{"data": dependencyData, "data.nodes[]": dependencyNode, "data.edges[]": dependencyEdge}
	case "metric-chart":
		return map[string]Shape{"data": metricChartData, "data.points[]": metricChartPt}
	case "artifact-preview":
		return map[string]Shape{"data": artifactData}
	case "chart":
		shapes := map[string]Shape{
			"data": chartData, "data.option": chartOption, "data.option.legend": chartLegend,
			"data.option.xAxis[]": chartXAxis, "data.option.yAxis[]": chartYAxis, "data.option.*Axis[].axisLabel": chartAxisLabel,
			"data.option.referenceLines[]": chartReferenceLine,
		}
		for _, typ := range chartTypes {
			series := fmt.Sprintf("data.option.series[type=%s]", typ)
			shapes[series] = chartSeriesShape(typ)
			switch typ {
			case "line", "bar", "scatter":
				shapes[series+".markLine"] = chartMarkLine
				shapes[series+".markLine.data[]"] = chartMarkLineDatum
				if typ == "line" {
					shapes[series+".areaStyle"] = chartAreaStyle
				}
			case "pie":
				shapes[series+".data[]"] = chartPiePoint
			case "graph":
				shapes[series+".data[]"] = chartGraphNode
				shapes[series+".links[]"] = chartGraphLink
				shapes[series+".categories[]"] = chartGraphCategory
			case "sankey":
				shapes[series+".data[]"] = chartSankeyNode
				shapes[series+".links[]"] = chartSankeyLink
			case "treemap":
				shapes[series+".data[]"] = chartTreeNode
			}
		}
		return shapes
	}
	return nil
}

func withEnum(shape Shape, field string, values []string) Shape {
	enums := map[string][]string{field: values}
	for key, value := range shape.Enums {
		enums[key] = value
	}
	shape.Enums = enums
	return shape
}

// normalizeShapes gives every shape non-null field lists for stable JSON.
func normalizeShapes(shapes map[string]Shape) map[string]Shape {
	for path, shape := range shapes {
		if shape.Required == nil {
			shape.Required = []string{}
		}
		if shape.Optional == nil {
			shape.Optional = []string{}
		}
		shapes[path] = shape
	}
	return shapes
}
