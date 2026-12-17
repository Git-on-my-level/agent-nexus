package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func askShapeDryRunPayload(t *testing.T, raw string) map[string]any {
	t.Helper()
	envelope := assertEnvelopeOK(t, raw)
	body := asMap(asMap(asMap(envelope["result"])["body"])["event"])
	if body == nil {
		t.Fatalf("dry run has no event: %s", raw)
	}
	return asMap(body["payload"])
}

// --approval with one concrete action files a two-option approval, and
// --subject-key rides on the payload. Neither field appears unless asked.
func TestAskApprovalAndSubjectKeyFlags(t *testing.T) {
	dir := t.TempDir()
	base := []string{"--json", "ask", "Approve merging the billing fix?", "--subject-ref", "card:billing", "--thread-id", "thr1",
		"--situation", "Checkout fails for three percent of European cards since Monday's release.",
		"--impact", "About forty orders a day fail and refunds pile up until the fix ships.",
		"--recommend", "Merge the billing fix", "--why", "It reverts only the broken rounding and every check passed.", "--dry-run"}
	payload := askShapeDryRunPayload(t, runCLIForTest(t, dir, nil, nil, append(append([]string{}, base...), "--approval", "--subject-key", "github:pr:owner/repo#119")))
	if payload["kind"] != "approval" || payload["subject_key"] != "github:pr:owner/repo#119" {
		t.Fatalf("payload kind/key = %v/%v", payload["kind"], payload["subject_key"])
	}
	proposals := asSlice(payload["response_proposals"])
	if len(proposals) != 2 || proposals[1] != askApprovalDeclineOption {
		t.Fatalf("approval proposals = %v", proposals)
	}
	if alts := asSlice(payload["alternatives"]); len(alts) != 1 || asMap(alts[0])["action"] != askApprovalDeclineOption {
		t.Fatalf("approval alternatives = %v", payload["alternatives"])
	}
	// A caller's own alternative is kept; no decline is invented on top.
	payload = askShapeDryRunPayload(t, runCLIForTest(t, dir, nil, nil, append(append([]string{}, base...), "--approval", "--alt", "Ship a hotfix instead")))
	if proposals = asSlice(payload["response_proposals"]); len(proposals) != 2 || proposals[1] != "Ship a hotfix instead" {
		t.Fatalf("explicit alternative replaced: %v", proposals)
	}
	plain := askShapeDryRunPayload(t, runCLIForTest(t, dir, nil, nil, append(append([]string{}, base...), "--alt", "Wait a week")))
	if _, ok := plain["subject_key"]; ok || plain["kind"] != "ask" {
		t.Fatalf("plain ask changed shape: %v", plain)
	}
	for _, bad := range []string{"no-namespace", "github:pr:has space", "Upper:case"} {
		assertEnvelopeError(t, runCLIForTest(t, dir, nil, nil, append(append([]string{}, base...), "--subject-key", bad)))
	}
	assertEnvelopeError(t, runCLIForTest(t, dir, nil, nil, []string{"--json", "review", "Review it?", "--approval", "--dry-run"}))
}

func TestAskShapeFromFileFrontmatter(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "ask.md")
	doc := `---
title: Approve merging the billing fix?
subject_ref: card:billing
thread_id: thr1
subject_key: multica:SCA-9426
approval: true
situation: Checkout fails for three percent of European cards since Monday's release.
impact: About forty orders a day fail and refunds pile up until the fix ships.
recommendation:
  action: Merge the billing fix
  why: It reverts only the broken rounding and every check passed.
---
`
	if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := askShapeDryRunPayload(t, runCLIForTest(t, dir, nil, nil, []string{"--json", "ask", "--from-file", file, "--dry-run"}))
	if payload["kind"] != "approval" || payload["subject_key"] != "multica:SCA-9426" || len(asSlice(payload["response_proposals"])) != 2 {
		t.Fatalf("frontmatter shape lost: %v", payload)
	}
	raw := runCLIForTest(t, dir, nil, nil, []string{"--json", "ask", "--from-file", file, "--subject-key", "loop:x", "--dry-run"})
	if assertEnvelopeError(t, raw); !strings.Contains(raw, "frontmatter") {
		t.Fatalf("flag conflict not explained: %s", raw)
	}
}

func TestAskRetireBySubjectKey(t *testing.T) {
	t.Parallel()
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" || r.URL.Path != "/asks/retire" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"subject_key":"github:pr:owner/repo#119","retired":[],"skipped":[],"retired_count":0}`))
	}))
	defer server.Close()
	home := t.TempDir()
	writeDerivedAgentFixture(t, home, "agent-a", `{"agent":"agent-a","username":"agent.alpha","actor_id":"actor_curator","access_token":"token-a","access_token_expires_at":"2099-01-01T00:00:00Z"}`)
	args := []string{"--json", "--base-url", server.URL, "--as", "agent-a", "ask", "retire", "--subject-key", "github:pr:owner/repo#119", "--reason", "The pull request merged.", "--evidence", "https://github.com/owner/repo/pull/119"}
	assertEnvelopeOK(t, runCLIForTest(t, home, nil, nil, args))
	if body["subject_key"] != "github:pr:owner/repo#119" || body["reason"] != "The pull request merged." || !strings.HasPrefix(anyString(body["request_key"]), "ask-retire:") {
		t.Fatalf("retire body = %v", body)
	}
	for _, bad := range [][]string{
		{"ask", "retire", "event:ask-1", "--subject-key", "loop:x", "--reason", "r", "--evidence", "card:x"},
		{"ask", "retire", "--subject-key", "loop:x", "--undo"},
		{"ask", "retire", "--subject-key", "bad key", "--reason", "r", "--evidence", "card:x"},
	} {
		if _, err := parseAskRetirement(bad[2:]); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
}
