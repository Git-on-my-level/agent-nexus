package visualreport

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// SnapshotDiff describes what changed between two snapshots of a dashboard.
// It compares values present in both, so adding, removing or reordering panels,
// KPIs and rows is not reported as a change of value.
type SnapshotDiff struct {
	SummaryChanged     bool                `json:"summary_changed"`
	PrevSummary        string              `json:"prev_summary,omitempty"`
	CurrSummary        string              `json:"curr_summary,omitempty"`
	KPIChanges         []KPIChange         `json:"kpi_changes"`
	TableStatusChanges []TableStatusChange `json:"table_status_changes"`
	Headline           string              `json:"headline"`
}

type KPIChange struct {
	Label     string `json:"label"`
	PrevValue string `json:"prev_value"`
	CurrValue string `json:"curr_value"`
}

type TableStatusChange struct {
	PanelTitle string `json:"panel_title"`
	RowKey     string `json:"row_key"`
	PrevPill   string `json:"prev_pill"`
	CurrPill   string `json:"curr_pill"`
}

// DiffSnapshots compares two report documents. Changes follow the order of the
// current report. Panels match by id, KPIs by label, and rows by entity or
// their first text cell. Names that repeat within a panel are ambiguous and
// are left out.
func DiffSnapshots(prev, curr []byte) SnapshotDiff {
	diff := SnapshotDiff{KPIChanges: []KPIChange{}, TableStatusChanges: []TableStatusChange{}}
	var before, after map[string]any
	if json.Unmarshal(prev, &before) != nil || json.Unmarshal(curr, &after) != nil || before == nil || after == nil {
		diff.Headline = "No comparable snapshot"
		return diff
	}
	from, _ := before["summary"].(string)
	to, _ := after["summary"].(string)
	if from != to {
		diff.SummaryChanged, diff.PrevSummary, diff.CurrSummary = true, from, to
	}
	old := map[string]map[string]any{}
	for _, raw := range slice(before["panels"]) {
		if panel, ok := raw.(map[string]any); ok {
			id, _ := panel["id"].(string)
			old[id] = panel
		}
	}
	for _, raw := range slice(after["panels"]) {
		panel, _ := raw.(map[string]any)
		id, _ := panel["id"].(string)
		previous, exists := old[id]
		if !exists || id == "" {
			continue
		}
		values := panelKPIs(previous).values()
		for _, kpi := range panelKPIs(panel).unique() {
			if was, ok := values[kpi.key]; ok && was != kpi.value {
				diff.KPIChanges = append(diff.KPIChanges, KPIChange{kpi.label, was, kpi.value})
			}
		}
		title, _ := panel["title"].(string)
		values = panelPills(previous).values()
		for _, pill := range panelPills(panel).unique() {
			if was, ok := values[pill.key]; ok && was != pill.value {
				diff.TableStatusChanges = append(diff.TableStatusChanges, TableStatusChange{title, pill.label, was, pill.value})
			}
		}
	}
	diff.Headline = diff.headline()
	return diff
}

type diffValue struct{ key, label, value string }
type diffValues []diffValue

func (items diffValues) unique() diffValues {
	count := map[string]int{}
	for _, item := range items {
		count[item.key]++
	}
	out := diffValues{}
	for _, item := range items {
		if count[item.key] == 1 {
			out = append(out, item)
		}
	}
	return out
}

func (items diffValues) values() map[string]string {
	out := map[string]string{}
	for _, item := range items.unique() {
		out[item.key] = item.value
	}
	return out
}

// diffData returns the panel's static data, or the fallback a bound panel shows
// until its source is resolved.
func diffData(panel map[string]any) map[string]any {
	data, _ := panel["data"].(map[string]any)
	if len(data) == 0 {
		fallback, _ := panel["fallback"].(map[string]any)
		data, _ = fallback["data"].(map[string]any)
	}
	return data
}

func panelKPIs(panel map[string]any) (out diffValues) {
	data := diffData(panel)
	switch panel["type"] {
	case "metric":
		label, _ := panel["title"].(string)
		value, ok := data["value"].(string)
		if n, number := numeric(data["value"]); number {
			value, ok = strconv.FormatFloat(n, 'f', -1, 64), true
		}
		if unit, _ := data["unit"].(string); unit != "" {
			value += " " + unit
		}
		if ok {
			out = append(out, diffValue{"metric", label, value})
		}
	case "metric-strip":
		for _, raw := range slice(data["items"]) {
			item, _ := raw.(map[string]any)
			label, named := item["label"].(string)
			value, ok := item["value"].(string)
			if named && ok {
				out = append(out, diffValue{"item " + label, label, value})
			}
		}
	}
	return out
}

func panelPills(panel map[string]any) (out diffValues) {
	if panel["type"] != "table" && panel["type"] != "evidence-table" {
		return nil
	}
	data := diffData(panel)
	columns := slice(data["columns"])
	for _, raw := range slice(data["rows"]) {
		row, _ := raw.(map[string]any)
		cells := slice(row["cells"])
		label := ""
		for _, cell := range cells {
			text, _ := cell.(string)
			if link, ok := cell.(map[string]any); ok && link["link"] != nil {
				text, _ = link["label"].(string)
			}
			if label = strings.TrimSpace(text); label != "" {
				break
			}
		}
		entity, _ := row["entity"].(string)
		key := "entity " + entity
		if entity == "" {
			key = "label " + label
		}
		if label == "" {
			label = entity
		}
		if label == "" {
			continue
		}
		for i, cell := range cells {
			object, _ := cell.(map[string]any)
			pill, ok := object["pill"].(string)
			if !ok || i >= len(columns) {
				continue
			}
			column, _ := columns[i].(string)
			out = append(out, diffValue{key + "\x00" + column, label, pill})
		}
	}
	return out
}

func clip(text string) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) > 60 {
		return string(runes[:59]) + "…"
	}
	return string(runes)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func (d SnapshotDiff) headline() string {
	change := func(label, from, to string) string {
		return clip(label) + ": " + clip(from) + " → " + clip(to)
	}
	parts := []string{}
	if n := len(d.TableStatusChanges); n > 0 {
		first := d.TableStatusChanges[0]
		parts = append(parts, change(first.RowKey, first.PrevPill, first.CurrPill))
		if n > 1 {
			parts = append(parts, plural(n-1, "more status change", "more status changes"))
		}
	}
	if n := len(d.KPIChanges); n == 1 && len(parts) == 0 {
		first := d.KPIChanges[0]
		parts = append(parts, change(first.Label, first.PrevValue, first.CurrValue))
	} else if n > 0 {
		parts = append(parts, plural(n, "KPI changed", "KPIs changed"))
	}
	if len(parts) == 0 {
		if d.SummaryChanged {
			return "Summary updated"
		}
		return "No tracked changes"
	}
	return strings.Join(parts, " · ")
}
