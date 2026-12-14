package visualreport

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// ReviewDeadline resolves dates at midnight UTC and durations relative to the
// authored timestamp. Resolution never uses the reader's clock.
func ReviewDeadline(value string, authored time.Time) (time.Time, error) {
	if at, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return at.UTC(), nil
	}
	if at, err := time.Parse("2006-01-02", value); err == nil {
		return at, nil
	}
	if d, err := SeriesRange(value); err == nil {
		return authored.Add(d), nil
	}
	return time.Time{}, fmt.Errorf("review_by must be a UTC date, zoned timestamp or positive bounded duration")
}

func (v *validator) review(panel map[string]any, path string, generated any) {
	authored, _ := panel["authored_at"].(string)
	if raw, exists := panel["authored_at"]; exists {
		v.timestamp(raw, path+".authored_at", false)
	}
	if authored == "" {
		authored, _ = generated.(string)
	}
	base, _ := time.Parse(time.RFC3339Nano, authored)
	raw, exists := panel["review_by"]
	live := IsLive(fmt.Sprint(panel["type"])) || panel["source"] != nil
	if !exists {
		if !live && panel["authored_at"] != nil {
			v.add(path+".review_by", "is required for authored panels with authored_at")
		}
		return
	}
	value, ok := raw.(string)
	due, err := ReviewDeadline(value, base)
	if !ok || err != nil {
		v.add(path+".review_by", "must be a UTC date, zoned timestamp or positive bounded duration")
		return
	}
	if !base.IsZero() && !due.After(base) {
		v.add(path+".review_by", "must be after authored_at")
	}
}

// ValidateWrite rejects explicitly expired deadlines on newly created reports.
func ValidateWrite(content []byte, now time.Time) Result {
	return validateWrite(content, nil, now)
}

// ValidateRevision permits retaining an existing expired deadline. The panel's
// identity and authorship, and its resolved deadline, must remain unchanged.
// Content elsewhere in the report can be revised without renewing every panel.
func ValidateRevision(content, previous []byte, now time.Time) Result {
	return validateWrite(content, previous, now)
}

type reviewDeadlineKey struct{ Author, AuthoredAt, ReviewBy string }

func explicitDeadlines(result Result) map[string]reviewDeadlineKey {
	deadlines := map[string]reviewDeadlineKey{}
	if !result.Valid {
		return deadlines
	}
	root := result.Report.(map[string]any)
	for _, raw := range root["panels"].([]any) {
		panel := raw.(map[string]any)
		if _, explicit := panel["review_by"].(string); !explicit {
			continue
		}
		authored, _ := panel["authored_at"].(string)
		if authored == "" {
			authored, _ = root["generated_at"].(string)
		}
		base, _ := time.Parse(time.RFC3339Nano, authored)
		due, _ := ReviewDeadline(panel["review_by"].(string), base)
		id, _ := panel["id"].(string)
		author, _ := panel["author"].(string)
		deadlines[id] = reviewDeadlineKey{Author: author, AuthoredAt: base.UTC().Format(time.RFC3339Nano), ReviewBy: due.UTC().Format(time.RFC3339Nano)}
	}
	return deadlines
}

func validateWrite(content, previous []byte, now time.Time) Result {
	result := Validate(content)
	if !result.Valid {
		return result
	}
	root := result.Report.(map[string]any)
	existing := explicitDeadlines(Validate(previous))
	deadlines := explicitDeadlines(result)
	for i, raw := range root["panels"].([]any) {
		panel := raw.(map[string]any)
		if _, exists := panel["review_by"].(string); !exists {
			continue
		}
		id, _ := panel["id"].(string)
		deadline := deadlines[id]
		if old, exists := existing[id]; exists && old == deadline {
			continue
		}
		due, _ := time.Parse(time.RFC3339Nano, deadline.ReviewBy)
		if due.Before(now) && len(result.Errors) < MaxErrors {
			result.Errors = append(result.Errors, fmt.Sprintf("panels[%d].review_by: must not be in the past at write time", i))
		}
	}
	result.Valid = len(result.Errors) == 0
	return result
}

// statusWords are the words that mark text as a status claim. Matching is by
// whole word (plurals included), so "statement", "estate", "restated" and
// "multiphase" do not count. A camelCase boundary also separates words.
var (
	tableStatusWords   = wordPattern("status", "state", "phase")
	calloutStatusWords = wordPattern("status", "state", "progress", "blocked")
	camelBoundary      = regexp.MustCompile(`(\p{Ll})(\p{Lu})`)
)

func wordPattern(words ...string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:` + strings.Join(words, "|") + `)(?:e?s)?(?:$|[^\p{L}])`)
}

func mentions(pattern *regexp.Regexp, text string) bool {
	return pattern.MatchString(camelBoundary.ReplaceAllString(text, "$1 $2"))
}

// Warnings nudge authors toward computed status without rejecting narrative.
// They target hand-written status claims, so a verified panel that cites its
// evidence is exempt: it is a sourced measurement, not an assertion.
func Warnings(content []byte) []string {
	result := Validate(content)
	if !result.Valid {
		return nil
	}
	warnings := []string{}
	for _, raw := range result.Report.(map[string]any)["panels"].([]any) {
		panel := raw.(map[string]any)
		kind, _ := panel["type"].(string)
		if IsLive(kind) || panel["source"] != nil {
			continue
		}
		if panel["provenance"] == "verified" && len(slice(panel["source_ids"])) > 0 {
			continue
		}
		alternative := ""
		data, _ := panel["data"].(map[string]any)
		switch kind {
		case "milestone-timeline":
			alternative = "live-timeline with an adapter-fed series, or live-initiatives for plan milestones"
		case "evidence-table", "table":
			for _, col := range slice(data["columns"]) {
				if mentions(tableStatusWords, fmt.Sprint(col)) {
					alternative = "live-cards"
				}
			}
		case "callout":
			text := fmt.Sprint(panel["title"]) + " " + fmt.Sprint(data["label"]) + " " + fmt.Sprint(data["text"])
			if mentions(calloutStatusWords, text) || data["tone"] == "warning" || data["tone"] == "critical" || data["tone"] == "success" {
				alternative = "live-initiatives or live-asks"
			}
		}
		if alternative != "" {
			warnings = append(warnings, fmt.Sprintf("Panel %s is authored status; use %s. If live data is missing, file sync work instead of maintaining status by hand.", panel["id"], alternative))
		}
	}
	return warnings
}

func slice(raw any) []any { items, _ := raw.([]any); return items }
