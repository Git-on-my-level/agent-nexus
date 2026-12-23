package asklint

import (
	"slices"
	"testing"
	"time"

	"agent-nexus-core/internal/askpolicy"
	"agent-nexus-reviewlinks"
)

var qualityNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func qualityFindings(result Result) []Finding {
	var out []Finding
	for _, f := range result.Findings {
		if slices.Contains(askpolicy.QualityCodes, f.Code) {
			out = append(out, f)
		}
	}
	return out
}

func vagueAsk() Ask {
	return Ask{Title: "See the PR", ReaderText: "See the PR. Approve the two payments.", Recommendation: "Decide what you approve", Subject: "card:budget"}
}

func TestQualityWellFormedAskPasses(t *testing.T) {
	rules := askpolicy.Default()
	rules.Lint.Quality = askpolicy.Enforce
	rules.Ask.Provenance = "require"
	ask := Ask{
		Title:          "Approve the March vendor payment?",
		ReaderText:     "The March invoice is $1,200 and is due 2026-03-15.",
		Recommendation: "Pay the March invoice",
		Topic:          "spend",
		Subject:        "card:budget",
		CheckedSources: 1,
	}
	if got := qualityFindings(Lint(rules, ask, Facts{}, Options{Now: qualityNow})); len(got) != 0 {
		t.Fatalf("well-formed ask flagged %+v", got)
	}
}

func TestQualityDefaultWarnsWithoutBlocking(t *testing.T) {
	rules := askpolicy.Default()
	result := Lint(rules, vagueAsk(), Facts{}, Options{Now: qualityNow})
	got := qualityFindings(result)
	if result.Blocked || len(got) != 3 {
		t.Fatalf("blocked=%v findings=%+v", result.Blocked, got)
	}
	for _, f := range got {
		if f.Level != askpolicy.Warn {
			t.Fatalf("%s level %s, want warn", f.Code, f.Level)
		}
	}
	// Decoded workspace policies set lint.mode off; quality still warns.
	decoded, err := askpolicy.Decode([]byte(`{"schema":1,"ask":{"review_link":{"required_for":"none"}},"lint":{"mode":"off"},"rulings":{"auto_resolve":"off","max_active_matchers":10}}`))
	if err != nil {
		t.Fatal(err)
	}
	result = Lint(decoded, vagueAsk(), Facts{}, Options{Version: 1, Now: qualityNow})
	if result.Blocked || len(qualityFindings(result)) != 3 {
		t.Fatalf("decoded policy: %+v", result)
	}
}

func TestQualityEnforceOptInBlocksAndOffSkips(t *testing.T) {
	rules := askpolicy.Default()
	rules.Lint.Quality = askpolicy.Enforce
	rules.Ask.Provenance = "require"
	result := Lint(rules, vagueAsk(), Facts{}, Options{Now: qualityNow})
	if !result.Blocked || len(qualityFindings(result)) != 4 {
		t.Fatalf("enforce: %+v", result)
	}
	if code, _ := result.BlockingMessage(); code != "ask_lint_failed" {
		t.Fatalf("code %s", code)
	}
	if capped := Lint(rules, vagueAsk(), Facts{}, Options{Now: qualityNow, Cap: askpolicy.Warn}); capped.Blocked {
		t.Fatal("ANX_ASK_LINT cap must still win")
	}
	rules.Lint.Rules = map[string]askpolicy.Level{"vague_plural": askpolicy.Off}
	if got := qualityFindings(Lint(rules, vagueAsk(), Facts{}, Options{Now: qualityNow})); slices.ContainsFunc(got, func(f Finding) bool { return f.Code == "vague_plural" }) {
		t.Fatal("per-rule override must win")
	}
	rules.Lint.Rules = nil
	rules.Lint.Quality = askpolicy.Off
	if result := Lint(rules, vagueAsk(), Facts{}, Options{Now: qualityNow}); result.Blocked || len(qualityFindings(result)) != 0 {
		t.Fatalf("off: %+v", result)
	}
}

func TestQualityEscapeHatches(t *testing.T) {
	rules := askpolicy.Default()
	rules.Ask.Provenance = "require"
	a := vagueAsk()
	a.MissingContext = "The payment export is private to finance."
	a.ReviewWaived = true
	a.Recommendation = "Pay both invoices"
	if got := qualityFindings(Lint(rules, a, Facts{}, Options{Now: qualityNow})); len(got) != 0 {
		t.Fatalf("missing_context and waiver should satisfy quality: %+v", got)
	}
	named := Ask{ReaderText: "Approve the two payments: INV-101 and INV-102.", Recommendation: "Pay both"}
	if got := qualityFindings(Lint(rules, named, Facts{}, Options{Now: qualityNow})); len(got) != 0 {
		t.Fatalf("named items flagged: %+v", got)
	}
	if gap, _ := vaguePluralGap("one payment"); gap != 0 {
		t.Fatal("singular is not vague")
	}
}

func TestVaguePluralGapCountsNamedItems(t *testing.T) {
	if needed, have := vaguePluralGap("Approve the two payments: INV-101 for $50."); needed != 2 || have != 1 {
		t.Fatalf("single payment with id and amount must not count as two: needed=%d have=%d", needed, have)
	}
	if needed, have := vaguePluralGap("Approve the two payments: INV-101 ($50) and INV-102 ($75)."); needed != 2 || have != 2 {
		t.Fatalf("two named ids: needed=%d have=%d", needed, have)
	}
	if needed, have := vaguePluralGap("Approve the two payments due 2026-03-15 and 2026-03-16."); needed != 2 || have != 2 {
		t.Fatalf("dates: needed=%d have=%d", needed, have)
	}
	if needed, have := vaguePluralGap("Approve the two payments: INV-101 and INV-102. Five failures remain."); needed != 5 || have != 2 {
		t.Fatalf("later count: needed=%d have=%d", needed, have)
	}
	if needed, have := vaguePluralGap("Approve the two payments: INV-101."); needed != 2 || have != 1 {
		t.Fatalf("one named item: needed=%d have=%d", needed, have)
	}
	rules := askpolicy.Default()
	rules.Lint.Quality = askpolicy.Enforce
	ambiguous := Ask{ReaderText: "Approve the two payments: INV-101 for $50.", Recommendation: "Pay both"}
	if got := qualityFindings(Lint(rules, ambiguous, Facts{}, Options{Now: qualityNow})); len(got) == 0 {
		t.Fatalf("single payment with id+amount must still trigger vague_plural")
	}
	named := Ask{ReaderText: "Approve the two payments: INV-101 ($50) and INV-102 ($75).", Recommendation: "Pay both"}
	if got := qualityFindings(Lint(rules, named, Facts{}, Options{Now: qualityNow})); len(got) != 0 {
		t.Fatalf("two named payments blocked: %+v", got)
	}
}

// Naming a source the reader must look up needs a link or a checked source.
func TestNamedSourceNeedsALinkOrCheckedSource(t *testing.T) {
	flagged := func(a Ask) bool {
		return slices.ContainsFunc(qualityFindings(Lint(askpolicy.Default(), a, Facts{}, Options{Now: qualityNow})), func(f Finding) bool { return f.Code == "named_source_without_link" })
	}
	for _, text := range []string{"Issue #610 is still open.", "Ticket OPS-42 blocks release.", "It failed in workflow run 1234567.", "GHSA-abcd-1234-wxyz affects us.", "CVE-2026-12345 affects us.", "Tracked in owner/repo#12."} {
		a := Ask{ReaderText: text}
		if !flagged(a) {
			t.Errorf("%q must be flagged", text)
		}
		a.CheckedSources = 1
		if flagged(a) {
			t.Errorf("%q has a checked source", text)
		}
		a.CheckedSources, a.Links = 0, []reviewlinks.Link{{Label: "Source", URL: "https://example.com/1"}}
		if flagged(a) {
			t.Errorf("%q has a link", text)
		}
	}
	for _, text := range []string{"The issue is a slow query.", "We hash with SHA-256 and UTF-8.", "The build runs 3 times a day.", "PR #12 is ready."} {
		if flagged(Ask{ReaderText: text}) {
			t.Errorf("%q must not be flagged as a named source", text)
		}
	}
}

func TestMultipleDecisionsBehindTwoOptions(t *testing.T) {
	find := func(rules askpolicy.Rules, a Ask) (Result, bool) {
		result := Lint(rules, a, Facts{}, Options{Now: qualityNow})
		return result, slices.ContainsFunc(result.Findings, func(f Finding) bool { return f.Code == "multiple_decisions" })
	}
	crammed := []Ask{
		{Title: "Ship the fix? Rotate the signing key?"},
		{Title: "Approve (1) the refund and (2) the new vendor"},
		{Title: "Which private mitigations may proceed for ISSUE-1234?"},
		{Title: "Which subset of the fixes ships?"},
		{Title: "Approve the plan?", Recommendation: "Approve: 1. the refund 2. the new vendor 3. the hire"},
	}
	strict := askpolicy.Default()
	strict.Lint.Quality = askpolicy.Enforce
	for _, a := range crammed {
		a.OptionCount = 2
		if result, found := find(askpolicy.Default(), a); !found || result.Blocked {
			t.Errorf("default must warn without blocking %+v: %+v", a, result)
		}
		if result, found := find(strict, a); !found || !result.Blocked {
			t.Errorf("strict must block %+v: %+v", a, result)
		}
		a.OptionCount = 4
		if _, found := find(strict, a); found {
			t.Errorf("four options can express the choice: %+v", a)
		}
	}
	for _, a := range []Ask{
		{Title: "Roll back v1.2.3?", Recommendation: "1. Drain the queue 2. restart the worker"},
		{Title: "Which of the two fixes ships first?", Recommendation: "Ship the cache fix"},
		{Title: "Pay the March invoices?", Situation: "1. INV-101 is $50. 2. INV-102 is $75.", ReaderText: "1. INV-101 is $50. 2. INV-102 is $75.", Recommendation: "Approve both invoices"},
	} {
		a.OptionCount = 2
		if _, found := find(strict, a); found {
			t.Errorf("one decision flagged: %+v", a)
		}
	}
}

// A missing recommendation warns by default and never blocks unless the
// workspace enforces lint.
func TestMissingRecommendationWarnsByDefault(t *testing.T) {
	rules := askpolicy.Default()
	a := Ask{Title: "Ship it?", Situation: "The build is green.", OptionCount: 2, Recommendation: " "}
	result := Lint(rules, a, Facts{}, Options{Now: qualityNow})
	if result.Blocked || len(result.Findings) != 1 || result.Findings[0].Code != "missing_recommendation" || result.Findings[0].Level != askpolicy.Warn {
		t.Fatalf("default: %+v", result)
	}
	rules.Lint.Mode = askpolicy.Enforce
	if result = Lint(rules, a, Facts{}, Options{Now: qualityNow}); !result.Blocked {
		t.Fatalf("strict: %+v", result)
	}
}
