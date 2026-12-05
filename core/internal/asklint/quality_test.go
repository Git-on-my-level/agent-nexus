package asklint

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"agent-nexus-core/internal/askpolicy"
)

func TestQualityWellFormedAskPasses(t *testing.T) {
	rules := askpolicy.Default()
	ask := Ask{
		Title:          "Approve the March vendor payment?",
		ReaderText:     "The March invoice is $1,200 and is due 2026-03-15.",
		Recommendation: "Pay the March invoice",
		Topic:          "spend",
	}
	result := Lint(rules, ask, Facts{}, Options{Now: time.Now()})
	for _, finding := range result.Findings {
		if finding.Code == "external_without_link" || finding.Code == "circular_recommendation" || finding.Code == "vague_plural" || finding.Code == "unchecked_sources" {
			t.Fatalf("well-formed ask flagged %s", finding.Code)
		}
	}
}

func TestQualityWarnDoesNotBlock(t *testing.T) {
	rules := askpolicy.Default()
	rules.Lint.Quality = askpolicy.Warn
	ask := Ask{Title: "See the PR", ReaderText: "See the PR", Recommendation: "Decide what you approve"}
	result := Lint(rules, ask, Facts{}, Options{Now: time.Now()})
	if result.Blocked {
		t.Fatal("warn quality blocked", result.Findings)
	}
}

func TestCallHook(t *testing.T) {
	hookAllowPrivate = true
	t.Cleanup(func() {
		hookAllowPrivate = false
		hookHTTPClient = nil
	})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"findings": []HookFinding{{Code: "missing_fact", Field: "situation", Message: "Name the customer."}}})
	}))
	defer srv.Close()
	hookHTTPClient = srv.Client()
	got := CallHook(context.Background(), askpolicy.Hook{URL: srv.URL, Mode: askpolicy.Enforce}, Ask{Title: "Approve?"})
	if len(got) != 1 || got[0].Code != "missing_fact" || got[0].Level != askpolicy.Enforce {
		t.Fatalf("%+v", got)
	}
	down := CallHook(context.Background(), askpolicy.Hook{URL: "https://127.0.0.1:1/hook", Mode: askpolicy.Enforce, TimeoutMS: 100}, Ask{})
	if len(down) != 1 || down[0].Code != "semantic_hook_unavailable" || down[0].Level == askpolicy.Enforce {
		t.Fatalf("unavailable = %+v", down)
	}
	if got := CallHook(context.Background(), askpolicy.Hook{}, Ask{}); got != nil {
		t.Fatal(got)
	}
}
