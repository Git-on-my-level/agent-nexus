package server

import "testing"

func TestValidateItemVerdicts(t *testing.T) {
	payload := map[string]any{"items": []any{map[string]any{"id": "pay-1"}, map[string]any{"id": "pay-2"}}}
	ok := []inboxItemVerdict{{ID: "pay-1", Verdict: "approve"}, {ID: "pay-2", Verdict: "hold", Note: "Wait for the invoice."}}
	if err := validateItemVerdicts(payload, ok); err != nil {
		t.Fatal(err)
	}
	if err := validateItemVerdicts(payload, nil); err != nil {
		t.Fatal(err)
	}
	if err := validateItemVerdicts(payload, []inboxItemVerdict{{ID: "pay-1", Verdict: "approve"}}); err == nil {
		t.Fatal("partial verdicts were accepted")
	}
	if err := validateItemVerdicts(map[string]any{}, ok); err == nil {
		t.Fatal("verdicts without a checklist were accepted")
	}
}
