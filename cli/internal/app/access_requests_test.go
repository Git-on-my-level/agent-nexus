package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestAccessRequestUsageErrorsBeforeHostEnrollment(t *testing.T) {
	for _, args := range [][]string{
		{"auth", "access-requests"},
		{"auth", "access-requests", "request", "--reason", "Need administration"},
		{"auth", "access-requests", "request", "--grant", "auth-admin"},
		{"auth", "access-requests", "request", "--grant", "auth-admin", "--reason", "Need administration", "--principal-id", "other"},
		{"auth", "access-requests", "approve"},
		{"auth", "access-requests", "request", "--grant", "asks.made-up", "--reason", "Unknown grant"},
		{"auth", "access-requests", "request", "--grant", "", "--reason", "Empty grant"},
		{"auth", "access-requests", "deny"},
		{"auth", "access-requests", "deny", "req-1", "--color", "blue"},
		{"auth", "access-requests", "deny", "req-1", "extra"},
		{"auth", "access-requests", "list", "--grant", "auth-admin"},
		{"auth", "access-requests", "unknown"},
		{"inbox", "summary", "--limit", "nope"},
		{"inbox", "summary", "--limit", "51"},
		{"inbox", "summary", "extra"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			app := newTestApp(t)
			home := t.TempDir()
			app.UserHomeDir = func() (string, error) { return home, nil }
			app.Getenv = func(string) string { return "" }
			var out, stderr bytes.Buffer
			app.Stdout, app.Stderr = &out, errorsTo(&out, &stderr)
			if code := app.Run(append([]string{"--json"}, args...)); code != 2 {
				t.Fatalf("usage exit=%d stdout=%s stderr=%s", code, out.String(), stderr.String())
			}
			var envelope map[string]any
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope["ok"] != false || asMap(envelope["error"])["next"] == "" {
				t.Fatalf("wrong usage envelope: %#v", envelope)
			}
		})
	}
}

func TestAccessRequestParsesRepeatedGrantsAndDenyReason(t *testing.T) {
	_, method, path, body, err := parseAccessRequestCommand([]string{"request", "--grant", "asks.triage", "--grant", "asks.answer_under_ruling", "--reason", " Nightly sweep "})
	if err != nil || method != "POST" || path != "/auth/access-requests" {
		t.Fatalf("request: %s %s %v", method, path, err)
	}
	got := body.(map[string]any)
	if strings.Join(got["grants"].([]string), ",") != "asks.triage,asks.answer_under_ruling" || got["reason"] != "Nightly sweep" {
		t.Fatalf("request body: %#v", got)
	}
	// The older auth-admin spelling still parses; core stores access.admin.
	if _, _, _, body, err = parseAccessRequestCommand([]string{"request", "--grant", "auth-admin", "--reason", "Enroll"}); err != nil || strings.Join(body.(map[string]any)["grants"].([]string), ",") != "auth-admin" {
		t.Fatalf("alias: %#v %v", body, err)
	}
	_, method, path, body, err = parseAccessRequestCommand([]string{"deny", "req-1", "--reason", "Use the release bot"})
	if err != nil || method != "POST" || path != "/auth/access-requests/req-1/deny" || body.(map[string]any)["reason"] != "Use the release bot" {
		t.Fatalf("deny: %s %s %#v %v", method, path, body, err)
	}
	if _, _, _, body, err = parseAccessRequestCommand([]string{"deny", "req-1"}); err != nil || body != nil {
		t.Fatalf("deny without reason sends no body: %#v %v", body, err)
	}
}

func TestInboxSummaryCountOnlyUsage(t *testing.T) {
	name, err := preflightConfigIndependentUsage([]string{"inbox", "summary", "--limit", "0"})
	if err != nil || name != "inbox summary" {
		t.Fatalf("count-only preflight: name=%q err=%v", name, err)
	}
	limit, err := parseInboxSummary([]string{"--limit", "0"})
	if err != nil || limit != 0 {
		t.Fatalf("count-only parse: limit=%d err=%v", limit, err)
	}
}
