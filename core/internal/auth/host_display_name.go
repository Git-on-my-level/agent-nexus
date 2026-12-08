package auth

import (
	"strings"
	"unicode/utf8"
)

// hostDisplayNameMaxRunes mirrors HostPatchRequest.display_name maxLength.
const hostDisplayNameMaxRunes = 120

// normalizeHostDisplayName trims a requested friendly machine name in place.
// An empty name restores the host slug, so a rename is always reversible. It
// reports false when the trimmed name is longer than the contract allows.
func normalizeHostDisplayName(display *string, slug string) bool {
	name := strings.TrimSpace(*display)
	if name == "" {
		name = slug
	}
	if utf8.RuneCountInString(name) > hostDisplayNameMaxRunes {
		return false
	}
	*display = name
	return true
}
