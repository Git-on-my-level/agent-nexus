package asklint

import (
	"regexp"
	"strings"
)

// CEO-brief rules. An ask is a report to someone who has not been following
// the work: it must ramp the reader up before it asks. These rules catch the
// two ways a brief goes missing: boilerplate standing in for it, and an
// approval that names the action but not the situation and stakes. Their base
// level is enforce (askpolicy.BriefCodes).
var (
	// placeholderPhrase matches generated filler that admits the brief is
	// missing ("No rationale was supplied."). The nouns are the brief's own
	// parts, so a real situation that reports missing customer details or an
	// unavailable summary is not mistaken for filler.
	placeholderPhrase = regexp.MustCompile(`(?i)\bno (?:rationale|reasoning|justification|context|default action|recommendation)\s+(?:was |has been )?(?:supplied|provided|given|specified)\b`)
	// placeholderField matches a field that holds only a placeholder token.
	placeholderField = regexp.MustCompile(`(?i)^\s*(?:tbd|tbc|todo|n/?a|none|null|nil|placeholder|lorem ipsum.*|xxx+|\.{3}|…|-+|\?+|<[^<>]+>|\[[^\[\]]+\])\s*[.!]?\s*$`)
	// genericAction matches a recommendation that names no action of its own.
	genericAction = regexp.MustCompile(`(?i)^\s*(?:please\s+)?(?:proceed|approve|continue|go ahead|accept|yes|ok(?:ay)?)(?:\s+(?:with|on)\s+(?:the|this)\s+(?:request|ask|change|proposal|plan))?\s*[.!]?\s*$`)
)

// briefFields are the reader-facing fields a placeholder can hide in, by the
// field name a finding points at.
func briefFields(a Ask) [][2]string {
	return [][2]string{
		{"title", a.Title}, {"situation", a.Situation}, {"impact", a.Impact},
		{"recommendation.action", a.Recommendation}, {"recommendation.why", a.Why}, {"body", a.Body},
	}
}

// placeholderBriefField returns the first field holding boilerplate instead
// of a brief, or "" when the brief reads as written by someone who knows
// the work.
func placeholderBriefField(a Ask) string {
	for _, f := range briefFields(a) {
		if placeholderPhrase.MatchString(f[1]) {
			return f[0]
		}
		if f[0] != "title" && f[0] != "body" && placeholderField.MatchString(f[1]) {
			return f[0]
		}
	}
	// "Proceed with the request" says nothing on its own; with neither a
	// reason nor a situation the reader cannot tell what they would approve.
	if genericAction.MatchString(a.Recommendation) && strings.TrimSpace(a.Why) == "" && strings.TrimSpace(a.Situation) == "" {
		return "recommendation.action"
	}
	return ""
}

func addBrief(add func(Finding, bool), a Ask) {
	field := placeholderBriefField(a)
	add(Finding{
		Code: "placeholder_brief", Field: field,
		Message: "This ask carries placeholder text instead of a brief (" + field + "). Write it for a reader who has not followed the work: " +
			"situation (what is happening and what changed), impact (who or what is affected and how much), the concrete action you recommend and why. " +
			"Override only with --force --reason.",
		Fix: map[string]any{"set": map[string]string{"situation": "<what is happening>", "impact": "<what is at stake>", "recommendation.why": "<why this action>"}},
	}, field != "")
	var missing []string
	if a.Approval && strings.TrimSpace(a.Situation) == "" {
		missing = append(missing, "situation")
	}
	if a.Approval && strings.TrimSpace(a.Impact) == "" {
		missing = append(missing, "impact")
	}
	add(Finding{
		Code: "approval_brief_incomplete", Field: firstOf(missing),
		Message: "An approval still needs a brief: add " + strings.Join(missing, " and ") +
			" so the approver knows what they are approving and what it puts at stake, and attach review_links for anything they should inspect.",
		Fix: map[string]any{"set": map[string]string{"situation": "<what is happening>", "impact": "<what is at stake>"}},
	}, len(missing) > 0)
}

func firstOf(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}
