package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-reviewlinks"
)

func TestAskReviewLinksFlagsAndLint(t *testing.T) {
	dir := t.TempDir()
	args := []string{
		"--json", "ask", "Review the checkout preview?",
		"--subject-ref", "card:checkout", "--thread-id", "thr1",
		"--situation", "Checkout now shows the confirmation on the same screen.",
		"--impact", "People can tell whether their payment went through.",
		"--recommend", "Approve the preview.", "--why", "It shows the new flow.",
		"--alt", "Hold the release.", "--dry-run",
	}
	raw := runCLIForTest(t, dir, nil, nil, args)
	checkReviewLinkWarnings(t, assertEnvelopeOK(t, raw), 1)
	raw = runCLIForTest(t, dir, nil, nil, append(append([]string{}, args...),
		"--review-link", "Checkout preview=https://preview.example.org/build",
		"--review-link", "Checkout screenshot=https://example.org/checkout.png?raw=1",
	))
	assertEnvelopeOK(t, raw)
	for _, value := range []string{"review_links", "https://preview.example.org/build", "https://example.org/checkout.png?raw=1"} {
		if !strings.Contains(raw, value) {
			t.Fatalf("dry run missing %s: %s", value, raw)
		}
	}
	for _, flag := range []string{"--no-review-link", "--force"} {
		raw := runCLIForTest(t, dir, nil, nil, append(append([]string{}, args...), flag, "--reason", "The reviewer already has the private preview."))
		checkReviewLinkWarnings(t, assertEnvelopeOK(t, raw), 0)
		if !strings.Contains(raw, "review_links_waived") {
			t.Fatalf("%s did not record a waiver: %s", flag, raw)
		}
	}
	for _, extra := range [][]string{{"--no-review-link", "--reason", "Brief"}, {"--review-link", "Checkout=javascript:alert(1)", "--force", "--reason", "Authored this carefully."}} {
		raw = runCLIForTest(t, dir, nil, nil, append(append([]string{}, args...), extra...))
		assertEnvelopeError(t, raw)
	}
	if _, err := preflightConfigIndependentUsage([]string{"ask", "Review preview?", "--review-link"}); err == nil {
		t.Fatal("missing flag value was accepted")
	}
}

func checkReviewLinkWarnings(t *testing.T, envelope map[string]any, want int) {
	t.Helper()
	count := 0
	for _, raw := range asSlice(envelope["warnings"]) {
		if asMap(raw)["code"] == reviewlinks.RequiredCode {
			count++
		}
	}
	if count != want {
		t.Fatalf("warnings = %v, want %d review-link warnings", envelope["warnings"], want)
	}
}

type reviewLinkTestTransport func(*http.Request) (*http.Response, error)

func (transport reviewLinkTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return transport(r)
}

func TestAskReviewLinksServerPolicy(t *testing.T) {
	home := t.TempDir()
	review := []string{
		"review", "Review the checkout preview?", "--subject-ref", "card:checkout", "--thread-id", "thr1",
		"--situation", "The checkout preview shows the new confirmation.", "--impact", "Buyers can see their payment status.",
		"--recommend", "Approve", "--why", "The confirmation is easy to see.", "--alt", "Wait",
	}
	preview := runCLIForTest(t, home, nil, nil, append([]string{"--json"}, append(review, "--preview")...))
	lint := asMap(asMap(assertEnvelopeOK(t, preview)["result"])["lint"])
	if lint["valid"] != true || !strings.Contains(preview, reviewlinks.RequiredMessage) {
		t.Fatalf("preview did not report the missing link as a warning: %s", preview)
	}
	batchFile := askBatchFixture(t, `{"asks":[
		{"title":"Approve the preview?","subject_ref":"card:checkout","thread_id":"thr1","situation":"The new confirmation is ready.","impact":"Buyers can see payment status.","recommendation":{"action":"Yes","why":"The payment status is clear."},"recommend":"Yes"},
		{"title":"Keep the receipt text?","subject_ref":"card:checkout","thread_id":"thr1","situation":"The new receipt is ready.","impact":"Buyers receive a receipt.","recommendation":{"action":"No","why":"The text needs revision."},"recommend":"No"}
	]}`)
	batch := []string{"ask", "batch", "--from-file", batchFile, "--again", "--delivery", "none"}
	dryRun := runCLIForTest(t, home, nil, nil, append([]string{"--json"}, append(batch, "--dry-run")...))
	checkReviewLinkWarnings(t, assertEnvelopeOK(t, dryRun), 1)

	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	for _, command := range []struct {
		path string
		args []string
	}{
		{"/events", append(review, "--delivery", "none")},
		{"/asks/batch", batch},
	} {
		for _, mode := range []string{"warn", "off", "enforce"} {
			t.Run(command.path+"/"+mode, func(t *testing.T) {
				sent := 0
				http.DefaultTransport = reviewLinkTestTransport(func(r *http.Request) (*http.Response, error) {
					recorder := httptest.NewRecorder()
					recorder.Header().Set("Content-Type", "application/json")
					if r.Method == http.MethodGet && r.URL.Path == "/meta/handshake" {
						_, _ = recorder.WriteString("{}")
						return recorder.Result(), nil
					}
					sent++
					if r.Method != http.MethodPost || r.URL.Path != command.path {
						t.Fatalf("unexpected request %s %s", r.Method, r.URL)
					}
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					event := asMap(body["event"])
					response := map[string]any{"event": event}
					if command.path == "/asks/batch" {
						response = map[string]any{"batch_id": "test-batch", "events": body["asks"]}
					} else if asMap(event["payload"])["kind"] != "review" {
						t.Fatalf("review request payload = %v", event["payload"])
					}
					warning := map[string]any{"code": reviewlinks.RequiredCode, "message": reviewlinks.RequiredMessage}
					switch mode {
					case "enforce":
						recorder.WriteHeader(http.StatusUnprocessableEntity)
						response = map[string]any{"error": warning}
					case "warn":
						recorder.WriteHeader(http.StatusCreated)
						response["warnings"] = []map[string]any{warning}
					case "off":
						recorder.WriteHeader(http.StatusCreated)
					}
					if err := json.NewEncoder(recorder).Encode(response); err != nil {
						t.Fatal(err)
					}
					return recorder.Result(), nil
				})
				raw := runCLIForTest(t, home, nil, nil, append([]string{"--json", "--base-url", "https://review-policy.invalid"}, command.args...))
				if sent != 1 {
					t.Fatalf("sent %d requests, want 1: %s", sent, raw)
				}
				switch mode {
				case "enforce":
					err := asMap(assertEnvelopeError(t, raw)["error"])
					if err["code"] != reviewlinks.RequiredCode || err["message"] != reviewlinks.RequiredMessage {
						t.Fatalf("wrong server error: %s", raw)
					}
				case "warn":
					checkReviewLinkWarnings(t, assertEnvelopeOK(t, raw), 1)
				case "off":
					checkReviewLinkWarnings(t, assertEnvelopeOK(t, raw), 0)
				}
			})
		}
	}
}

func TestAskReviewLinksFrontmatter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ask.md")
	content := `---
title: "Review PR #18?"
situation: The receipt screen changed.
impact: Buyers get a clear confirmation.
recommendation:
  action: Accept the change.
  why: The confirmation is easier to see.
alternatives:
  - action: Wait until tomorrow.
    consequence: The old receipt stays in use.
review_links:
  - label: Receipt change
    url: https://github.com/example/checkout/pull/18
    kind: pr
---
The change in PR #18 keeps the receipt visible on return visits.
`
	writeAndPreview := func(source string) map[string]any {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		raw := runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "ask", "--from-file", path, "--preview"})
		return asMap(assertEnvelopeOK(t, raw)["result"])
	}
	result := writeAndPreview(content)
	if asMap(result["lint"])["valid"] != true || !strings.Contains(anyString(result["rendered"]), "Review\n\nReceipt change: https://github.com/example/checkout/pull/18") {
		t.Fatalf("preview = %#v", result)
	}
	result = writeAndPreview(strings.Replace(content, "    kind: pr", "    extra: invalid", 1))
	if asMap(result["lint"])["valid"] != false {
		t.Fatalf("unknown key was accepted: %#v", result)
	}
}
