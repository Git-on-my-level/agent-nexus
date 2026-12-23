package primitives

import (
	"context"
	"testing"
	"time"

	"agent-nexus-core/internal/asklint"
)

func TestBaselinePresentationLintAndOptOut(t *testing.T) {
	now := time.Now()
	policy := defaultAskPolicy()
	p := map[string]any{"kind": "ask", "title": "Release today?"}
	lint := func() asklint.Result {
		t.Helper()
		a, err := readAskLintPayload(p, now)
		if err != nil {
			t.Fatal(err)
		}
		return applyLintPolicy(context.Background(), policy, a, p, "requester", asklint.Facts{}, now)
	}
	t.Setenv("ANX_ASK_LINT", "")
	result := lint()
	if len(result.Findings) != 3 || result.Findings[0].Code != "missing_situation" || result.Findings[1].Code != "missing_options" || result.Findings[2].Code != "missing_recommendation" {
		t.Fatal(result)
	}
	t.Setenv("ANX_ASK_LINT", "off")
	if len(lint().Findings) != 0 {
		t.Fatal("explicit opt-out ignored")
	}
	t.Setenv("ANX_ASK_LINT", "")
	p["situation"] = "Review is complete and the deployment window closes today."
	p["response_proposals"] = []string{"Release today", "Wait until Monday"}
	p["recommendation"] = map[string]any{"action": "Release today", "why": "The window closes today."}
	if findings := lint().Findings; len(findings) != 0 {
		t.Fatal(findings)
	}
}
