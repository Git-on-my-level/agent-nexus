package asklint

import (
	"slices"
	"strings"
	"testing"
	"time"

	"agent-nexus-askrules/askpolicy"
)

func findingCodes(fs []Finding) []string {
	var codes []string
	for _, f := range fs {
		codes = append(codes, f.Code)
	}
	return codes
}

func FuzzLintStructured(f *testing.F) {
	f.Add("", "", "", "", uint8(0), int64(0))
	f.Add("Deploy 🚀?", "**Which region?**\n(A) East (B) West (C) Both", "East", "[build](https://example.org) PR #42", uint8(3), int64(86400))
	f.Add("ASK team — ship?", "Options: ship or wait", "TBD", "\xff\x00", uint8(0), int64(-1))
	for i := -1; i <= 1; i++ {
		f.Add(strings.Repeat("界", 150+i), strings.Repeat("界", 450+i), strings.Repeat("界", 160+i), "# Notes", uint8(6+i), int64(14*86400+i))
	}
	now := time.Unix(1700000000, 0).UTC()
	rules, _ := askpolicy.Preset("team", now)
	f.Fuzz(func(t *testing.T, title, summary, recommendation, details string, options uint8, seconds int64) {
		a := Ask{Title: title, Situation: summary, Body: details, ReaderText: summary, Details: details, Recommendation: recommendation, OptionCount: int(options), By: time.Unix(now.Unix()+seconds, 0).UTC(), ExplicitBy: seconds != 0}
		// Structured is policy independent. Exercise deadline and detail checks via Lint too.
		run := func() []string {
			return append(findingCodes(Structured(a)), findingCodes(Lint(rules, a, Facts{}, Options{Now: now}).Findings)...)
		}
		if x, y := run(), run(); !slices.Equal(x, y) {
			t.Fatalf("unstable codes: %v vs %v", x, y)
		}
	})
}

func TestLintRealWorldAskCorpus(t *testing.T) {
	wall := strings.Repeat("Two regions still have pending migrations. ", 12) + "(A) Deploy now (B) Hold (C) Canary"
	for _, tc := range []struct {
		name string
		a    Ask
		want string
	}{
		{"inline wall", Ask{Title: "Release window?", Situation: wall}, "situation_wall_of_text inline_options_in_prose"},
		{"multiple questions", Ask{Title: "Ship today?", Body: "Which region first? Who monitors rollback?"}, ""},
		{"recommended", Ask{Title: "Ship today?", Situation: "Options: canary or hold", OptionCount: 2, Recommendation: "Canary"}, ""},
		{"missing", Ask{Approval: true}, "missing_title approval_brief_incomplete"},
		{"at limits", Ask{Title: strings.Repeat("界", 150), Situation: strings.Repeat("a", 450), Recommendation: strings.Repeat("b", 160), OptionCount: 6}, ""},
		{"over limits", Ask{Title: strings.Repeat("界", 151), Situation: strings.Repeat("a", 451), Recommendation: strings.Repeat("b", 161), OptionCount: 7}, "title_too_long situation_wall_of_text recommendation_too_long too_many_options"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := findingCodes(Structured(tc.a)); !slices.Equal(got, strings.Fields(tc.want)) {
				t.Fatalf("got %v, want %s", got, tc.want)
			}
		})
	}
	now := time.Unix(1700000000, 0).UTC()
	rules, _ := askpolicy.Preset("team", now)
	rules.Lint.Mode = askpolicy.Enforce
	a := Ask{Title: "Ship?", Impact: "TBD"}
	strict := Lint(rules, a, Facts{}, Options{Now: now})
	lenient := Lint(rules, a, Facts{}, Options{Now: now, Cap: askpolicy.Warn})
	if !strict.Blocked || lenient.Blocked || !slices.Contains(findingCodes(strict.Findings), "placeholder_brief") || !slices.Equal(findingCodes(strict.Findings), findingCodes(lenient.Findings)) {
		t.Fatalf("strict %+v, lenient %+v", strict, lenient)
	}
}
