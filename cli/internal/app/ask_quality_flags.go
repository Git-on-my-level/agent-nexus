package app

import (
	"flag"
	"fmt"
	"strings"
	"unicode/utf8"

	"agent-nexus-cli/internal/errnorm"
)

// askQualityFlags carries the optional provenance fields that ask quality
// lint reads: what the agent checked, what it could not see, and whether the
// ask needs a human decision.
type askQualityFlags struct {
	missing, category trackedString
	sources           trackedStrings
}

func (q *askQualityFlags) register(fs *flag.FlagSet) {
	fs.Var(&q.sources, "checked-source", "Ref or ref=note the agent read before asking (repeatable)")
	fs.Var(&q.missing, "missing-context", "Facts the agent could not see, in one sentence")
	fs.Var(&q.category, "category", "human_decision or ops_hygiene")
}

func (q *askQualityFlags) merge(p *askPresentation) error {
	if q.missing.set {
		p.MissingContext = strings.TrimSpace(q.missing.value)
	}
	if q.category.set {
		p.Category = strings.TrimSpace(q.category.value)
	}
	for _, raw := range q.sources.values {
		ref, note, _ := strings.Cut(raw, "=")
		ref = strings.TrimSpace(ref)
		if ref == "" {
			return errnorm.Usage("invalid_request", "--checked-source requires a ref")
		}
		entry := map[string]any{"ref": ref}
		if note = strings.TrimSpace(note); note != "" {
			entry["note"] = note
		}
		p.CheckedSources = append(p.CheckedSources, entry)
	}
	return nil
}

// provenanceViolations mirrors core's bounds so preview reports them locally.
func (p askPresentation) provenanceViolations() []string {
	var out []string
	if len(p.CheckedSources) > 16 {
		out = append(out, fmt.Sprintf("checked_sources has %d entries; the limit is 16", len(p.CheckedSources)))
	}
	for i, source := range p.CheckedSources {
		ref, _ := source["ref"].(string)
		note, _ := source["note"].(string)
		if n := utf8.RuneCountInString(ref); strings.TrimSpace(ref) == "" || n > 200 {
			out = append(out, fmt.Sprintf("checked_sources[%d].ref must be 1 to 200 characters", i))
		}
		if utf8.RuneCountInString(note) > 200 {
			out = append(out, fmt.Sprintf("checked_sources[%d].note is over 200 characters", i))
		}
	}
	if n := utf8.RuneCountInString(p.MissingContext); n > 500 {
		out = append(out, fmt.Sprintf("missing_context is %d characters; the limit is 500", n))
	}
	if p.Category != "" && p.Category != "human_decision" && p.Category != "ops_hygiene" {
		out = append(out, "category must be human_decision or ops_hygiene")
	}
	return out
}
