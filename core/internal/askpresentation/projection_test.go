package askpresentation

import (
	"reflect"
	"testing"
)

func TestProjectAskPresentation(t *testing.T) {
	p := map[string]any{
		"situation": "Two routes are available.", "recommendation": map[string]any{"action": "Open", "why": "The review is complete."},
		"alternatives":       []any{map[string]any{"action": "Wait", "consequence": "One more day."}},
		"response_proposals": []any{"Open", "Wait"},
		"review_links":       []any{map[string]any{"label": "Report", "url": "https://example.org/report"}},
		"evidence":           []any{map[string]any{"label": "Duplicate", "url": "https://example.org/report/"}, map[string]any{"label": "Evidence", "url": "https://example.org/evidence"}},
	}
	dst := map[string]any{}
	refs := []string{"card:work", "event:run", "doc:design", "ruling:route"}
	ProjectAskPresentation(dst, p, refs, false, false)
	opts := dst["options"].([]Option)
	if dst["execution_mode"] != "agent_wake" || !opts[0].Recommended || opts[0].Why != dst["recommendation_why"] || opts[1].Consequence != "One more day." || !reflect.DeepEqual(p["alternatives"], dst["alternatives"]) {
		t.Fatal(dst)
	}
	links := dst["links"].([]map[string]any)
	if len(links) != 6 || links[2]["ref"] != refs[0] || !reflect.DeepEqual(refs, dst["refs"]) {
		t.Fatal(links, dst["refs"])
	}
	p["recommendation"] = "Legacy recommendation"
	dst = map[string]any{}
	ProjectAskPresentation(dst, p, nil, false, false)
	if dst["recommendation"] != p["recommendation"] {
		t.Fatal(dst)
	}
}

func TestAccessOptionOrderComesFromProducer(t *testing.T) {
	opts := AccessOptions("Approve permission")
	got := OptionsFor(map[string]any{"options": []Option{opts[1], opts[0]}}, false, true)
	if got[0].Action != "deny_access" || got[0].Outcome != "denied" {
		t.Fatal(got)
	}
	opts[1].Outcome = "approved"
	if got := OptionsFor(map[string]any{"options": opts}, false, true); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestProjectAskProvenance(t *testing.T) {
	sources := []any{map[string]any{"ref": "card:budget", "note": "Read the export"}}
	p := map[string]any{"situation": "Two invoices are due.", "checked_sources": sources,
		"missing_context": "The bank feed is private.", "category": "human_decision"}
	dst := map[string]any{}
	ProjectAskPresentation(dst, p, nil, false, false)
	if !reflect.DeepEqual(dst["checked_sources"], sources) || dst["missing_context"] != p["missing_context"] || dst["category"] != "human_decision" {
		t.Fatal(dst)
	}
}
