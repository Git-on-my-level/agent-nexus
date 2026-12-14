package app

import (
	"strings"

	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/visualreport"
)

func parseReportSchemaArgs(args []string) (string, error) {
	fs := newSilentFlagSet("report schema")
	var panelType trackedString
	fs.Var(&panelType, "type", "Panel type to describe")
	if err := fs.Parse(args); err != nil {
		return "", errnorm.Usage("invalid_flags", err.Error())
	}
	if len(fs.Args()) != 0 {
		return "", errnorm.Usage("invalid_args", "unexpected arguments for `anx report schema`; use --type <panel-type> for one type")
	}
	typ := strings.TrimSpace(panelType.value)
	if panelType.set {
		if _, ok := visualreport.DescribePanel(typ); !ok {
			return "", errnorm.WithDetails(errnorm.Usage("invalid_request", "unknown panel type; --type must be one of: "+strings.Join(visualreport.PanelTypes(), ", ")), map[string]any{"type": typ, "panel_types": visualreport.PanelTypes()})
		}
	}
	return typ, nil
}

func runReportSchema(args []string) (*commandResult, error) {
	typ, err := parseReportSchemaArgs(args)
	if err != nil {
		return nil, err
	}
	if typ != "" {
		panel, _ := visualreport.DescribePanel(typ)
		return &commandResult{Text: "Visual report panel schema: " + typ, Data: map[string]any{"kind": visualreport.Kind, "schema_version": visualreport.Version, "panel": panel}}, nil
	}
	return &commandResult{Text: "Visual report schema v1. Use `anx report publish` to give humans a dashboard.", Data: reportSchema()}, nil
}

func reportSchema() map[string]any {
	panels := map[string]any{}
	for _, typ := range visualreport.PanelTypes() {
		panels[typ], _ = visualreport.DescribePanel(typ)
	}
	return map[string]any{
		"kind":           visualreport.Kind,
		"schema_version": visualreport.Version,
		"panel_types":    visualreport.PanelTypes(),
		"document":       visualreport.DocumentShapes(),
		"panels":         panels,
		"limits": map[string]any{
			"bytes": 131072, "projects": 16, "sources": 64, "panels": 32, "title_chars": 200,
			"text_chars": 12000, "cell_chars": 2000, "url_chars": 2048, "columns": 12,
			"rows": 200, "milestones": 100, "nodes": 40, "edges": 80, "points": 200,
			"chart_series": 12, "chart_total_points": 1200, "chart_nodes": 120, "chart_links": 240,
			"chart_depth": 5, "chart_categories": 12, "chart_mark_lines": 6,
			"chart_label_chars": 200, "chart_caption_chars": 2000, "chart_magnitude": 1000000000000,
			"chart_min_nonzero_magnitude": 1e-100, "layout_nodes": 100, "layout_depth": 6,
			"layout_children": 32, "layout_tabs": 8, "errors": 20,
		},
		// Layout is optional on purpose. The renderer places panels from the
		// width it has and what each panel carries, so the default advice is
		// to publish panels and let it compose them. Node shapes are in
		// document under "layout <type>".
		"layout": map[string]any{
			"required": false,
			"advice":   "Omit layout. Panels flow into a responsive grid: one column when there is not room for more, wide content (plan graphs, charts, tables) on its own row.",
			"nodes":    visualreport.LayoutNodeTypes(),
			"overrides": map[string]any{
				"grid.columns": "Optional maximum of 2, 3 or 4 columns. Never a requirement; fewer are used when panels would be too narrow.",
				"span":         "Optional 1-4. In a grid with no columns, 2 or more means the full row.",
			},
		},
		"example": map[string]any{
			"kind": visualreport.Kind, "schema_version": visualreport.Version, "title": "Project evidence report",
			"summary": "A report with an explicit evidence boundary.", "generated_at": "2026-10-03T06:38:37Z",
			"projects": []any{map[string]any{"id": "project-a", "title": "Project A", "summary": "No operational evidence has been collected.", "outcome": "Qualification unknown"}},
			"sources":  []any{},
			"panels": []any{map[string]any{
				"id": "asks", "project_id": "project-a", "type": "live-asks", "title": "Open asks",
				"author": "unknown", "provenance": "reported", "observed_at": nil, "freshness": "unavailable", "source_ids": []any{},
				"data": map[string]any{"limit": 8},
			}},
		},
	}
}
