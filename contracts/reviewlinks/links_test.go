package reviewlinks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReviewLinkKinds(t *testing.T) {
	for _, tc := range []struct{ url, label, want string }{
		{"https://github.com/example/checkout/pull/42#discussion", "Change", "pr"},
		{"https://github.com/example/checkout/issues/42", "Issue", "link"},
		{"https://example.org/capture.PNG?raw=1", "Capture", "screenshot"},
		{"https://testflight.apple.com/join/123", "Installation", "preview"},
		{"https://checkout.vercel.app", "Checkout", "preview"},
		{"https://example.org/builds/42", "Checkout preview", "preview"},
		{"/o/example/w/checkout/initiatives/card%3Arenewal", "Renewal", "card"},
		{"https://example.org/object", "card:renewal", "card"},
		{"https://docs.google.com/document/d/123", "Notes", "doc"},
		{"https://github.com/example/checkout/blob/main/README.md", "Notes", "doc"},
		{"https://example.org/reference", "Reference", "link"},
	} {
		t.Run(tc.label+" "+tc.url, func(t *testing.T) {
			links := Effective(map[string]any{"evidence": []map[string]any{{"url": tc.url, "label": tc.label}}})
			if len(links) != 1 || links[0].Kind != tc.want || links[0].Label != tc.label {
				t.Fatalf("Effective = %#v, want %s with its evidence label", links, tc.want)
			}
		})
	}
}

func TestReviewLinkValidation(t *testing.T) {
	for _, raw := range []string{"javascript:alert(1)", "//example.org", "https:///example.org", "/other/site", "/o/../../elsewhere", "/o/ABC%5cdef", "https://@example.org", "https://user:pass@example.org", "https://example.org/a b"} {
		if ValidURL(raw) {
			t.Errorf("accepted %q", raw)
		}
	}
	entry := map[string]any{"url": "https://example.org", "label": strings.Repeat("界", MaxLabel), "extra": true}
	if err := ValidateLinks([]map[string]any{entry}); err == nil || !strings.Contains(err.Error(), "unknown review_links[0] field") {
		t.Fatalf("unknown field: %v", err)
	}
	delete(entry, "extra")
	if err := ValidateLinks([]map[string]any{entry}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLinks(make([]map[string]any, MaxAuthored+1)); err == nil {
		t.Fatal("accepted too many links")
	}
}

func TestReviewLinkDerivation(t *testing.T) {
	rows := loadAsks(t, "testdata/asks.json")
	for i, tc := range []struct {
		structured, derived int
		needs               bool
		kind                string
	}{
		{2, 2, true, "pr"},
		{0, 2, true, "pr"},
		{0, 2, true, "link"},
		{1, 1, true, "screenshot"},
		{0, 1, true, "doc"},
		{0, 0, true, ""},
		{0, 0, false, ""},
	} {
		payload := rows[i]
		t.Run(str(payload["title"]), func(t *testing.T) {
			structured := Effective(payload)
			links := Derive(payload, nil)
			if len(structured) != tc.structured || len(links) != tc.derived || NeedsReview(payload) != tc.needs {
				t.Fatalf("structured %v, derived %v, needs review %t", structured, links, NeedsReview(payload))
			}
			if len(links) > 0 && links[0].Kind != tc.kind {
				t.Fatalf("first link %v, want kind %s", links[0], tc.kind)
			}
			if !slices.Equal(structured, links[:len(structured)]) {
				t.Fatalf("lost authored ordering or labels: %#v", links)
			}
		})
	}
	ambiguous := Derive(map[string]any{"title": "Ship example/client#13 and example/server#14?", "details": "Review PR #15 too."}, nil)
	if len(ambiguous) != 2 {
		t.Fatalf("guessed a repo for an ambiguous PR: %v", ambiguous)
	}
	card := Derive(map[string]any{"subject_ref": "card:release"}, func(ref string) string { return "/o/example/w/team/initiatives/" + ref })
	if len(card) != 1 || card[0].Kind != "card" {
		t.Fatalf("card link: %v", card)
	}
}

func TestNeedsReview(t *testing.T) {
	for _, tc := range []struct {
		kind, title, action string
		want                bool
	}{
		{"ask", "Should support read batch-job records?", "", false},
		{"ask", "Re-check: approve the screen-author gate on both purchase changes?", "", true},
		{"ask", "Should we proceed?", "Sign off on the TestFlight build", true},
		{"ask", "Would a screenshot help?", "Ask the team for a screenshot", false},
		{"ask", "Should we ship?", "Document the plan first", false},
		{"ask", "Review last week's costs", "Wait for a build", false},
		{"custom", "Review PR #3?", "", true},
		{"review", "Review the mockup", "", true},
		{"escalate", "Approve the build?", "", true},
		{" REVIEW ", "Review the mockup", "", true},
		{"review", "Review last week's costs", "", false},
		{"escalate", "Who owns this incident?", "", false},
		{"", "Check example/checkout#29", "", true},
		{"ask", "Review checkout#29?", "", false},
	} {
		t.Run(tc.kind+" "+tc.title, func(t *testing.T) {
			got := NeedsReview(map[string]any{"kind": tc.kind, "title": tc.title, "recommendation": map[string]any{"action": tc.action}})
			if got != tc.want {
				t.Fatalf("NeedsReview = %t, want %t", got, tc.want)
			}
		})
	}
}

// ANX_REVIEW_LINKS_REPLAY accepts one or more local inbox.list dumps separated
// by the host's path list separator. The output contains counts only.
func TestReviewLinksReplay(t *testing.T) {
	paths := os.Getenv("ANX_REVIEW_LINKS_REPLAY")
	if paths == "" {
		t.Skip("set ANX_REVIEW_LINKS_REPLAY to replay local inbox.list dumps")
	}
	for _, path := range filepath.SplitList(paths) {
		var evidence, nonempty, gains, recovered, needs, rejected int
		rows := loadAsks(t, path)
		for _, row := range rows {
			stored, _ := objectEntries(row["review_links"])
			old := Effective(row)
			links := Derive(row, nil)
			if entries, _ := objectEntries(row["evidence"]); len(entries) > 0 {
				evidence++
			}
			if len(links) > 0 {
				nonempty++
				if len(stored) == 0 {
					gains++
				}
				if len(old) == 0 {
					recovered++
				}
			}
			if !NeedsReview(row) || row["requester_kind"] == "human" || ValidWaiver(str(row["review_links_waived"])) {
				continue
			}
			needs++
			if len(links) == 0 && len(Derive(object(object(row["batch"])["context"]), nil)) == 0 {
				rejected++
			}
		}
		t.Logf("%s: rows=%d evidence=%d with_links=%d newly_stored=%d recovered_without_structured_links=%d needs_review=%d would_reject=%d", filepath.Base(path), len(rows), evidence, nonempty, gains, recovered, needs, rejected)
	}
}

func loadAsks(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("expected an items array in %s: %v", filepath.Base(path), err)
	}
	return rows
}
