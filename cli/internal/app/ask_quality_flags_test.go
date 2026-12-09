package app

import (
	"strings"
	"testing"
)

func TestAskProvenanceFlags(t *testing.T) {
	dir := t.TempDir()
	args := []string{
		"--json", "ask", "Roll back the search index?",
		"--subject-ref", "card:search", "--thread-id", "thr1",
		"--situation", "Search latency rose from 200ms to 900ms on 2026-12-08 after the index change.",
		"--impact", "Shoppers wait almost a second for results.",
		"--recommend", "Roll back the index change.", "--why", "It caused the latency jump.",
		"--alt", "Keep the new index.", "--dry-run",
		"--checked-source", "card:search=latency graph", "--checked-source", "doc:index-plan",
		"--missing-context", "The vendor dashboard is private.", "--category", "human_decision",
	}
	raw := runCLIForTest(t, dir, nil, nil, args)
	assertEnvelopeOK(t, raw)
	for _, want := range []string{`"checked_sources"`, `"ref":"card:search"`, `"note":"latency graph"`, `"ref":"doc:index-plan"`,
		`"missing_context":"The vendor dashboard is private."`, `"category":"human_decision"`} {
		if !strings.Contains(strings.ReplaceAll(raw, " ", ""), strings.ReplaceAll(want, " ", "")) {
			t.Fatalf("dry run missing %s: %s", want, raw)
		}
	}
	bad := append(append([]string{}, args[:len(args)-2]...), "--category", "urgent")
	if out := runCLIForTestJSONError(t, dir, nil, bad); !strings.Contains(out, "category must be human_decision or ops_hygiene") {
		t.Fatalf("invalid category accepted: %s", out)
	}
}

func TestAskProvenanceViolations(t *testing.T) {
	p := goodAskPresentation()
	p.CheckedSources = []map[string]any{{"ref": " "}, {"ref": "card:a", "note": strings.Repeat("n", 201)}}
	p.MissingContext = strings.Repeat("m", 501)
	got := strings.Join(p.boundViolations(), "\n")
	for _, want := range []string{"checked_sources[0].ref", "checked_sources[1].note", "missing_context is 501"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %s", want, got)
		}
	}
}
