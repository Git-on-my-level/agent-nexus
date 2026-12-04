package resourceaccess

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestReferenceStartsMatchReleasedRegexp(t *testing.T) {
	random := rand.New(rand.NewSource(4))
	tokens := []string{
		"card", "card_revision", "DOCUMENT_REVIſION", "thread", "W A", "waKeup", "Topic", "doc",
		"event", "artifact", "board", "run", "inbox", "plan", "document", "carduck", "xcard",
		":", "_", "-", "\x00", "\xff", "!", "é", "ת", "\t\v\r\n", "\u00a0\u0085\u2007", " ", "123",
	}
	check := func(input string) {
		t.Helper()
		var got, want []referenceStart
		visitReferenceStarts(input, func(start referenceStart) bool {
			got = append(got, start)
			return true
		})
		for _, loc := range embeddedRefStart.FindAllStringSubmatchIndex(input, -1) {
			want = append(want, referenceStart{loc[0], loc[1], loc[2], loc[3]})
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%q: got %+v, want %+v", input, got, want)
		}
	}
	for _, token := range tokens {
		check(token + ": " + token + ":")
		check(strings.Repeat("x", 150) + token + ":")
		check(strings.Repeat("é", 72) + token + ":")
	}
	for i := 0; i < 3000; i++ {
		var text strings.Builder
		for j := 0; j < 30; j++ {
			text.WriteString(tokens[random.Intn(len(tokens))])
		}
		check(text.String())
	}
}
