package visualreport

import (
	"regexp"
	"strings"
)

// internalPathPattern bounds a same-origin ANX destination. Each root must end
// at a segment boundary, so /inboxes and /dashboards-old are not ANX paths.
// Keep it identical to INTERNAL_PATH in web-ui/src/lib/internalLinks.js.
var internalPathPattern = regexp.MustCompile(`^(?:/hosted/o/|(?:/hosted/inbox|/hosted/dashboards|/inbox|/dashboards)(?:[/?#]|$))[\x21-\x7e]*$`)

var malformedEscape = regexp.MustCompile(`%(?:$|[^0-9A-Fa-f]|[0-9A-Fa-f](?:$|[^0-9A-Fa-f]))`)

// SafeInternalPath reports whether value is a relative path to an ANX inbox or
// dashboard on the reader's own origin. Browsers treat %2e as a dot segment, so
// encoded dots are rejected together with literal parent segments.
func SafeInternalPath(value string) bool {
	return len(value) <= 2048 && internalPathPattern.MatchString(value) &&
		!strings.Contains(value, "//") && !strings.Contains(value, "..") && !strings.Contains(value, `\`) &&
		!strings.Contains(strings.ToLower(value), "%2e") && !malformedEscape.MatchString(value)
}

func safeCellLink(value any) bool {
	s, ok := value.(string)
	return ok && (SafeInternalPath(s) || safeHTTPSURL(s))
}
