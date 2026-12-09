package asklint

import (
	"slices"
	"testing"
	"time"

	"agent-nexus-core/internal/askpolicy"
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
