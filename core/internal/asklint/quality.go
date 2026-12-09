package asklint

import (
	"regexp"
	"strconv"
	"strings"

	"agent-nexus-core/internal/askpolicy"
)

// Deterministic stranger-test rules. They name the missing fact and the
// field to change. They do not grade prose with a model. Their base level is
// lint.quality (warn unless the workspace opts in to enforce).
var (
	externalPointer = regexp.MustCompile(`(?i)\b(?:linked from|described in|see attached|the private (?:review )?material|private review material|as described in|see the (?:issue|pr|pull request|doc|document)|in the attached|the pull request)\b|\bthe PR\b`)
	circularAction  = regexp.MustCompile(`(?i)\b(?:decide what you (?:approve|want)|specify the approved scope|review and decide|authorize (?:the |what )?you approve|authorize the mitigations you approve|after private review|choose what you (?:want|approve)|let me know what you think|up to you|please decide)\b`)
	vaguePlural     = regexp.MustCompile(`(?i)\b(two|three|four|five|six|seven|eight|nine|ten|\d+)\s+(payments?|failures?|transactions?|errors?|items?|fixes|mitigations?)\b`)
	moneyAmount     = regexp.MustCompile(`\$\d[\d,]*(?:\.\d+)?`)
	itemID          = regexp.MustCompile(`\b(?:[A-Z][A-Z0-9]*-\d+|#\d+)\b`)
	isoDate         = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
)

var numberWords = map[string]int{
	"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

func addQuality(add func(Finding, bool), r askpolicy.Rules, a Ask) {
	text := strings.Join([]string{a.Title, a.ReaderText, a.Body, a.Details}, "\n")
	add(Finding{
		Code: "external_without_link", Field: "review_links",
		Message: "This ask points at material that is not on the card. Add review_links or delete the pointer.",
		Fix:     map[string]any{"add": map[string]any{"review_links": []map[string]string{{"label": "<text>", "url": "<https://…>"}}}},
	}, !a.ReviewWaived && len(a.Links) == 0 && externalPointer.MatchString(text))
	add(Finding{
		Code: "circular_recommendation", Field: "recommendation.action",
		Message: "Name one concrete action and a real alternative. Do not tell the reader to decide.",
		Fix:     map[string]any{"set": map[string]string{"recommendation.action": "<concrete action>"}},
	}, circularAction.MatchString(a.Recommendation) || circularAction.MatchString(a.ReaderText))
	needed, have := vaguePluralGap(text)
	add(Finding{
		Code: "vague_plural", Field: "situation",
		Message: "Name each item (id, amount, or date), or set missing_context if you cannot read them.",
		Fix:     map[string]any{"set": map[string]string{"missing_context": "<what you could not read and why>"}},
	}, needed > 0 && have < needed && strings.TrimSpace(a.MissingContext) == "")
	add(Finding{
		Code: "unchecked_sources", Field: "checked_sources",
		Message: "List what you read in checked_sources, or set missing_context if you could not.",
		Fix:     map[string]any{"set": map[string]string{"checked_sources": "<ref you read>"}},
	}, r.Ask.Provenance == "require" && a.CheckedSources == 0 && strings.TrimSpace(a.MissingContext) == "" &&
		(a.Subject != "" || len(a.Links) > 0))
}

func vaguePluralGap(text string) (needed, have int) {
	for _, match := range vaguePlural.FindAllStringSubmatch(text, -1) {
		n := numberWords[strings.ToLower(match[1])]
		if n == 0 {
			n, _ = strconv.Atoi(match[1])
		}
		if n > needed {
			needed = n
		}
	}
	if needed < 2 {
		return 0, 0
	}
	// Compare against the strongest single identifier class rather than summing
	// across classes, so "INV-101 for $50" (one item with an ID and an amount)
	// cannot satisfy a plural count of two.
	have = max(
		len(moneyAmount.FindAllString(text, -1)),
		len(itemID.FindAllString(text, -1)),
		len(isoDate.FindAllString(text, -1)),
	)
	return needed, have
}
