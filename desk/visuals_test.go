package desk

import (
	"agent-nexus-visualreport"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const askVisual = `{"type":"metric-strip","title":"KPIs","data":{"items":[{"label":"MRR","value":"$1","detail":"<up>","entity":"mrr"}]}}`

func TestDashboardLinkValidation(t *testing.T) {
	ok := DashboardLink{Workspace: "ws_1", Slug: "company.v2", Label: "Company é", PanelID: "kpis:1", Entity: "Churn rate"}
	check := func(name, want string, links ...DashboardLink) {
		t.Helper()
		err := Ask{DashboardLinks: links}.check()
		var invalid *ValidationError
		if want == "" && err == nil {
			return
		}
		if !errors.As(err, &invalid) || want == "" || !strings.Contains(strings.Join(invalid.Details, "\n"), want) {
			t.Errorf("%s: %v %+v, want %q", name, err, invalid, want)
		}
	}
	check("six", "", ok, ok, ok, ok, ok, ok)
	check("seven", "at most 6", ok, ok, ok, ok, ok, ok, ok)
	for _, slug := range []string{"", "Upper", "../x", "a/b", ".a", "a b", "a\n", strings.Repeat("a", 81)} {
		check("slug "+slug, "dashboard_links[1].slug", ok, DashboardLink{Slug: slug})
	}
	check("workspace", "dashboard_links[0].workspace", DashboardLink{Slug: "a", Workspace: "a/b"})
	check("panel", "dashboard_links[0].panel_id", DashboardLink{Slug: "a", PanelID: "a b"})
	check("label", "dashboard_links[0].label", DashboardLink{Slug: "a", Label: strings.Repeat("é", 81)})
	check("label length", "", DashboardLink{Slug: "a", Label: strings.Repeat("é", 80)})
	check("entity", "dashboard_links[0].entity", DashboardLink{Slug: "a", Entity: "a\x00b"})
	check("blank", "dashboard_links[0].entity", DashboardLink{Slug: "a", Entity: " "})
}

func TestAskVisualsOverHTTP(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	const ask = `{"title":"Ship?","idempotency_key":"k","dashboard_links":[{"slug":"company","entity":"churn"},{"workspace":"other","slug":"ops"}],"visuals":[` + askVisual + `]}`
	first := call("a", "POST", "/v2/w/asks", ask, 200)
	if call("a", "POST", "/v2/w/asks", ask, 200) != first {
		t.Fatal("retry created another ask")
	}
	var r Receipt
	if err := json.Unmarshal([]byte(first), &r); err != nil {
		t.Fatal(err)
	}
	type proposal struct {
		DashboardLinks []DashboardLink   `json:"dashboard_links"`
		Visuals        []json.RawMessage `json:"visuals"`
	}
	read := func(token, path string) proposal {
		t.Helper()
		var out struct{ Entries []proposal }
		if err := json.Unmarshal([]byte(call(token, "GET", path+string(r.ID), "", 200)), &out); err != nil || len(out.Entries) == 0 {
			t.Fatal(err)
		}
		return out.Entries[0]
	}
	const thread, own = "/v2/w/inbox/threads/", "/v2/w/asks/"
	for _, p := range []proposal{read("h", thread), read("a", own)} {
		if len(p.DashboardLinks) != 2 || p.DashboardLinks[0] != (DashboardLink{Workspace: "w", Slug: "company", Entity: "churn"}) || p.DashboardLinks[1].Workspace != "other" || len(p.Visuals) != 1 || !strings.Contains(string(p.Visuals[0]), "MRR") {
			t.Fatalf("%+v", p)
		}
	}
	revise := own + string(r.ID) + "/revise"
	// An unrelated revision keeps both. An explicit empty list clears one.
	call("a", "POST", revise, `{"title":"Ship now?","request_key":"1"}`, 200)
	if p := read("h", thread); len(p.DashboardLinks) != 2 || len(p.Visuals) != 1 {
		t.Fatalf("%+v", p)
	}
	change := `{"dashboard_links":[],"visuals":[` + askVisual + `,` + askVisual + `],"request_key":"2"}`
	call("a", "POST", revise, change, 200)
	call("a", "POST", revise, change, 200)
	call("a", "POST", revise, `{"dashboard_links":[],"request_key":"2"}`, 409)
	if p := read("h", thread); len(p.DashboardLinks) != 0 || len(p.Visuals) != 2 {
		t.Fatalf("%+v", p)
	}
	if body := call("a", "POST", revise, `{"visuals":[{"type":"metric"}]}`, 400); !strings.Contains(body, "visuals[0]: required fields are missing: title") {
		t.Fatal(body)
	}
	if body := call("a", "POST", "/v2/w/asks", `{"title":"Ship?","idempotency_key":"bad","dashboard_links":[{"slug":"A/b"}]}`, 400); !strings.Contains(body, "dashboard_links[0].slug") {
		t.Fatal(body)
	}
	call("a", "POST", "/v2/w/asks", `{"title":"Ship?","idempotency_key":"bad","dashboard_links":[{"slug":"a","url":"https://example.com"}]}`, 400)
	call("a", "POST", "/v2/w/tells", `{"title":"FYI","idempotency_key":"tell","visuals":[1]}`, 400)
}

// Hashes stored before these fields existed must still match a retry.
func TestAskFingerprintUnchangedWithoutVisuals(t *testing.T) {
	for _, v := range []any{Ask{}, revision{}} {
		if raw := string(pack(v)); strings.Contains(raw, "visuals") || strings.Contains(raw, "dashboard_links") {
			t.Error(raw)
		}
	}
}

func TestOpenAsksDecisionFields(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	w := s.In("ws 1")
	ids := map[ThreadID]string{}
	for _, q := range []Ask{
		{Key: "flag", Title: "Flag", Options: []Option{{Label: "No"}, {Label: "Yes", Recommended: true}}},
		{Key: "text", Title: "Text", Recommendation: "go", Options: []Option{{Label: "Go now", Value: "go"}}},
		{Key: "none", Title: "None"},
	} {
		r, err := w.Create(ctx, "a", q, false)
		if err != nil {
			t.Fatal(err)
		}
		ids[r.ID] = q.Title
	}
	page, err := w.OpenAsks(ctx, "")
	if err != nil || len(page.Asks) != 3 {
		t.Fatal(page, err)
	}
	want := map[string]struct {
		option string
		count  int
	}{"Flag": {"Yes", 2}, "Text": {"Go now", 1}, "None": {"", 0}}
	for _, item := range page.Asks {
		raw := string(pack(item))
		if w := want[item.Title]; item.RecommendedOption != w.option || item.OptionsCount != w.count || strings.Contains(raw, "recommended_option") != (w.option != "") {
			t.Errorf("%s", raw)
		}
		if item.WorkspaceID != "ws 1" || item.Priority != "normal" || item.InboxPath != "/hosted/inbox?open=ws+1/"+string(item.ThreadID) || !visualreport.SafeInternalPath(item.InboxPath) || ids[item.ThreadID] != item.Title {
			t.Errorf("%s", raw)
		}
	}
}
