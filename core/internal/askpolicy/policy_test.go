package askpolicy

import (
	"testing"
	"time"
)

func TestPolicyPresetAndValidation(t *testing.T) {
	now := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	p, err := Preset("solo-founder", now)
	if err != nil || p.Lint.Mode != Warn || p.Lint.EnforceAfter != "2026-12-23" || p.Rulings.AutoResolve != "off" {
		t.Fatalf("preset %+v: %v", p, err)
	}
	if p.Lint.Effective("possible_duplicate", p.Lint.Mode, now, "") != Warn ||
		p.Lint.Effective("possible_duplicate", p.Lint.Mode, now.AddDate(0, 0, 22), "") != Enforce ||
		p.Lint.Effective("missing_topic", p.Lint.Mode, now.AddDate(0, 0, 22), "") != Warn {
		t.Fatal("preset changes the wrong effective levels")
	}
	for _, raw := range []string{" ", "null", `{"lint":{"rules":{"invented":"warn"}}}`, `{"lint":{"enforce_after":"tomorrow"}}`, `{"ask":{"require":["by","by"]}}`,
		`{"ask":{"approval_topics":["Mixed Case"]}}`, `{"rulings":{"max_active_matchers":201}}`, `{"skips":{"mute_default":"14d"}}`} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestRelaxesMergePatch(t *testing.T) {
	before, _ := Preset("solo-founder", time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC))
	for _, tc := range []struct {
		key   string
		patch map[string]any
		want  bool
	}{
		{"raise cap", map[string]any{"ask": map[string]any{"max_words": 300}}, true},
		{"drop required", map[string]any{"ask": map[string]any{"require": []string{"topic"}}}, true},
		{"lower level", map[string]any{"lint": map[string]any{"rules": map[string]any{"possible_duplicate": "off"}}}, true},
		{"delay", map[string]any{"lint": map[string]any{"enforce_after": "2026-12-24"}}, true},
		{"auto answer", map[string]any{"rulings": map[string]any{"auto_resolve": "answer_reversible"}}, true},
		{"lower cap", map[string]any{"ask": map[string]any{"max_words": 200}}, false},
		{"tone", map[string]any{"ask": map[string]any{"tone": "terse"}}, false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			after, err := Merge(before, tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if got := Relaxes(before, after); got != tc.want {
				t.Fatalf("relaxes=%v", got)
			}
		})
	}
}
