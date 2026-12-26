package validate

import (
	"strings"

	"agent-nexus-askrules/asklint"
	"agent-nexus-askrules/askpolicy"
	"agent-nexus-safehttp"
)

func Brief(title, body, situation, impact, action, why string, approval bool) bool {
	if strings.TrimSpace(title) == "" {
		return false
	}
	rules := askpolicy.Default()
	res := asklint.Lint(rules, asklint.Ask{
		Title:          title,
		Body:           body,
		Situation:      situation,
		Impact:         impact,
		Recommendation: action,
		Why:            why,
		Approval:       approval,
	}, asklint.Facts{}, asklint.Options{Cap: askpolicy.Enforce})
	for _, f := range res.Findings {
		if f.Code == "placeholder_brief" || f.Code == "approval_brief_incomplete" {
			return false
		}
	}
	return true
}

// Syntax and non-private address check only. Desk never dials a stored URL.
func Webhook(raw string) bool {
	if raw == "" {
		return true
	}
	return safehttp.ValidateWebhookURL(raw, nil) == nil
}
