package asklint

import (
	"slices"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/askpolicy"
)

func TestAskKeyNoNum(t *testing.T) {
	for _, tc := range []struct{ title, want string }{
		{"Investigate delayed release BasedHardware/omi#25319", "investigate delayed release #"},
		{"Investigate delayed release BasedHardware/omi#25320", "investigate delayed release #"},
		{"Cancel 6 stuck work items the flow owner could not move after two tries", "cancel # stuck work items the flow owner could not move after two tries"},
		{"Re-check: Cancel 15 stuck work items …", "cancel # stuck work items"},
		{"Reminder: Verify PR #55 and SCA-123 at 9b106f3a", "verify # and # at #"},
		{"Update: verify PR 14 against 7015f128", "verify # against #"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			if got := AskKeyNoNum(tc.title); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestRuleCatalog(t *testing.T) {
	now := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	p, _ := askpolicy.Preset("team", now)
	p.Ask.Require = append(p.Ask.Require, "situation", "options")
	p.Lint.Mode = askpolicy.Enforce
	p.Ask.Provenance = "require"
	p.Ask.MaxTitleChars = 4
	p.Ask.MaxWords = 2
	p.Ask.MaxAlternatives = 1
	tests := []struct {
		code   string
		modify func(*Ask, *Facts)
	}{
		{"missing_situation", func(a *Ask, _ *Facts) { a.Situation = "" }},
		{"missing_options", func(a *Ask, _ *Facts) { a.OptionCount = 1 }},
		{"missing_topic", func(a *Ask, _ *Facts) { a.Topic = "" }},
		{"missing_by", func(a *Ask, _ *Facts) { a.ExplicitBy = false }},
		{"by_too_far", func(a *Ask, _ *Facts) { a.By = now.Add(15 * 24 * time.Hour) }},
		{"missing_default", func(a *Ask, _ *Facts) { a.Default = "" }},
		{"missing_recommendation", func(a *Ask, _ *Facts) { a.Recommendation = "" }},
		{"review_link_required", func(a *Ask, _ *Facts) { a.ReviewRequired = true }},
		{"title_too_long", func(a *Ask, _ *Facts) { a.Title = "abcde" }},
		{"too_long", func(a *Ask, _ *Facts) { a.ReaderText = "one two three" }},
		{"pointer_only", func(a *Ask, _ *Facts) { a.ReaderText = "See the PDF" }},
		{"named_pr_without_link", func(a *Ask, _ *Facts) { a.Details = "Details for PR #42 and PR #42." }},
		{"too_many_alternatives", func(a *Ask, _ *Facts) { a.Alternatives = 2 }},
		{"possible_duplicate", func(_ *Ask, f *Facts) { f.HiddenDuplicate = true }},
		{"duplicate_other_requester", func(_ *Ask, f *Facts) { f.HiddenOther = true }},
		{"recently_skipped", func(_ *Ask, f *Facts) { f.RecentlySkipped = true }},
		{"already_ruled", func(_ *Ask, f *Facts) {
			f.Rulings = []Ruling{{Ref: "ruling:R-20261201-01", Title: "Scope of approval"}}
		}},
		{"batchable", func(_ *Ask, f *Facts) { f.BatchRefs = []string{"event:a", "event:b"} }},
		{"external_without_link", func(a *Ask, _ *Facts) { a.ReaderText = "See the PR before you answer." }},
		{"circular_recommendation", func(a *Ask, _ *Facts) { a.Recommendation = "Decide what you approve" }},
		{"vague_plural", func(a *Ask, _ *Facts) { a.ReaderText = "Approve the two payments." }},
		{"unchecked_sources", func(a *Ask, _ *Facts) { a.Subject = "card:budget" }},
		{"named_source_without_link", func(a *Ask, _ *Facts) { a.Details = "Tracked in issue #610." }},
		{"multiple_decisions", func(a *Ask, _ *Facts) { a.Title = "Ship it? Rotate the key?" }},
		{"placeholder_brief", func(a *Ask, _ *Facts) { a.Why = "No rationale was supplied." }},
		{"approval_brief_incomplete", func(a *Ask, _ *Facts) { a.Approval = true }},
	}
	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			a := Ask{Title: "Test", Situation: "Choose release timing.", OptionCount: 2, ReaderText: "Make choice", Topic: "workflow", Default: "Allow", Recommendation: "Allow", By: now.Add(time.Hour), ExplicitBy: true}
			f := Facts{}
			tc.modify(&a, &f)
			result := Lint(p, a, f, Options{Now: now, ReviewLevel: askpolicy.Enforce})
			i := slices.IndexFunc(result.Findings, func(f Finding) bool { return f.Code == tc.code })
			if i < 0 {
				t.Fatalf("missing %s in %+v", tc.code, result.Findings)
			}
			if strings.Contains(tc.code, "duplicate") && result.Findings[i].Fix["refs"] != nil {
				if len(result.Findings[i].Fix["refs"].([]string)) != 0 {
					t.Fatal("hidden identity exposed")
				}
			}
		})
	}
	if len(tests) != len(askpolicy.Codes) {
		t.Fatal("add a case for every rule")
	}
}

func TestLevelsWaiversAndSkipSignal(t *testing.T) {
	now := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name                string
		mode, cap           askpolicy.Level
		date                string
		waiver, deny, again bool
		blocked             bool
	}{
		{name: "off", mode: askpolicy.Off},
		{name: "warn", mode: askpolicy.Warn},
		{name: "enforce", mode: askpolicy.Enforce, blocked: true},
		{name: "future date", mode: askpolicy.Enforce, date: "2026-12-22"},
		{name: "date reached", mode: askpolicy.Enforce, date: "2026-12-01", blocked: true},
		{name: "env cap", mode: askpolicy.Enforce, cap: askpolicy.Warn},
		{name: "waived", mode: askpolicy.Enforce, waiver: true},
		{name: "no waiver", mode: askpolicy.Enforce, waiver: true, deny: true, blocked: true},
		{name: "changed facts", mode: askpolicy.Enforce, again: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := askpolicy.Default()
			p.Lint.Mode, p.Lint.EnforceAfter = tc.mode, tc.date
			p.Lint.Rules = map[string]askpolicy.Level{"recently_skipped": askpolicy.Enforce}
			if tc.deny {
				p.Lint.Waivable = map[string]bool{"possible_duplicate": false}
			}
			a := Ask{Situation: "The queue is delayed.", Recommendation: "Drain the queue", OptionCount: 2}
			if tc.waiver {
				a.Waivers = []Waiver{{Code: "possible_duplicate", Reason: "Different workspace evidence."}}
			}
			if tc.again {
				a.Again = true
				a.WhyDifferent = "This is a different deployment with evidence."
			}
			result := Lint(p, a, Facts{RecentlySkipped: true, HiddenDuplicate: true}, Options{Now: now, Cap: tc.cap, ReviewLevel: askpolicy.Off})
			if result.Blocked != tc.blocked {
				t.Fatalf("blocked=%v, want %v: %+v", result.Blocked, tc.blocked, result)
			}
			for _, f := range result.Findings {
				if f.Code == "recently_skipped" && (f.Severity != "info" || f.Level == askpolicy.Enforce || f.Waived) {
					t.Fatalf("skip severity was overridden: %+v", f)
				}
			}
		})
	}
}
