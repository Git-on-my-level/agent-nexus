package asklint

import (
	"strings"
	"testing"
)

func TestStructured(t *testing.T) {
	for _, tc := range []struct {
		ask  Ask
		code string
	}{
		{Ask{Title: "  "}, "missing_title"},
		{Ask{Title: strings.Repeat("界", 151)}, "title_too_long"},
		{Ask{Title: "Question", Situation: strings.Repeat("界", 451)}, "situation_wall_of_text"},
		{Ask{Title: "ASK David (urgent)"}, "raw_directive_prefix"},
		{Ask{Title: "Question", Situation: " ASK David — choose"}, "raw_directive_prefix"},
		{Ask{Title: "Question", Body: "(A) Ship\n(B) Wait"}, "inline_options_in_prose"},
		{Ask{Title: "Question", Situation: "Options: ship or wait"}, "inline_options_in_prose"},
		{Ask{Title: "Question", Recommendation: strings.Repeat("界", 161)}, "recommendation_too_long"},
		{Ask{Title: "Question", OptionCount: 7}, "too_many_options"},
		{Ask{Title: "Question", Impact: "TBD"}, "placeholder_brief"},
		{Ask{Title: "Question", Approval: true}, "approval_brief_incomplete"},
		{Ask{Title: strings.Repeat("界", 150), Situation: strings.Repeat("界", 450), Recommendation: strings.Repeat("界", 160), OptionCount: 6}, ""},
		{Ask{Title: "Question", Situation: "First\n" + strings.Repeat("y", 451), Body: "Options: ship", OptionCount: 1}, ""},
		{Ask{Title: "Question", Situation: "• First • " + strings.Repeat("y", 451)}, ""},
	} {
		got := Structured(tc.ask)
		if tc.code == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].Code != tc.code || got[0].Field == "" || got[0].Message == "" || got[0].Fix["hint"] == nil {
			t.Errorf("expected %q, got %v", tc.code, got)
		}
	}
}
