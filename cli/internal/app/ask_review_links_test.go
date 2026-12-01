package app

import (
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
	remote := asMap(assertEnvelopeError(t, raw)["error"])
	if remote["code"] != reviewlinks.RequiredCode || remote["message"] != reviewlinks.RequiredMessage {
		t.Fatalf("lint mismatch: %s", raw)
	}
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
		assertEnvelopeOK(t, raw)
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
