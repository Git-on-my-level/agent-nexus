package asklint

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	keyPrefix  = regexp.MustCompile(`^(?:re-check|reminder|update):\s*`)
	workNumber = regexp.MustCompile(`(?:[a-z0-9_.-]+/[a-z0-9_.-]+#[0-9]+|#[0-9]+|\bpr\s+#?[0-9]+\b|\b[a-z][a-z0-9]*-[0-9]+\b|\b[0-9]+\b|\b[0-9a-f]{7,}\b)`)
)

// TitleKey reduces a title to comparable letters and digits and keeps numbers.
func TitleKey(title string) string {
	var key strings.Builder
	space := false
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && key.Len() > 0 {
				key.WriteByte(' ')
			}
			space = false
			key.WriteRune(r)
			continue
		}
		space = true
	}
	return key.String()
}

// AskKeyNoNum groups repeat titles whose issue number, count or SHA changed.
func AskKeyNoNum(title string) string {
	title = keyPrefix.ReplaceAllString(strings.ToLower(strings.TrimSpace(title)), "")
	title = workNumber.ReplaceAllString(title, " # ")
	return strings.Join(strings.FieldsFunc(title, func(r rune) bool {
		return r != '#' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}
