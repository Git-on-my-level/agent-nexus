package app

import (
	"encoding/json"
	"flag"
	"strings"
	"time"

	"agent-nexus-cli/internal/errnorm"
)

type rulingMatcherArgs struct {
	fields                                             trackedStrings
	regex, regexField, effect, expires, answer, source string
}

func (m *rulingMatcherArgs) bind(fs *flag.FlagSet) {
	fs.Var(&m.fields, "match", "Structured predicate (repeatable) such as topic=workflow-edit or repo~owner/*")
	fs.StringVar(&m.regex, "regex", "", "Optional RE2 narrowing pattern")
	fs.StringVar(&m.regexField, "regex-field", "", "title, action or text")
	fs.StringVar(&m.effect, "effect", "", "surface, tell or answer")
	fs.StringVar(&m.expires, "expires-at", "", "Expiry timestamp for tell and answer")
	fs.StringVar(&m.answer, "answer", "", "Verbatim proposal for an answer matcher")
	fs.StringVar(&m.source, "source", "", "Source event ref for the quote")
}

func (m rulingMatcherArgs) request() (map[string]any, error) {
	invalid := func(message string) (map[string]any, error) { return nil, errnorm.Usage("invalid_flags", message) }
	if len(m.fields.values) == 0 {
		if m.regex != "" || m.regexField != "" || m.effect != "" || m.expires != "" || m.answer != "" {
			return invalid("matchers require at least one --match predicate")
		}
		return nil, nil
	}
	if len(m.fields.values) > 8 {
		return invalid("use at most eight --match predicates")
	}
	var predicates []map[string]any
	for _, expr := range m.fields.values {
		at := strings.IndexAny(expr, "=~")
		if at < 1 || at == len(expr)-1 {
			return invalid("--match requires field=value or repo~glob")
		}
		field, operator, value := expr[:at], expr[at], expr[at+1:]
		op := "eq"
		if operator == '~' {
			op = "glob"
		}
		if field == "resource_kind" || field == "proposals" {
			op = "has"
		}
		var typed any = value
		if field == "stakes.irreversible" {
			if value != "true" && value != "false" {
				return invalid("stakes.irreversible requires true or false")
			}
			typed = value == "true"
		} else if strings.HasPrefix(value, "[") {
			var values []string
			if err := json.Unmarshal([]byte(value), &values); err != nil || len(values) == 0 {
				return invalid("matcher list requires a JSON string array")
			}
			op, typed = "in", values
		}
		predicates = append(predicates, map[string]any{"field": field, "op": op, "value": typed})
	}
	effect := firstNonEmpty(m.effect, "surface")
	if effect != "surface" && effect != "tell" && effect != "answer" {
		return invalid("--effect must be surface, tell or answer")
	}
	if effect != "surface" && m.expires == "" {
		return invalid("tell and answer require --expires-at")
	}
	if effect == "answer" && m.answer == "" {
		return invalid("answer requires --answer")
	}
	regexField := firstNonEmpty(m.regexField, "title")
	if regexField != "title" && regexField != "action" && regexField != "text" {
		return invalid("--regex-field must be title, action or text")
	}
	out := map[string]any{"predicates": predicates, "mode": "shadow", "effect": effect, "regex_field": regexField}
	if m.regex != "" {
		out["regex"] = m.regex
	}
	if m.answer != "" {
		out["answer"] = m.answer
	}
	if m.expires != "" {
		at, err := time.Parse(time.RFC3339Nano, m.expires)
		if err != nil {
			return invalid("--expires-at must be an RFC3339 timestamp")
		}
		out["expires_at"] = at.UTC().Format(time.RFC3339Nano)
	}
	return out, nil
}

func sameRulingMatcher(old, new map[string]any) bool {
	before, _ := json.Marshal(old)
	after, _ := json.Marshal(new)
	return string(before) == string(after)
}
