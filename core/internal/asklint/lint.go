// Package asklint evaluates deterministic filing rules against bounded facts.
package asklint

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-core/internal/askpolicy"
	"agent-nexus-reviewlinks"
)

type Finding struct {
	Code     string          `json:"code"`
	Severity string          `json:"severity"`
	Level    askpolicy.Level `json:"level"`
	Field    string          `json:"field,omitempty"`
	Message  string          `json:"message"`
	Fix      map[string]any  `json:"fix,omitempty"`
	Ruling   string          `json:"ruling,omitempty"`
	Waived   bool            `json:"waived,omitempty"`
}

type Result struct {
	PolicyVersion int64           `json:"policy_version"`
	PolicyRef     string          `json:"policy_ref"`
	Mode          askpolicy.Level `json:"mode"`
	Blocked       bool            `json:"blocked"`
	Findings      []Finding       `json:"findings"`
	Policy        map[string]any  `json:"policy,omitempty"`
	Members       []Result        `json:"members,omitempty"`
}

func (r Result) BlockingMessage() (string, string) {
	var messages []string
	onlyReview := true
	for _, f := range r.Findings {
		if !f.Waived && f.Level == askpolicy.Enforce && f.Severity == "error" {
			messages = append(messages, f.Message)
			onlyReview = onlyReview && f.Code == reviewlinks.RequiredCode
		}
	}
	for i, member := range r.Members {
		if member.Blocked {
			code, text := member.BlockingMessage()
			messages = append(messages, fmt.Sprintf("Ask %d: %s", i+1, text))
			onlyReview = onlyReview && code == reviewlinks.RequiredCode
		}
	}
	code := "ask_lint_failed"
	if onlyReview && len(messages) > 0 {
		code = reviewlinks.RequiredCode
	}
	return code, strings.Join(messages, " ")
}

type Waiver struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

type Ask struct {
	Situation, Subject, MissingContext string
	// Impact and Why are the brief's stakes and the recommendation's reason;
	// Approval marks a binary approve-or-decline ask (payload kind approval).
	Impact, Why                                                                    string
	Approval                                                                       bool
	OptionCount                                                                    int
	Title, Body, ReaderText, Details, Topic, Default, Recommendation, WhyDifferent string
	By                                                                             time.Time
	ExplicitBy, Irreversible, Again, ReviewRequired, ReviewWaived                  bool
	Alternatives, CheckedSources                                                   int
	Links                                                                          []reviewlinks.Link
	Waivers                                                                        []Waiver
}

type Facts struct {
	DuplicateRefs, OtherRefs, BatchRefs           []string
	HiddenDuplicate, HiddenOther, RecentlySkipped bool
	Rulings                                       []Ruling
}

type Ruling struct{ Ref, Title string }

type Options struct {
	Version          int64
	Now              time.Time
	Cap, ReviewLevel askpolicy.Level
	Exempt           bool
}

var (
	pointerOnly = regexp.MustCompile(`(?i)^\s*(?:please\s+)?(?:see|read|refer to|check)\s+[^\n]+\s*$`)
	namedPR     = regexp.MustCompile(`(?i)\bPR\s*#?([0-9]+)\b`)
	githubPR    = regexp.MustCompile(`^/[^/]+/[^/]+/pull/([0-9]+)/?$`)
)

func Lint(r askpolicy.Rules, a Ask, facts Facts, opts Options) Result {
	out := Result{PolicyVersion: opts.Version, PolicyRef: fmt.Sprintf("ask-policy:v%d", opts.Version),
		Mode: r.Lint.Effective("", r.Lint.Mode, opts.Now, opts.Cap), Findings: []Finding{}}
	add := func(f Finding, matches bool) {
		if !matches {
			return
		}
		switch f.Code {
		case "recently_skipped":
			if opts.Cap == askpolicy.Off {
				return
			}
			f.Level, f.Severity = askpolicy.Warn, "info"
		case reviewlinks.RequiredCode:
			f.Level = opts.ReviewLevel
		default:
			base := r.Lint.RuleBase(f.Code)
			if f.Code == "already_ruled" && opts.Version == 0 {
				base = askpolicy.Warn
			}
			if f.Code == "batchable" && r.Ask.Batching.Level != "" {
				base = r.Ask.Batching.Level
			}
			f.Level = r.Lint.Effective(f.Code, base, opts.Now, opts.Cap)
		}
		if f.Level == askpolicy.Off {
			return
		}
		if f.Severity == "" {
			f.Severity = "error"
		}
		if f.Severity != "info" {
			if can, exists := r.Lint.Waivable[f.Code]; !exists || can {
				for _, w := range a.Waivers {
					if w.Code == f.Code && utf8.RuneCountInString(strings.TrimSpace(w.Reason)) >= 10 {
						f.Waived = true
						break
					}
				}
				if a.Again && utf8.RuneCountInString(strings.TrimSpace(a.WhyDifferent)) >= 20 &&
					(f.Code == "possible_duplicate" || f.Code == "already_ruled") {
					f.Waived = true
				}
				if f.Code == reviewlinks.RequiredCode && a.ReviewWaived {
					f.Waived = true
				}
			} else if f.Code == reviewlinks.RequiredCode && a.ReviewWaived {
				f.Waived = true
			}
		}
		out.Blocked = out.Blocked || f.Severity == "error" && f.Level == askpolicy.Enforce && !f.Waived
		out.Findings = append(out.Findings, f)
	}
	add(Finding{Code: reviewlinks.RequiredCode, Field: "review_links", Message: reviewlinks.RequiredMessage,
		Fix: map[string]any{"waiver": "--no-review-link --reason", "add": map[string]any{"review_links": []map[string]string{{"label": "<text>", "url": "<https://…>"}}}}},
		a.ReviewRequired && !acceptedLink(r.Ask.ReviewLink.AcceptKinds, a.Links))
	if opts.Exempt {
		return out
	}
	add(field("missing_situation", "situation", "Explain what prompted the decision.", "<context>"), slices.Contains(r.Ask.Require, "situation") && a.Situation == "")
	add(field("missing_options", "response_proposals", "Give the reader at least two concrete choices.", "<options>"), slices.Contains(r.Ask.Require, "options") && a.OptionCount < 2)
	add(field("missing_topic", "topic", "Add a topic slug so Decide can group this kind of ask.", "<slug>"), slices.Contains(r.Ask.Require, "topic") && a.Topic == "")
	deadlineMessage := "Supply an explicit decision deadline."
	if r.Ask.DefaultAfter != "" {
		deadlineMessage = "Supply an explicit decision deadline, such as " + r.Ask.DefaultAfter + "."
	}
	add(field("missing_by", "by", deadlineMessage, r.Ask.DefaultAfter), slices.Contains(r.Ask.Require, "by") && !a.ExplicitBy)
	maxBy := askpolicy.Duration(r.Ask.MaxBy)
	add(field("by_too_far", "by", "Bring the decision deadline within "+r.Ask.MaxBy+".", r.Ask.MaxBy), a.ExplicitBy && maxBy > 0 && a.By.After(opts.Now.Add(maxBy)))
	add(field("missing_default", "default", "Choose a verbatim proposal as the default for this reversible ask.", "<proposal>"), slices.Contains(r.Ask.Require, "default") && !a.Irreversible && a.Default == "")
	add(field("missing_recommendation", "recommendation.action", "State the action you recommend.", "<action>"), slices.Contains(r.Ask.Require, "recommendation") && strings.TrimSpace(a.Recommendation) == "")
	add(Finding{Code: "title_too_long", Field: "title", Message: fmt.Sprintf("Shorten the title to %d characters.", r.Ask.MaxTitleChars)}, r.Ask.MaxTitleChars > 0 && utf8.RuneCountInString(a.Title) > r.Ask.MaxTitleChars)
	add(Finding{Code: "too_long", Field: "body", Message: fmt.Sprintf("Keep the reader-facing ask to %d words and move technical detail into details.", r.Ask.MaxWords)}, r.Ask.MaxWords > 0 && len(strings.Fields(a.ReaderText)) > r.Ask.MaxWords)
	add(Finding{Code: "too_many_alternatives", Field: "alternatives", Message: fmt.Sprintf("Limit the ask to %d alternatives.", r.Ask.MaxAlternatives)}, r.Ask.MaxAlternatives > 0 && a.Alternatives > r.Ask.MaxAlternatives)
	add(Finding{Code: "pointer_only", Field: "body", Message: "Write out the decision, context and effects of each option in the ask."}, pointerOnly.MatchString(a.ReaderText))
	for _, n := range missingPulls(a) {
		add(Finding{Code: "named_pr_without_link", Field: "review_links", Message: "PR #" + n + " needs its pull-request URL in review links or evidence."}, !a.ReviewWaived)
	}
	add(withRefs("possible_duplicate", "You already have an open ask like this. Update it or explain what changed.", facts.DuplicateRefs), len(facts.DuplicateRefs) > 0 || facts.HiddenDuplicate)
	other := withRefs("duplicate_other_requester", "Another requester has an open ask like this.", facts.OtherRefs)
	other.Severity = "info"
	add(other, len(facts.OtherRefs) > 0 || facts.HiddenOther)
	add(Finding{Code: "recently_skipped", Message: "A human recently skipped a similar ask."}, facts.RecentlySkipped)
	for _, ruling := range facts.Rulings {
		add(Finding{Code: "already_ruled", Message: "Standing ruling " + ruling.Ref + " matches: " + ruling.Title + ". Consult it or explain what changed.",
			Ruling: ruling.Ref, Fix: map[string]any{"cite": ruling.Ref}}, true)
	}
	batch := withRefs("batchable", "Group related questions with anx ask batch so they can be answered together.", facts.BatchRefs)
	batch.Severity = "warn"
	batch.Fix["command"] = []string{"anx", "ask", "batch", "--help"}
	add(batch, r.Ask.Batching.MinGroup > 0 && len(facts.BatchRefs)+1 >= r.Ask.Batching.MinGroup)
	addQuality(add, r, a)
	addBrief(add, a)
	return out
}

func field(code, field, message, value string) Finding {
	return Finding{Code: code, Field: field, Message: message, Fix: map[string]any{"set": map[string]string{field: value}}}
}

func withRefs(code, message string, refs []string) Finding {
	if len(refs) > 5 {
		refs = refs[:5]
	}
	return Finding{Code: code, Field: "title", Message: message, Fix: map[string]any{"refs": refs}}
}

func acceptedLink(kinds []string, links []reviewlinks.Link) bool {
	for _, link := range links {
		if len(kinds) == 0 || slices.Contains(kinds, link.Kind) {
			return true
		}
	}
	return false
}

func missingPulls(a Ask) []string {
	var missing []string
	for _, match := range namedPR.FindAllStringSubmatch(strings.Join([]string{a.Title, a.ReaderText, a.Details}, "\n"), -1) {
		n := match[1]
		if slices.Contains(missing, n) {
			continue
		}
		found := false
		for _, link := range a.Links {
			u, err := url.Parse(link.URL)
			if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
				continue
			}
			if m := githubPR.FindStringSubmatch(u.Path); len(m) > 0 && m[1] == n {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, n)
		}
		// Keep responses bounded even when the ask mentions many PRs.
		if len(missing) == 8 {
			break
		}
	}
	return missing
}
