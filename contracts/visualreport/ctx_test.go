package visualreport

import (
	"strings"
	"testing"
)

func TestSnapshotPanels(t *testing.T) {
	dataTypes := []string{"metric", "metric-strip", "chart", "metric-chart", "table", "evidence-table"}
	for _, typ := range PanelTypes() {
		panel := panelExample(typ)
		raw := reportWithPanel(t, panel)
		want := contains(dataTypes, typ)
		static := want || typ == "callout" || typ == "explanation" || typ == "comparison"
		if !Validate(raw).Valid || ValidateSnapshot(raw).Valid != static {
			t.Errorf("unexpected static validation for %s", typ)
		}
		panel["source"] = exObj{"ctx": CtxSource{"team/dev-1", "open_items"}}
		panel["fallback"] = exObj{"as_of": "2026-01-01T00:00:00Z", "data": panel["data"]}
		panel["data"] = exObj{}
		raw = reportWithPanel(t, panel)
		if Validate(raw).Valid != want || ValidateSnapshot(raw).Valid != want {
			t.Errorf("unexpected ctx validation for %s", typ)
		}
		delete(panel, "source")
		if ValidateSnapshot(reportWithPanel(t, panel)).Valid != static {
			t.Errorf("unexpected fallback validation for %s", typ)
		}
	}
}

func TestCtxSource(t *testing.T) {
	p := panelExample("metric")
	p["data"] = exObj{}
	for _, ctx := range []any{nil, exObj{}, CtxSource{"/a", "v"}, CtxSource{"a/", "v"},
		CtxSource{"a/../b", "v"}, CtxSource{strings.Repeat("a", 128), "v"},
		CtxSource{"a", "SELECT 1"}, CtxSource{"a", "v;"}, CtxSource{"a", "a.b"},
		CtxSource{"a", strings.Repeat("v", 64)}, exObj{"circle": "a", "view": "v", "sql": "x"}} {
		p["source"] = exObj{"ctx": ctx}
		raw := reportWithPanel(t, p)
		if Validate(raw).Valid || ValidateSnapshot(raw).Valid {
			t.Errorf("accepted invalid ctx %v", ctx)
		}
	}
	source := exObj{"series": "events"}
	p["source"] = source
	raw := reportWithPanel(t, p)
	if !Validate(raw).Valid || ValidateSnapshot(raw).Valid {
		t.Fatal("series must remain v1 only")
	}
	source["ctx"] = CtxSource{"a", "v"}
	raw = reportWithPanel(t, p)
	if Validate(raw).Valid || ValidateSnapshot(raw).Valid {
		t.Fatal("accepted both bindings")
	}
	delete(source, "series")
	raw = reportWithPanel(t, p)
	panels, err := ParseAll(string(raw))
	if err != nil || len(panels) != 1 || panels[0].Source == nil || panels[0].Source.Ctx == nil || !ValidateSnapshot(raw).Valid {
		t.Fatal("lost ctx binding", err)
	}
}
