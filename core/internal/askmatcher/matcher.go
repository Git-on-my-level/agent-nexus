// Package askmatcher compiles and evaluates bounded, declarative ruling predicates.
package askmatcher

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/askpolicy"
	"agent-nexus-reviewlinks"
)

type Predicate struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

type Spec struct {
	Predicates []Predicate `json:"predicates"`
	Regex      string      `json:"regex,omitempty"`
	RegexField string      `json:"regex_field,omitempty"`
	Effect     string      `json:"effect,omitempty"`
	Answer     string      `json:"answer,omitempty"`
	Mode       string      `json:"mode,omitempty"`
	ExpiresAt  string      `json:"expires_at,omitempty"`
}

type View struct {
	Title, Text, Action, Topic, Requester, Kind, Subject string
	Irreversible                                         bool
	Proposals                                            []string
	Links                                                []reviewlinks.Link
	Facets                                               map[string]any
}

type Compiled struct {
	Spec
	expires time.Time
	re      *regexp.Regexp
}

func Compile(spec Spec) (Compiled, error) {
	m := Compiled{Spec: spec}
	if len(m.Predicates) < 1 || len(m.Predicates) > 8 {
		return m, errors.New("provide one to eight structured predicates")
	}
	for _, p := range m.Predicates {
		if !validPredicate(p) {
			return m, fmt.Errorf("invalid matcher predicate for %q using %q", p.Field, p.Op)
		}
	}
	if m.RegexField == "" {
		m.RegexField = "title"
	}
	if m.Effect == "" {
		m.Effect = "surface"
	}
	if m.Mode == "" {
		m.Mode = "shadow"
	}
	if !slices.Contains([]string{"title", "action", "text"}, m.RegexField) ||
		!slices.Contains([]string{"surface", "tell", "answer"}, m.Effect) ||
		!slices.Contains([]string{"shadow", "live"}, m.Mode) {
		return m, errors.New("invalid matcher regex field, effect or mode")
	}
	if m.Effect == "answer" {
		if strings.TrimSpace(m.Answer) == "" || utf8.RuneCountInString(m.Answer) > 4000 {
			return m, errors.New("an answer matcher requires a verbatim answer of at most 4000 characters")
		}
	} else if m.Answer != "" {
		return m, errors.New("only an answer matcher accepts an answer")
	}
	if m.ExpiresAt != "" {
		var err error
		m.expires, err = time.Parse(time.RFC3339Nano, m.ExpiresAt)
		if err != nil {
			return m, errors.New("expires_at must be a timestamp")
		}
		m.ExpiresAt = m.expires.UTC().Format(time.RFC3339Nano)
	} else if m.Effect != "surface" {
		return m, errors.New("tell and answer matchers require expires_at")
	}
	if m.Regex != "" {
		if utf8.RuneCountInString(m.Regex) > 200 || !validRegexFlags(m.Regex) {
			return m, errors.New("regex supports at most 200 characters and flags i, s and m")
		}
		tree, err := syntax.Parse(m.Regex, syntax.Perl)
		if err != nil {
			return m, fmt.Errorf("invalid RE2 regex: %w", err)
		}
		if treeSize(tree) > 100 {
			return m, errors.New("regex exceeds the 100-node limit")
		}
		prog, err := syntax.Compile(tree.Simplify())
		if err != nil || len(prog.Inst) > 1000 {
			return m, errors.New("regex exceeds the 1000-instruction limit")
		}
		m.re, err = regexp.Compile(m.Regex)
		if err != nil {
			return m, err
		}
	}
	return m, nil
}

func validRegexFlags(pattern string) bool {
	escaped, inClass := false, false
	for i, r := range pattern {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case r == '[':
			inClass = true
		case r == ']':
			inClass = false
		case !inClass && r == '(' && strings.HasPrefix(pattern[i:], "(?"):
			for _, flag := range pattern[i+2:] {
				if flag == ':' || flag == ')' {
					break
				}
				if !strings.ContainsRune("ism-", flag) {
					return false
				}
			}
		}
	}
	return true
}

func treeSize(r *syntax.Regexp) int {
	count := 1
	for _, child := range r.Sub {
		count += treeSize(child)
	}
	return count
}
func (m Compiled) Expired(now time.Time) bool { return !m.expires.IsZero() && !m.expires.After(now) }
func (m Compiled) ValidateProposal(now time.Time) error {
	if m.Mode != "shadow" {
		return errors.New("new matchers start in shadow mode")
	}
	if m.Expired(now) || m.expires.After(now.AddDate(0, 0, 180)) {
		return errors.New("expires_at must be in the next 180 days")
	}
	return nil
}

func validPredicate(p Predicate) bool {
	ops := ""
	switch p.Field {
	case "topic":
		ops = "eq in prefix"
	case "by":
		ops = "eq in"
	case "kind", "subject.type", "title_key":
		ops = "eq"
	case "repo":
		ops = "eq glob"
	case "resource_kind", "proposals":
		ops = "has"
	case "stakes.irreversible":
		_, ok := p.Value.(bool)
		return p.Op == "eq" && ok
	default:
		if k, ok := strings.CutPrefix(p.Field, "facets."); ok && askpolicy.Slug.MatchString(k) {
			ops = "eq in"
		}
	}
	if !slices.Contains(strings.Fields(ops), p.Op) {
		return false
	}
	if p.Op == "in" {
		values, ok := p.Value.([]any)
		if !ok || len(values) == 0 || len(values) > 16 {
			return false
		}
		for _, v := range values {
			if !validValue(p.Field, v) {
				return false
			}
		}
		return true
	}
	if !validValue(p.Field, p.Value) {
		return false
	}
	if p.Op == "glob" {
		_, err := path.Match(p.Value.(string), "owner/repo")
		return err == nil
	}
	return true
}

func validValue(field string, v any) bool {
	text, ok := v.(string)
	limit := 160
	if field == "proposals" {
		limit = 4000
	}
	if strings.HasPrefix(field, "facets.") {
		limit = 80
	}
	return ok && (text != "" || strings.HasPrefix(field, "facets.")) && utf8.RuneCountInString(text) <= limit
}

func (m Compiled) Matches(a View) bool {
	for _, p := range m.Predicates {
		if !matchPredicate(p, a) {
			return false
		}
	}
	if m.re == nil {
		return true
	}
	input := a.Title
	switch m.RegexField {
	case "action":
		input = a.Action
	case "text":
		input = a.Text
	}
	count := 0
	for i := range input {
		if count == 4000 {
			return m.re.MatchString(input[:i])
		}
		count++
	}
	return m.re.MatchString(input)
}

func matchPredicate(p Predicate, a View) bool {
	var value string
	switch p.Field {
	case "topic":
		value = a.Topic
	case "by":
		value = strings.TrimPrefix(a.Requester, "actor:")
	case "kind":
		value = a.Kind
	case "subject.type":
		value, _, _ = strings.Cut(a.Subject, ":")
	case "title_key":
		value = asklint.AskKeyNoNum(a.Title)
	case "stakes.irreversible":
		return a.Irreversible == p.Value
	case "proposals":
		return slices.Contains(a.Proposals, p.Value.(string))
	case "resource_kind":
		for _, link := range a.Links {
			if link.Kind == p.Value {
				return true
			}
		}
		return false
	case "repo":
		value = repo(a.Links)
	default:
		var ok bool
		value, ok = a.Facets[strings.TrimPrefix(p.Field, "facets.")].(string)
		if !ok {
			return false
		}
	}
	switch p.Op {
	case "eq":
		return value == p.Value
	case "prefix":
		return strings.HasPrefix(value, p.Value.(string))
	case "in":
		return slices.Contains(p.Value.([]any), any(value))
	case "glob":
		matched, _ := path.Match(strings.ToLower(p.Value.(string)), strings.ToLower(value))
		return matched
	default:
		return false
	}
}

func repo(links []reviewlinks.Link) string {
	for _, link := range links {
		u, err := url.Parse(link.URL)
		if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
			continue
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
			return parts[0] + "/" + parts[1]
		}
	}
	return ""
}

type Preview struct {
	Window          string         `json:"window"`
	Scanned         int            `json:"scanned"`
	Matched         int            `json:"matched"`
	Share           float64        `json:"share"`
	ByOutcome       map[string]int `json:"by_outcome"`
	AnswerAgreement *float64       `json:"answer_agreement"`
	OpenNow         int            `json:"open_now"`
	Examples        []string       `json:"examples"`
}
