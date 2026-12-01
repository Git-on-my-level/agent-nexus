package app

import (
	"fmt"
	"strings"

	"agent-nexus-cli/internal/output"
	"agent-nexus-reviewlinks"
)

func parseAskReviewLinks(frontmatter []map[string]any, flags []string) ([]map[string]any, []string) {
	links := append([]map[string]any{}, frontmatter...)
	var violations []string
	for _, raw := range flags {
		label, href, ok := strings.Cut(raw, "=")
		if !ok {
			violations = append(violations, "--review-link requires label=url")
			continue
		}
		links = append(links, map[string]any{"label": strings.TrimSpace(label), "url": strings.TrimSpace(href)})
	}
	if err := reviewlinks.ValidateLinks(links); err != nil {
		violations = append(violations, err.Error())
	}
	return links, violations
}

func askReviewPayload(kind, title, body, subject string, refs []string, presentation askPresentation, evidence []askEvidenceLink) map[string]any {
	payload := map[string]any{
		"kind": kind, "title": title, "body": body, "subject_ref": subject,
		"related_refs": refs, "review_links": presentation.ReviewLinks,
		"situation": presentation.Situation, "impact": presentation.Impact, "details": presentation.Details,
		"evidence": askEvidenceObjects(evidence),
	}
	if p := presentation.Recommendation; p != nil {
		payload["recommendation"] = map[string]any{"action": p.Action, "why": p.Why}
	}
	return payload
}

func askEvidenceObjects(evidence []askEvidenceLink) []map[string]any {
	entries := make([]map[string]any, 0, len(evidence))
	for _, link := range evidence {
		entries = append(entries, map[string]any{"label": link.Label, "url": link.URL})
	}
	return entries
}

func askReviewWaiver(waiver, reason string, explicit, force, missing bool) (string, error) {
	if explicit || force && missing && waiver == "" {
		waiver = strings.TrimSpace(reason)
		if !reviewlinks.ValidWaiver(waiver) {
			return "", fmt.Errorf("%s", reviewlinks.RequiredMessage)
		}
	}
	if waiver != "" && !reviewlinks.ValidWaiver(waiver) {
		return "", fmt.Errorf("review_links_waived must be a reason of at least 10 characters")
	}
	return waiver, nil
}

func askReviewServerWarnings(body map[string]any) []output.Warning {
	var warnings []output.Warning
	for _, raw := range asSlice(body["warnings"]) {
		warning := asMap(raw)
		if anyString(warning["code"]) == reviewlinks.RequiredCode {
			warnings = append(warnings, output.Warning{Code: reviewlinks.RequiredCode, Message: anyString(warning["message"])})
		}
	}
	return warnings
}
