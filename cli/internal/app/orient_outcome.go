package app

import (
	"fmt"
	"strconv"
	"strings"
)

// orientUpkeepView accepts the retired upkeep flag for compatibility.
func orientUpkeepView(args []string) bool {
	for _, arg := range args {
		if arg == "--upkeep" || arg == "--upkeep=true" {
			return true
		}
	}
	return false
}

// orientReturned prints the asks someone else closed for this agent, with the
// reason, so it learns that a question was retired and why.
func orientReturned(brief map[string]any) string {
	var b strings.Builder
	for _, raw := range asSlice(brief["returned_to_you"]) {
		item := asMap(raw)
		by := asMap(item["returned_by"])
		line := fmt.Sprintf("returned to you:  %s %q by %s", anyString(item["event_ref"]), anyString(item["title"]), firstNonEmpty(anyString(by["display"]), anyString(by["id"]), "someone"))
		if reason := strings.TrimSpace(anyString(item["reason"])); reason != "" {
			line += ": " + truncateRunes(reason, 200)
		}
		b.WriteString(line + "\n")
		if argv := stringList(item["undo_argv"]); len(argv) > 0 {
			fmt.Fprintf(&b, "next %s\n", strings.Join(argv, " "))
		}
	}
	return b.String()
}

// orientMeasure appends the number an initiative is judged by, as
// " · Monthly churn 12.4% → 10% (was 13.1%)", or says that nothing reads it.
func orientMeasure(item map[string]any) string {
	measure := asMap(item["measure"])
	if measure == nil {
		return ""
	}
	unit := anyString(measure["unit"])
	number := func(v any) string {
		f, ok := v.(float64)
		if !ok {
			return ""
		}
		text := strconv.FormatFloat(f, 'f', -1, 64)
		if unit == "%" || len(unit) == 1 {
			return text + unit
		}
		if unit != "" {
			return text + " " + unit
		}
		return text
	}
	label, target := anyString(measure["label"]), number(measure["target"])
	latest := number(measure["latest"])
	if latest == "" {
		// Say the one command that would produce a reading.
		hint := "link a series: anx work measure " + anyString(item["ref"]) + " --series series:<name>"
		if series := strings.TrimPrefix(anyString(measure["series_ref"]), "series:"); series != "" {
			hint = "publish it: anx series push " + strings.SplitN(series, "?", 2)[0] + " <value>"
		}
		return fmt.Sprintf(" · %s: no reading (target %s) · %s", label, target, hint)
	}
	out := fmt.Sprintf(" · %s %s → %s", label, latest, target)
	if previous := number(measure["previous"]); previous != "" && previous != latest {
		out += " (was " + previous + ")"
	}
	if age := briefSeconds(measure["age_seconds"]); age > 0 {
		out += " · read " + compactDuration(age) + " ago"
	}
	return out
}
