package server

import "testing"

func TestParseBriefRollup(t *testing.T) {
	summary, ok := parseBriefRollup([]string{"summary"})
	if !ok || !summary {
		t.Fatalf("summary: %v %v", summary, ok)
	}
	summary, ok = parseBriefRollup([]string{"full"})
	if !ok || summary {
		t.Fatalf("full: %v %v", summary, ok)
	}
	for _, values := range [][]string{nil, {}, {"other"}, {"full", "summary"}, {""}} {
		if _, ok := parseBriefRollup(values); ok {
			t.Fatalf("accepted %q", values)
		}
	}
}
