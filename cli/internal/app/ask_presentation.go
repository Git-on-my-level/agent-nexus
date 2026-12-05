package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"agent-nexus-reviewlinks"
)

type askRecommendation struct {
	Action string `json:"action" yaml:"action"`
	Why    string `json:"why" yaml:"why"`
}
type askAlternative struct {
	Action      string `json:"action" yaml:"action"`
	Consequence string `json:"consequence" yaml:"consequence"`
}
type askPresentation struct {
	Situation         string             `json:"situation,omitempty" yaml:"situation"`
	Impact            string             `json:"impact,omitempty" yaml:"impact"`
	Recommendation    *askRecommendation `json:"recommendation,omitempty" yaml:"recommendation"`
	Alternatives      []askAlternative   `json:"alternatives,omitempty" yaml:"alternatives"`
	IfNoAnswer        string             `json:"if_no_answer,omitempty" yaml:"if_no_answer"`
	Details           string             `json:"details,omitempty" yaml:"details"`
	ReviewLinks       []map[string]any   `json:"review_links,omitempty" yaml:"review_links"`
	ReviewLinksWaived string             `json:"review_links_waived,omitempty" yaml:"review_links_waived"`
	Items             []map[string]any   `json:"items,omitempty" yaml:"items"`
	CheckedSources    []map[string]any   `json:"checked_sources,omitempty" yaml:"checked_sources"`
	MissingContext    string             `json:"missing_context,omitempty" yaml:"missing_context"`
	Category          string             `json:"category,omitempty" yaml:"category"`
}

func (p askPresentation) forPayload() askPresentation {
	// Preserve forced partial copy in details without publishing an invalid object.
	if p.Recommendation != nil && (strings.TrimSpace(p.Recommendation.Action) == "" || strings.TrimSpace(p.Recommendation.Why) == "") {
		if p.Recommendation.Action != "" {
			p.Details = strings.TrimSpace(p.Details + "\nRecommendation: " + p.Recommendation.Action)
		}
		if p.Recommendation.Why != "" {
			p.Details = strings.TrimSpace(p.Details + "\nWhy: " + p.Recommendation.Why)
		}
		p.Recommendation = nil
	}
	return p
}

func (p askPresentation) apply(payload map[string]any) {
	raw, _ := json.Marshal(p.forPayload())
	var fields map[string]any
	_ = json.Unmarshal(raw, &fields)
	for k, v := range fields {
		payload[k] = v
	}
}

// These intentionally narrow patterns flag concrete technical tokens, rather
// than attempting to grade English. Explanations use "token (plain words)".
var askJargon = regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9]*_[a-zA-Z0-9_]+\b|\b[a-z]+[A-Z][a-zA-Z0-9]*\b|\b(?:[A-Za-z]{1,4}[0-9]{3,}|[0-9a-fA-F]{7,64})\b|(?:/|~/|\./)(?:[A-Za-z0-9_.-]+/)*[A-Za-z0-9_.-]+|\b(?:[A-Za-z0-9_.-]+/){2,}[A-Za-z0-9_.-]+|\b[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+\.[A-Za-z0-9]+|\b[A-Za-z0-9_.-]+\.(?:go|py|ts|tsx|js|jsx|svelte|json|ya?ml|md|sql|sh)\b|\b[A-Z]{2,}\b`)
var askHexToken = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
var askAcronym = regexp.MustCompile(`^[A-Z]{2,}$`)
var askDecisionTitle = regexp.MustCompile(`(?i)^(?:approve|choose|decide|allow|accept|reject|fund|pause|resume|ship|delay|stop|start|keep|replace|use|make|should|can|do|will|which|what|may)\b`)

// A concrete risk statement can also name the decision, as in the deletion
// example; vague status labels still warn.
var askRiskTitle = regexp.MustCompile(`(?i)\b(?:can|could|may) (?:reappear|return|fail|lose|break|expose|leak|delay|cost|block)\b`)

func askTokenExplained(token, text string) bool {
	// A short parenthetical containing two plain words is enough; details/evidence
	// do not count as explanations of copy visible on the decision face.
	re := regexp.MustCompile(regexp.QuoteMeta(token) + `\s*\(([^()]{3,100})\)`)
	for _, match := range re.FindAllStringSubmatch(text, -1) {
		words := strings.Fields(match[1])
		if len(words) >= 2 && len(askJargonTokens(match[1])) == 0 {
			return true
		}
	}
	// Common expansion: "service level agreement (SLA)".
	if askAcronym.MatchString(token) {
		re = regexp.MustCompile(`([A-Za-z]+(?: [A-Za-z]+){1,7})\s*\(` + regexp.QuoteMeta(token) + `\)`)
		for _, match := range re.FindAllStringSubmatch(text, -1) {
			words := strings.Fields(match[1])
			initials := ""
			for _, w := range words {
				initials += strings.ToUpper(w[:1])
			}
			if strings.HasSuffix(initials, token) {
				return true
			}
		}
	}
	return false
}
func lintAskPresentation(title string, p askPresentation, options []any) (warnings []string, errors []string) {
	return lintAskPresentationShared(title, p, options, false)
}

// lintAskPresentationShared lints one ask. sharedContext marks a question of
// a batch that states its context once: its own situation and impact are
// optional there, because the batch context is linted instead.
func lintAskPresentationShared(title string, p askPresentation, options []any, sharedContext bool) (warnings []string, errors []string) {
	warnings = []string{}
	errors = []string{}
	for _, f := range []struct{ name, value string }{{"situation", p.Situation}, {"impact", p.Impact}} {
		if strings.TrimSpace(f.value) == "" && !sharedContext {
			errors = append(errors, "Missing "+f.name+"; add --"+f.name+" or frontmatter in --from-file ask.md")
		}
	}
	if p.Recommendation == nil || strings.TrimSpace(p.Recommendation.Action) == "" {
		errors = append(errors, "Missing recommendation; add --recommend or recommendation.action in --from-file ask.md")
	}
	if p.Recommendation == nil || strings.TrimSpace(p.Recommendation.Why) == "" {
		errors = append(errors, "Missing recommendation.why; add --why or recommendation.why in --from-file ask.md")
	}
	if len(errors) > 0 {
		errors = append(errors, "Start from the worked example: anx ask --template decision > ask.md")
	}
	if utf8.RuneCountInString(title) > 80 {
		warnings = append(warnings, fmt.Sprintf("Title %q exceeds 80 characters; shorten it to the decision", title))
	}
	if !strings.HasSuffix(strings.TrimSpace(title), "?") && !askDecisionTitle.MatchString(title) && !askRiskTitle.MatchString(title) {
		warnings = append(warnings, fmt.Sprintf("Title %q is not a question or decision; name what the reader should decide", title))
	}
	if len(strings.Fields(p.Situation)) > 250 {
		warnings = append(warnings, "Situation exceeds 250 words; focus on the baseline, what changed and the key numbers")
	}
	if !sharedContext && len(strings.Fields(p.Situation))+len(strings.Fields(p.Impact)) < 40 {
		warnings = append(warnings, "Situation and impact together are under 40 words; add the baseline, what changed and why it matters")
	}
	fields := []askLintField{{"title", title}, {"situation", p.Situation}, {"impact", p.Impact}}
	for i, v := range options {
		fields = append(fields, askLintField{fmt.Sprintf("option %d", i+1), anyString(v)})
	}
	for i, alt := range p.Alternatives {
		fields = append(fields, askLintField{fmt.Sprintf("alternative %d consequence", i+1), alt.Consequence})
	}
	return append(warnings, askJargonWarnings(fields)...), errors
}

type askLintField struct{ name, text string }

// askJargonWarnings flags unexplained technical tokens on the decision face.
func askJargonWarnings(fields []askLintField) []string {
	warnings := []string{}
	visible := ""
	counts := map[string]int{}
	for _, f := range fields {
		visible += " " + f.text
		for _, token := range askJargonTokens(f.text) {
			counts[token]++
		}
	}
	for _, f := range fields {
		seen := map[string]bool{}
		for _, token := range askJargonTokens(f.text) {
			if seen[token] || (askAcronym.MatchString(token) && !askHexToken.MatchString(token) && counts[token] < 2) || askTokenExplained(token, visible) {
				continue
			}
			seen[token] = true
			warnings = append(warnings, fmt.Sprintf("Unexplained jargon %q in %s; replace it with plain words or explain it in parentheses; move identifiers to details/evidence", token, f.name))
		}
	}
	return warnings
}
func renderAskPreview(title, body string, p askPresentation, options []any, evidence []askEvidenceLink, review ...reviewlinks.Link) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", title)
	if len(review) > 0 {
		b.WriteString("Review\n\n")
		for _, link := range review {
			fmt.Fprintf(&b, "%s: %s\n", link.Label, link.URL)
		}
		b.WriteByte('\n')
	}
	section := func(heading string, paragraphs ...string) {
		fmt.Fprintf(&b, "%s\n\n%s\n\n", heading, strings.Join(paragraphs, "\n\n"))
	}
	hasProposalCopy := p.Situation != "" || p.Impact != "" || p.Recommendation != nil || len(p.Alternatives) > 0 || p.IfNoAnswer != "" || p.Details != ""
	if !hasProposalCopy && body != "" {
		fmt.Fprintf(&b, "%s\n\n", body)
	}
	if p.Situation != "" {
		section("What's happening", p.Situation)
	}
	if p.Impact != "" {
		section("Why it matters", p.Impact)
	}
	if p.Recommendation != nil {
		section("What I recommend", p.Recommendation.Action, p.Recommendation.Why)
	}
	if len(p.Alternatives) > 0 {
		var paragraphs []string
		for _, alt := range p.Alternatives {
			paragraphs = append(paragraphs, alt.Action+" "+alt.Consequence)
		}
		section("Alternatives", paragraphs...)
	}
	if p.IfNoAnswer != "" {
		section("If no answer", p.IfNoAnswer)
	}
	for _, option := range options {
		fmt.Fprintf(&b, "Option: %s\n", anyString(option))
	}
	if p.Details != "" || len(evidence) > 0 || (hasProposalCopy && body != "") {
		b.WriteString("Details and evidence (collapsed in Decide)\n\n")
		if p.Details != "" {
			b.WriteString(p.Details + "\n")
		}
		if hasProposalCopy && body != "" {
			b.WriteString(body + "\n")
		}
		for _, e := range evidence {
			fmt.Fprintf(&b, "%s: %s\n", e.Label, e.URL)
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// Scan flags without mistaking a string flag value for --preview.
func hasAskPreview(args []string) bool {
	preview := false
	for i := 0; i < len(args); i++ {
		arg := "--" + strings.TrimLeft(args[i], "-")
		if !strings.HasPrefix(args[i], "-") {
			continue
		}
		if arg == "--preview" {
			preview = true
			continue
		}
		if value, ok := strings.CutPrefix(arg, "--preview="); ok {
			preview, _ = strconv.ParseBool(value)
			continue
		}
		if strings.HasPrefix(arg, "--") && !strings.Contains(arg, "=") && arg != "--force" && arg != "--dry-run" && arg != "--no-review-link" {
			i++
		}
	}
	return preview
}

// Hard payload bounds match the additive API contract; an override cannot make
// an oversized request valid at the server. Every violation is reported, each
// with its field path, its length and the limit, so one preview shows them all.
func (p askPresentation) boundViolations() []string {
	var out []string
	over := func(path, value string, limit int) {
		if n := utf8.RuneCountInString(value); n > limit {
			out = append(out, fmt.Sprintf("%s is %d characters; the limit is %d", path, n, limit))
		}
	}
	over("situation", p.Situation, 4000)
	over("impact", p.Impact, 4000)
	over("if_no_answer", p.IfNoAnswer, 4000)
	over("details", p.forPayload().Details, 32000)
	if p.Recommendation != nil {
		over("recommendation.action", p.Recommendation.Action, 240)
		over("recommendation.why", p.Recommendation.Why, 4000)
	}
	if len(p.Alternatives) > 5 {
		out = append(out, fmt.Sprintf("alternatives has %d entries; the limit is 5", len(p.Alternatives)))
	}
	for i, alt := range p.Alternatives {
		path := fmt.Sprintf("alternatives[%d]", i)
		if strings.TrimSpace(alt.Action) == "" {
			out = append(out, path+".action is required")
		}
		if strings.TrimSpace(alt.Consequence) == "" {
			out = append(out, path+".consequence is required")
		}
		over(path+".action", alt.Action, 240)
		over(path+".consequence", alt.Consequence, 4000)
	}
	return out
}

func (p askPresentation) validateBounds() error {
	if v := p.boundViolations(); len(v) > 0 {
		return fmt.Errorf("%s", strings.Join(v, "; "))
	}
	return nil
}

func askJargonTokens(text string) []string {
	var tokens []string
	for _, span := range askJargon.FindAllStringIndex(text, -1) {
		token := text[span[0]:span[1]]
		if strings.Trim(token, "0123456789") == "" {
			continue
		}
		// A single slash joining English words (privacy/compliance, and/or) is
		// ordinary prose, not an absolute path starting in the middle of a word.
		if strings.HasPrefix(token, "/") && span[0] > 0 {
			prev := text[span[0]-1]
			if (prev >= 'a' && prev <= 'z') || (prev >= 'A' && prev <= 'Z') || (prev >= '0' && prev <= '9') {
				continue
			}
		}
		// A few ordinary words also match the identifier/acronym/hash patterns.
		// Keep these exemptions explicit rather than weakening hash detection.
		switch strings.ToLower(token) {
		case "iphone", "ok", "no", "yes", "acceded", "defaced", "effaced":
			continue
		}
		tokens = append(tokens, token)
	}
	return tokens
}
