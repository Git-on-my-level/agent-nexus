package visualreport

import (
	"encoding/json"
	"os"
	"testing"
)

func linkReport(t *testing.T, link string) []byte {
	t.Helper()
	panel := panelExample("table")
	panel["data"] = exObj{"columns": exList{"Go to"}, "rows": exList{exObj{"cells": exList{exObj{"link": link, "label": "Open"}}, "source_ids": exList{}}}}
	return reportWithPanel(t, panel)
}

func TestInternalLinkCorpus(t *testing.T) {
	raw, err := os.ReadFile("../fixtures/visual-reports/internal-links.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Path  string
		Valid bool
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatal(err)
	}
	for _, tc := range cases {
		if SafeInternalPath(tc.Path) != tc.Valid {
			t.Errorf("SafeInternalPath(%q) != %v", tc.Path, tc.Valid)
		}
		if got := ValidateSnapshot(linkReport(t, tc.Path)); got.Valid != tc.Valid {
			t.Errorf("link cell %q valid=%v: %v", tc.Path, got.Valid, got.Errors)
		}
	}
}
