package asklint

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var directive = regexp.MustCompile(`^ASK\s+\S+\s+(?:\(|—)`)
var inlineOptions = regexp.MustCompile(`(?is)\(A\).*\(B\)|\boptions\s*:`)

// Structured evaluates the fixed Desk intake rules independently of workspace policy.
func Structured(a Ask) []Finding {
	var out []Finding
	add := func(code, field, msg, fix string) {
		out = append(out, Finding{Code: code, Field: field, Message: msg, Fix: map[string]any{"hint": fix}})
	}
	if strings.TrimSpace(a.Title) == "" {
		add("missing_title", "title", "A title is required.", "Name the decision.")
	}
	if utf8.RuneCountInString(a.Title) > 150 {
		add("title_too_long", "title", "Title exceeds 150 characters.", "Move context into situation.")
	}
	situation := strings.TrimSpace(a.Situation)
	if utf8.RuneCountInString(situation) > 450 && !strings.ContainsAny(situation, "\n\r•▪◦") {
		add("situation_wall_of_text", "situation", "Situation exceeds 450 characters in a single paragraph.", "Split the situation into paragraphs or bullets.")
	}
	for _, f := range briefFields(a) {
		name := strings.TrimPrefix(f[0], "recommendation.")
		if name == "action" {
			name = "recommendation"
		}
		if (name == "title" || name == "situation") && directive.MatchString(strings.TrimSpace(f[1])) {
			add("raw_directive_prefix", name, "Raw ASK directive in brief.", "Remove the routing prefix.")
		}
		if a.OptionCount == 0 && inlineOptions.MatchString(f[1]) {
			add("inline_options_in_prose", name, "Choices are embedded in prose.", "Put the choices in options[].")
		}
	}
	if utf8.RuneCountInString(a.Recommendation) > 160 {
		add("recommendation_too_long", "recommendation", "Recommendation exceeds 160 characters.", "Give one action and move its rationale into why.")
	}
	if a.OptionCount > 6 {
		add("too_many_options", "options", "More than six choices.", "Keep at most six options.")
	}
	addBrief(func(f Finding, match bool) {
		if !match {
			return
		}
		hint := "Provide concrete context in place of filler."
		if f.Code == "approval_brief_incomplete" {
			hint = "Supply situation and impact."
		}
		add(f.Code, f.Field, strings.TrimSuffix(f.Message, " Override only with --force --reason."), hint)
	}, a)
	return out
}
