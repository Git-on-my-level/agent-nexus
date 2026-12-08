package app

import (
	"encoding/json"
	"flag"
	"strings"

	"agent-nexus-cli/internal/errnorm"
)

// askQualityFlags carries the optional checklist and provenance fields.
type askQualityFlags struct {
	itemsFile, missing, category trackedString
	sources                      trackedStrings
}

func (q *askQualityFlags) register(fs *flag.FlagSet) {
	fs.Var(&q.itemsFile, "items-file", "JSON checklist: [{id,label,summary,impact,recommendation}]")
	fs.Var(&q.sources, "checked-source", "ref or ref=note the agent verified (repeatable)")
	fs.Var(&q.missing, "missing-context", "Facts the agent could not see, in one sentence")
	fs.Var(&q.category, "category", "human_decision or ops_hygiene")
}

func (q *askQualityFlags) merge(p *askPresentation, read func(string) ([]byte, error)) error {
	if q.itemsFile.set {
		raw, err := read(q.itemsFile.value)
		if err != nil {
			return err
		}
		var items []map[string]any
		if err := json.Unmarshal(raw, &items); err != nil {
			return errnorm.Usage("invalid_request", "--items-file must be a JSON array")
		}
		p.Items = items
	}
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
