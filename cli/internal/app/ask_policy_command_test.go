package app

import (
	"strings"
	"testing"
	"time"
)

func TestAskPolicyCommandsAndPreset(t *testing.T) {
	for _, args := range [][]string{
		{"policy", "show"},
		{"policy", "init", "--preset", "solo-founder"},
		{"policy", "edit", "--from-file", "policy.json"},
		{"policy", "propose", "--patch", "policy.json", "--why", "Reason", "--quote", "Words", "--evidence", "event:ask"},
		{"policy", "confirm", "2", "--decision", "event:ask"},
		{"policy", "reject", "2"},
		{"policy", "history", "--limit", "10"},
		{"ask", "lint", "--from-file", "ask.md"},
		{"rulings", "test", "R-20261201-01", "--ask-file", "ask.md"},
		{"rulings", "confirm", "R-20261201-01", "--mode", "shadow"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if _, err := preflightConfigIndependentUsage(args); err != nil {
				t.Fatal(err)
			}
			if _, ok := helpTopicText(strings.Join(args[:2], " ")); !ok {
				t.Fatal("missing runtime help")
			}
		})
	}
	for _, args := range [][]string{{"policy", "propose", "--patch", "policy.json"}, {"policy", "confirm", "bad"}, {"ask", "lint"}, {"rulings", "test", "not-a-ruling"}} {
		if _, err := preflightConfigIndependentUsage(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	p := askPolicyPreset("solo-founder", time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC))
	lint := asMap(p["lint"])
	if lint["mode"] != "warn" || lint["enforce_after"] != "2026-12-23" || asMap(p["rulings"])["auto_resolve"] != "off" {
		t.Fatalf("preset: %v", p)
	}
}

func TestAskLintFieldsAndMatcherFlags(t *testing.T) {
	payload := map[string]any{}
	err := askPolicyFields(payload, true, "The release is now on another branch.", []string{"possible_duplicate=A different release."}, []string{"repo=owner/repo"}, humanAttentionFileFrontmatter{})
	if err != nil || payload["why_different"] == nil || payload["facets"] == nil || payload["lint_waivers"] == nil {
		t.Fatalf("flags=%v, %v", payload, err)
	}
	if askPolicyFields(payload, false, "The release is now on another branch.", nil, nil, humanAttentionFileFrontmatter{}) == nil {
		t.Fatal("reason accepted without again")
	}
	args := []string{"propose", "--id-date", "2026-12-01", "--scope", "workspace", "--topic", "workflow-edit", "--body-file", "ruling.md", "--quote", "Use this workflow.", "--match", "repo~owner/*", "--regex", "publish", "--effect", "surface"}
	parsed, err := parseRulingsArgs(args)
	if err != nil {
		t.Fatal(err)
	}
	matcher, err := parsed.proposal.matcher.request()
	if err != nil || matcher["regex"] != "publish" || matcher["mode"] != "shadow" {
		t.Fatalf("matcher=%v err=%v", matcher, err)
	}
	warnings := askPolicyWarnings(map[string]any{"ask_lint": map[string]any{"findings": []any{map[string]any{"code": "recently_skipped", "message": "A human skipped it."}}}})
	if len(warnings) != 1 || warnings[0].Code != "ask_lint_recently_skipped" {
		t.Fatalf("warnings=%+v", warnings)
	}
}
