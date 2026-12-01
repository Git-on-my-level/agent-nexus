package app

import (
	"strings"
	"unicode/utf8"

	"agent-nexus-cli/internal/errnorm"
)

func askPolicyFields(payload map[string]any, again bool, why string, rawWaivers, rawFacets []string, fm humanAttentionFileFrontmatter) error {
	if why = firstNonEmpty(strings.TrimSpace(why), strings.TrimSpace(fm.WhyDifferent)); why != "" {
		if n := utf8.RuneCountInString(why); !again || n < 20 || n > 500 {
			return errnorm.Usage("invalid_flags", "--why-different requires --again and a reason of 20 to 500 characters")
		}
		payload["why_different"] = why
	}
	facets := make(map[string]string)
	for k, v := range fm.Facets {
		facets[k] = v
	}
	for _, raw := range rawFacets {
		key, value, ok := strings.Cut(raw, "=")
		if !ok {
			return errnorm.Usage("invalid_flags", "--facet requires key=value")
		}
		facets[key] = value
	}
	if len(facets) > 8 {
		return errnorm.Usage("invalid_flags", "use at most eight facets")
	}
	for k, v := range facets {
		if !rulingTopicPattern.MatchString(k) || utf8.RuneCountInString(v) > 80 {
			return errnorm.Usage("invalid_flags", "facets need slug keys and values up to 80 characters")
		}
	}
	if len(facets) > 0 {
		payload["facets"] = facets
	}
	waivers := append([]map[string]string{}, fm.LintWaivers...)
	for _, raw := range rawWaivers {
		code, reason, ok := strings.Cut(raw, "=")
		if !ok {
			return errnorm.Usage("invalid_flags", "--waive requires code=reason")
		}
		waivers = append(waivers, map[string]string{"code": code, "reason": strings.TrimSpace(reason)})
	}
	if len(waivers) > 16 {
		return errnorm.Usage("invalid_flags", "use at most sixteen waivers")
	}
	seen := map[string]bool{}
	for _, waiver := range waivers {
		code, reason := waiver["code"], waiver["reason"]
		n := utf8.RuneCountInString(strings.TrimSpace(reason))
		if code == "" || seen[code] || n < 10 || n > 500 {
			return errnorm.Usage("invalid_flags", "waivers need distinct codes and reasons of 10 to 500 characters")
		}
		seen[code] = true
	}
	if len(waivers) > 0 {
		payload["lint_waivers"] = waivers
	}
	return nil
}
