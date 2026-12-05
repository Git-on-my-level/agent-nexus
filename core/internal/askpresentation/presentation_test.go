package askpresentation

import (
	"strings"
	"testing"
)

func TestValidateAdditiveAskPresentation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload map[string]any
		invalid bool
	}{
		{"legacy", map[string]any{"body": "Old ask"}, false},
		{"complete", map[string]any{"situation": "Plain words", "recommendation": map[string]any{"action": "Approve", "why": "Saves time", "future": "kept"}, "alternatives": []any{map[string]any{"action": "Wait", "consequence": "Slower"}}}, false},
		{"type", map[string]any{"situation": 123}, true},
		{"null", map[string]any{"impact": nil}, true},
		{"partial", map[string]any{"recommendation": map[string]any{"action": "Approve"}}, true},
		{"blank", map[string]any{"recommendation": map[string]any{"action": " ", "why": "Useful"}}, true},
		{"long", map[string]any{"details": strings.Repeat("界", 32001)}, true},
		{"alternatives type", map[string]any{"alternatives": "Wait"}, true},
		{"consequence", map[string]any{"alternatives": []any{map[string]any{"action": "Wait"}}}, true},
		{"cap", map[string]any{"alternatives": make([]any, 6)}, true},
		{"checklist", map[string]any{"items": []any{map[string]any{"id": "pay-1", "label": "Pay the vendor", "recommendation": "approve"}}}, false},
		{"checklist id", map[string]any{"items": []any{map[string]any{"id": "Pay 1", "label": "Pay"}}}, true},
		{"sources", map[string]any{"checked_sources": []any{map[string]any{"ref": "card:budget"}}, "missing_context": "The export is private."}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.payload)
			if (err != nil) != tc.invalid {
				t.Fatalf("%v", err)
			}
		})
	}
}
