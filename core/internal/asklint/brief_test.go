package asklint

import (
	"slices"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/askpolicy"
)

func briefFinding(result Result, code string) (Finding, bool) {
	i := slices.IndexFunc(result.Findings, func(f Finding) bool { return f.Code == code })
	if i < 0 {
		return Finding{}, false
	}
	return result.Findings[i], true
}

func TestPlaceholderBriefBlocksByDefault(t *testing.T) {
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
	good := Ask{Title: "Merge the billing fix?", Situation: "Checkout fails for 3% of EU cards since Monday's release.",
		Impact: "About 40 orders a day fail; support is fielding complaints.", Recommendation: "Merge Git-on-my-level/multica#119",
		Why: "It reverts only the broken currency rounding and passed CI.", OptionCount: 2}
	for _, tc := range []struct {
		name   string
		modify func(*Ask)
		field  string
	}{
		{"no rationale phrase", func(a *Ask) { a.Why = "No rationale was supplied." }, "recommendation.why"},
		{"no default action phrase", func(a *Ask) { a.Situation = "Agent requested approval. No default action was specified." }, "situation"},
		{"no context provided", func(a *Ask) { a.Impact = "No context provided" }, "impact"},
		{"tbd field", func(a *Ask) { a.Impact = "TBD" }, "impact"},
		{"angle placeholder", func(a *Ask) { a.Situation = "<context>" }, "situation"},
		{"bare proceed", func(a *Ask) { a.Recommendation, a.Why, a.Situation = "Proceed with the request", "", "" }, "recommendation.action"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := good
			tc.modify(&a)
			result := Lint(askpolicy.Default(), a, Facts{}, Options{Now: now, ReviewLevel: askpolicy.Off})
			f, ok := briefFinding(result, "placeholder_brief")
			if !ok || f.Field != tc.field || f.Level != askpolicy.Enforce || !result.Blocked {
				t.Fatalf("want enforced placeholder_brief on %s, got blocked=%v %+v", tc.field, result.Blocked, result.Findings)
			}
			if code, message := result.BlockingMessage(); code != "ask_lint_failed" || !strings.Contains(message, "situation (what is happening") {
				t.Fatalf("blocking message lacks actionable guidance: %s %q", code, message)
			}
		})
	}
	t.Run("a written brief passes", func(t *testing.T) {
		result := Lint(askpolicy.Default(), good, Facts{}, Options{Now: now, ReviewLevel: askpolicy.Off})
		if _, ok := briefFinding(result, "placeholder_brief"); ok || result.Blocked {
			t.Fatalf("false positive: %+v", result.Findings)
		}
	})
	t.Run("proceed with a reason passes", func(t *testing.T) {
		a := good
		a.Recommendation = "Proceed"
		if _, ok := briefFinding(Lint(askpolicy.Default(), a, Facts{}, Options{Now: now}), "placeholder_brief"); ok {
			t.Fatal("a generic action with a reason and situation is not a placeholder")
		}
	})
	t.Run("waiver and lint off", func(t *testing.T) {
		a := good
		a.Why = "No rationale was supplied."
		a.Waivers = []Waiver{{Code: "placeholder_brief", Reason: "Imported from a legacy queue verbatim."}}
		if result := Lint(askpolicy.Default(), a, Facts{}, Options{Now: now}); result.Blocked {
			t.Fatalf("waiver ignored: %+v", result.Findings)
		}
		p := askpolicy.Default()
		p.Lint.Mode = askpolicy.Off
		a.Waivers = nil
		if result := Lint(p, a, Facts{}, Options{Now: now}); result.Blocked {
			t.Fatalf("lint off still blocked: %+v", result.Findings)
		}
		if result := Lint(askpolicy.Default(), a, Facts{}, Options{Now: now, Cap: askpolicy.Warn}); result.Blocked {
			t.Fatal("ANX_ASK_LINT=warn must cap the brief rules")
		}
	})
}

func TestApprovalBriefNeedsSituationAndImpact(t *testing.T) {
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
	a := Ask{Title: "Approve the merge?", Recommendation: "Merge Git-on-my-level/multica#119", Why: "CI passed.", OptionCount: 2, Approval: true}
	result := Lint(askpolicy.Default(), a, Facts{}, Options{Now: now})
	f, ok := briefFinding(result, "approval_brief_incomplete")
	if !ok || !result.Blocked || !strings.Contains(f.Message, "situation and impact") {
		t.Fatalf("want approval_brief_incomplete naming both fields, got %+v", result.Findings)
	}
	a.Situation, a.Impact = "The fix reverts broken currency rounding.", "About 40 EU orders a day fail until it ships."
	if result = Lint(askpolicy.Default(), a, Facts{}, Options{Now: now}); result.Blocked {
		t.Fatalf("a briefed approval must pass: %+v", result.Findings)
	}
	a.Approval, a.Impact = false, ""
	if _, ok := briefFinding(Lint(askpolicy.Default(), a, Facts{}, Options{Now: now}), "approval_brief_incomplete"); ok {
		t.Fatal("only approval asks require impact through this rule")
	}
	exempt := Lint(askpolicy.Default(), Ask{Approval: true, Why: "No rationale was supplied."}, Facts{}, Options{Now: now, Exempt: true})
	if exempt.Blocked {
		t.Fatal("human and system requesters are exempt")
	}
}

func TestPlaceholderBriefSparesRealSituations(t *testing.T) {
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
	a := Ask{Title: "Refund the customer?", Situation: "The customer reported a double charge; no details were provided about the card, and no summary is available from the processor yet.",
		Impact: "One customer is out $40 until we refund.", Recommendation: "Refund the $40 charge", Why: "The duplicate is visible in the ledger.", OptionCount: 2}
	if _, ok := briefFinding(Lint(askpolicy.Default(), a, Facts{}, Options{Now: now}), "placeholder_brief"); ok {
		t.Fatal("a real situation that mentions missing details was flagged as filler")
	}
}
