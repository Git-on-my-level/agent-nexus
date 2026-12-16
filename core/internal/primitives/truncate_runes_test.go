package primitives

import "testing"

// P5: stored subjects clip at a word boundary and never keep half a link.
func TestTruncateRunesKeepsWordsAndLinks(t *testing.T) {
	for _, tc := range []struct {
		in   string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"Restore reliable runs of the release loop", 30, "Restore reliable runs of the…"},
		{"[@Omi Control Release](mention://agent/00b186ff-42a6-4ec7-b2c4-1234)", 60, "@Omi Control Release…"},
		{"Ask [@Omi Control Release](mention://agent/00b186ff-42a6-4ec7-b2c4) now", 40, "Ask @Omi Control Release…"},
		{"Supercalifragilisticexpialidocious", 10, "Supercali…"},
	} {
		if got := truncateRunes(tc.in, tc.n); got != tc.want {
			t.Errorf("truncateRunes(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}
