package validate

import (
	"agent-nexus-askrules/asklint"
	"agent-nexus-safehttp"
)

func Brief(title, body, situation, impact, action, why string, approval bool, options int) []asklint.Finding {
	return asklint.Structured(asklint.Ask{Title: title, Body: body, Situation: situation, Impact: impact, Recommendation: action, Why: why, Approval: approval, OptionCount: options})
}

// Syntax and non-private address check only. Desk never dials a stored URL.
func Webhook(raw string) bool { return raw == "" || safehttp.ValidateWebhookURL(raw, nil) == nil }
