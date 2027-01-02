package desk

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxChecklistItems = 20

// ChecklistItem is one line of an ask that gets its own verdict.
type ChecklistItem struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Detail      string `json:"detail,omitempty"`
	Consequence string `json:"consequence,omitempty"`
	Recommended string `json:"recommended,omitempty"`
}

func validVerdict(v string) bool { return v == "approve" || v == "reject" || v == "defer" }

func checklistProblems(items []ChecklistItem) (out []string) {
	if len(items) > maxChecklistItems {
		return []string{fmt.Sprintf("items: at most %d per ask", maxChecklistItems)}
	}
	seen := map[string]bool{}
	for i, item := range items {
		problem := func(field, text string) { out = append(out, fmt.Sprintf("items[%d].%s: %s", i, field, text)) }
		switch {
		case strings.TrimSpace(item.ID) == "":
			problem("id", "required")
		case seen[item.ID]:
			problem("id", "must be unique")
		}
		seen[item.ID] = true
		if strings.TrimSpace(item.Label) == "" {
			problem("label", "required")
		}
		for _, f := range []struct {
			name, value string
			max         int
		}{{"label", item.Label, 140}, {"detail", item.Detail, 400}, {"consequence", item.Consequence, 200}} {
			if utf8.RuneCountInString(f.value) > f.max {
				problem(f.name, fmt.Sprintf("at most %d characters", f.max))
			}
		}
		if item.Recommended != "" && !validVerdict(item.Recommended) {
			problem("recommended", "must be one of approve, reject, defer")
		}
	}
	return
}

// checkVerdicts requires one verdict for every item, so nothing is skipped
// silently, and returns the canonical answer text in checklist order.
func checkVerdicts(items []ChecklistItem, verdicts map[string]string) (string, error) {
	var problems []string
	if len(items) == 0 {
		problems = append(problems, "item_verdicts: this ask has no checklist")
	}
	groups := map[string][]string{}
	known := map[string]bool{}
	for _, item := range items {
		known[item.ID] = true
		v, ok := verdicts[item.ID]
		if !ok {
			problems = append(problems, fmt.Sprintf("item_verdicts: %q has no verdict", item.ID))
		} else if !validVerdict(v) {
			problems = append(problems, fmt.Sprintf("item_verdicts: %q must be one of approve, reject, defer", item.ID))
		}
		groups[v] = append(groups[v], item.ID)
	}
	for _, id := range slices.Sorted(maps.Keys(verdicts)) {
		if !known[id] && len(items) > 0 {
			problems = append(problems, fmt.Sprintf("item_verdicts: %q is not an item of this ask", id))
		}
	}
	if len(problems) > 0 {
		return "", &ValidationError{Details: problems}
	}
	text := fmt.Sprintf("Approved %d/%d", len(groups["approve"]), len(items))
	if ids := groups["approve"]; len(ids) > 0 {
		text += ": " + strings.Join(ids, ", ")
	}
	if ids := groups["reject"]; len(ids) > 0 {
		text += "; Rejected: " + strings.Join(ids, ", ")
	}
	if ids := groups["defer"]; len(ids) > 0 {
		text += "; Deferred: " + strings.Join(ids, ", ")
	}
	return text, nil
}
