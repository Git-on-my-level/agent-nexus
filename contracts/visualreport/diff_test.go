package visualreport

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func diffReport(t *testing.T, summary string, panels ...any) []byte {
	t.Helper()
	raw, err := json.Marshal(exObj{"summary": summary, "panels": panels})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func diffStrip(pairs ...string) exObj {
	items := exList{}
	for i := 0; i < len(pairs); i += 2 {
		items = append(items, exObj{"label": pairs[i], "value": pairs[i+1]})
	}
	return exObj{"id": "kpis", "type": "metric-strip", "title": "KPIs", "data": exObj{"items": items}}
}

func diffTable(rows ...any) exObj {
	return exObj{"id": "work", "type": "table", "title": "Initiatives", "data": exObj{"columns": exList{"Name", "Status"}, "rows": rows}}
}

func diffRow(entity, name, pill string) exObj {
	row := exObj{"cells": exList{name, exObj{"pill": pill}}}
	if entity != "" {
		row["entity"] = entity
	}
	return row
}

func TestDiffSnapshots(t *testing.T) {
	prev := diffReport(t, "Calm", diffStrip("MRR", "$10", "Users", "5", "Gone", "1"),
		diffTable(diffRow("churn", "Churn", "Unknown"), diffRow("", "Battery", "On track")),
		exObj{"id": "p95", "type": "metric", "title": "p95", "data": exObj{"value": 212, "unit": "ms"}})
	curr := diffReport(t, "Busy", diffTable(diffRow("", "Battery", "On track"), diffRow("churn", "Churn rate", "Needs You"), diffRow("", "New", "Blocked")),
		diffStrip("New", "1", "Users", "6", "MRR", "$12"),
		exObj{"id": "p95", "type": "metric", "title": "p95", "data": exObj{"value": 212, "unit": "ms"}})
	want := SnapshotDiff{
		SummaryChanged: true, PrevSummary: "Calm", CurrSummary: "Busy",
		KPIChanges:         []KPIChange{{"Users", "5", "6"}, {"MRR", "$10", "$12"}},
		TableStatusChanges: []TableStatusChange{{"Initiatives", "Churn rate", "Unknown", "Needs You"}},
		Headline:           "Churn rate: Unknown → Needs You · 2 KPIs changed",
	}
	for range 3 {
		if got := DiffSnapshots(prev, curr); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v", got)
		}
	}
	if got := DiffSnapshots(curr, curr); got.SummaryChanged || len(got.KPIChanges)+len(got.TableStatusChanges) != 0 || got.Headline != "No tracked changes" {
		t.Fatalf("%+v", got)
	}
}

func TestDiffHeadlinesAndEdges(t *testing.T) {
	metric := func(value any) exObj {
		return exObj{"id": "m", "type": "metric", "title": "p95", "data": exObj{"value": value, "unit": "ms"}}
	}
	bound := func(value any) exObj {
		return exObj{"id": "m", "type": "metric", "title": "Open", "data": exObj{}, "fallback": exObj{"data": exObj{"value": value}}}
	}
	link := func(pill string) exObj {
		return exObj{"cells": exList{exObj{"link": "/inbox", "label": "Churn"}, exObj{"pill": pill}}}
	}
	long := strings.Repeat("é", 100)
	for _, tc := range []struct {
		name, want string
		prev, curr []byte
	}{
		{"summary", "Summary updated", diffReport(t, "a"), diffReport(t, "b")},
		{"number", "p95: 212.5 ms → 1000000 ms", diffReport(t, "", metric(212.5)), diffReport(t, "", metric(1000000))},
		{"fallback", "Open: 1 → 2", diffReport(t, "", bound(1)), diffReport(t, "", bound(2))},
		{"more", "A: x → y · 1 more status change · 1 KPI changed",
			diffReport(t, "", diffTable(diffRow("", "A", "x"), diffRow("", "B", "x")), metric(1)),
			diffReport(t, "", diffTable(diffRow("", "A", "y"), diffRow("", "B", "y")), metric(2))},
		{"link label", "Churn: x → y", diffReport(t, "", diffTable(link("x"))), diffReport(t, "", diffTable(link("y")))},
		{"clipped", strings.Repeat("é", 59) + "…: x → y", diffReport(t, "", diffTable(diffRow("", long, "x"))), diffReport(t, "", diffTable(diffRow("", long, "y")))},
		{"ambiguous rows", "No tracked changes", diffReport(t, "", diffTable(diffRow("", "A", "x"), diffRow("", "A", "y"))), diffReport(t, "", diffTable(diffRow("", "A", "y"), diffRow("", "A", "x")))},
		{"no previous", "No comparable snapshot", nil, diffReport(t, "a")},
		{"null", "No comparable snapshot", []byte("null"), diffReport(t, "a")},
		{"malformed panels", "No tracked changes", []byte(`{"panels":[1,null,{"id":"m","type":"table","data":{"columns":1,"rows":[2,{"cells":[null]}]}}]}`), []byte(`{"panels":[{"id":"m","type":"table","data":{"rows":[3]}},null]}`)},
	} {
		if got := DiffSnapshots(tc.prev, tc.curr); got.Headline != tc.want || got.KPIChanges == nil || got.TableStatusChanges == nil {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}
