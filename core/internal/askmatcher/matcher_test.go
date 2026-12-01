package askmatcher

import (
	"strings"
	"testing"
	"time"
)

func TestMatcherCompileAndBounds(t *testing.T) {
	spec := Spec{Predicates: []Predicate{{Field: "topic", Op: "eq", Value: "workflow-edit"}}, Regex: "(?i)publish", RegexField: "text"}
	m, err := Compile(spec)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text, topic string
		match       bool
	}{
		{"Publish now", "workflow-edit", true},
		{"Publish now", "other", false},
		{strings.Repeat("世", 4000) + "publish", "workflow-edit", false},
		{strings.Repeat("世", 3993) + "publish", "workflow-edit", true},
	} {
		if got := m.Matches(View{Text: tc.text, Topic: tc.topic}); got != tc.match {
			t.Errorf("matched=%v want %v", got, tc.match)
		}
	}
	for _, pattern := range []string{strings.Repeat("x", 201), "(a{1000}){1000}", "(ab){900}", "(?U)unapproved", "(?=pcresyntax)"} {
		bad := spec
		bad.Regex = pattern
		if _, err := Compile(bad); err == nil {
			t.Errorf("accepted regex %q", pattern)
		}
	}
	for _, bad := range []Spec{{Regex: "publish"}, {Predicates: []Predicate{{Field: "source", Op: "eq", Value: "unsupported"}}}, {Predicates: spec.Predicates, Effect: "answer", Answer: "Merge"}} {
		if _, err := Compile(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	m, err = Compile(Spec{Predicates: spec.Predicates, Effect: "tell", ExpiresAt: time.Now().UTC().AddDate(0, 0, 181).Format(time.RFC3339)})
	if err != nil || m.ValidateProposal(time.Now()) == nil {
		t.Fatalf("expiration validation: %v", err)
	}
}
