package server

import "testing"

func TestBriefReaderDecisionsProjectFiledLint(t *testing.T) {
	t.Setenv("ANX_ASK_LINT", "")
	t.Setenv("ANX_ASK_REVIEW_LINKS", "")
	f := newAskPolicyFixture(t)
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 0, "rules": policyTestRules("warn")}, 200)

	const (
		singleTitle    = "Choose a rollout window?"
		memberTitle    = "Choose who handles alerts?"
		cleanTitle     = "Choose the recovery plan?"
		explainedTitle = "Choose a new support rotation?"
		singleWhy      = "The original rollout window has closed."
		memberWhy      = "The alerts now go to a different team."
		explainedWhy   = "The support team added a weekend shift."
		waiverReason   = "The incident timeline is still uncertain."
	)
	waivers := []map[string]string{{"code": "missing_by", "reason": waiverReason}}
	file := func(title string, fields map[string]any) {
		t.Helper()
		f.request(t, f.agent, "POST", "/events", map[string]any{"event": f.ask(f.agent, title, fields)}, 201)
	}
	file(singleTitle, map[string]any{"topic": "rollout", "again": true, "why_different": singleWhy, "lint_waivers": waivers})
	file(explainedTitle, map[string]any{"topic": "support", "by": "2d", "again": true, "why_different": explainedWhy})

	batch := f.request(t, f.agent, "POST", "/asks/batch", map[string]any{"asks": []any{
		f.ask(f.agent, memberTitle, map[string]any{"topic": "alerts", "again": true, "why_different": memberWhy, "lint_waivers": waivers}),
		f.ask(f.agent, cleanTitle, map[string]any{"topic": "recovery", "by": "2d", "lint_waivers": waivers}),
	}}, 201)
	memberID := anyString(batch["events"].([]any)[0].(map[string]any)["id"])
	// Existing decisions keep the policy version and mode from filing.
	f.request(t, f.human, "PUT", "/ask-policy", map[string]any{"base_version": 1, "rules": policyTestRules("enforce")}, 200)

	assertDecision := func(t *testing.T, decision map[string]any) {
		t.Helper()
		title := anyString(decision["title"])
		why, hasWhy := decision["why_different"]
		lint, hasLint := decision["lint"]
		gotWaivers, hasWaivers := decision["lint_waivers"]
		switch title {
		case singleTitle, memberTitle:
			wantWhy := map[string]string{singleTitle: singleWhy, memberTitle: memberWhy}[title]
			if why != wantWhy {
				t.Fatalf("%q why_different = %v, want %q", title, why, wantWhy)
			}
			storedLint, ok := lint.(map[string]any)
			if !ok || len(storedLint) != 3 || storedLint["mode"] != "warn" || storedLint["policy_version"] != float64(1) {
				t.Fatalf("%q lint = %v", title, lint)
			}
			findings, _ := storedLint["findings"].([]any)
			if len(findings) != 1 || findings[0].(map[string]any)["code"] != "missing_by" || findings[0].(map[string]any)["waived"] != true {
				t.Fatalf("%q findings = %v", title, findings)
			}
			waiverList, _ := gotWaivers.([]any)
			if len(waiverList) != 1 || waiverList[0].(map[string]any)["code"] != "missing_by" || waiverList[0].(map[string]any)["reason"] != waiverReason {
				t.Fatalf("%q lint_waivers = %v", title, gotWaivers)
			}
		case explainedTitle:
			if why != explainedWhy || hasLint || hasWaivers {
				t.Fatalf("explanation without findings = %v", decision)
			}
		case cleanTitle:
			if hasWhy || hasLint || hasWaivers {
				t.Fatalf("ask without findings or explanation = %v", decision)
			}
		default:
			t.Fatalf("unexpected decision %q", title)
		}
	}
	assertBatch := func(t *testing.T, decision map[string]any) {
		t.Helper()
		members, _ := nestedPolicyMap(decision, "batch")["members"].([]any)
		if len(members) != 2 {
			t.Fatalf("batch members = %v", members)
		}
		for i, title := range []string{memberTitle, cleanTitle} {
			member := members[i].(map[string]any)
			if member["title"] != title {
				t.Fatalf("batch member %d = %v, want %q", i, member, title)
			}
			assertDecision(t, member)
		}
	}
	for _, path := range []string{"/brief", "/brief/decisions"} {
		t.Run(path, func(t *testing.T) {
			res := f.request(t, f.human, "GET", path, nil, 200)
			seen := map[string]bool{}
			for _, raw := range res["decisions"].([]any) {
				decision := raw.(map[string]any)
				assertDecision(t, decision)
				if decision["batch"] != nil {
					assertBatch(t, decision)
					seen["batch"] = true
				} else {
					seen[anyString(decision["title"])] = true
				}
			}
			if len(res["decisions"].([]any)) != 3 || !seen["batch"] || !seen[singleTitle] || !seen[explainedTitle] {
				t.Fatalf("unexpected decision set: %v", seen)
			}
		})
	}
	res := f.request(t, f.human, "GET", "/brief/decisions/"+memberID, nil, 200)
	assertBatch(t, nestedPolicyMap(res, "decision"))
}
