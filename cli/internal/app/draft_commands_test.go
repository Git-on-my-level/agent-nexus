package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/profile"
)

func TestDraftCreateAggregatesEventValidationErrors(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	env := map[string]string{}
	raw := runCLIForTest(t, home, env, strings.NewReader(`{"event":{"thread_id":"thread_1","actor_id":"actor_1","type":"message_posted"}}`), []string{
		"--json",
		"--as", "agent-a",
		"draft", "create",
		"--command", "events.create",
	})
	payload := assertEnvelopeError(t, raw)
	errObj, _ := payload["error"].(map[string]any)
	if errObj == nil || errObj["code"] != "draft_validation_failed" {
		t.Fatalf("unexpected error payload: %#v", payload)
	}
	details, _ := errObj["details"].(map[string]any)
	rawErrors, _ := details["errors"].([]any)
	if len(rawErrors) < 3 {
		t.Fatalf("expected aggregated validation errors, got %#v", payload)
	}
	joined := make([]string, 0, len(rawErrors))
	for _, item := range rawErrors {
		joined = append(joined, anyStringValue(item))
	}
	joinedText := strings.Join(joined, "\n")
	for _, expected := range []string{"event.summary is required", "event.refs is required", "event.provenance is required"} {
		if !strings.Contains(joinedText, expected) {
			t.Fatalf("expected error %q in payload=%#v", expected, payload)
		}
	}
}

func TestResolveDraftIDFromInputRequiresExactID(t *testing.T) {
	t.Parallel()

	draftsDir := t.TempDir()
	const draftID = "draft_exact_123456"
	draftPath, err := draftPathForID(draftsDir, draftID)
	if err != nil {
		t.Fatalf("draft path: %v", err)
	}
	if err := saveDraftFile(draftPath, persistedDraft{DraftID: draftID, CommandID: "events.create"}); err != nil {
		t.Fatalf("save draft: %v", err)
	}

	resolved, err := resolveDraftIDFromInput(draftsDir, draftID)
	if err != nil {
		t.Fatalf("expected exact draft id to resolve: %v", err)
	}
	if resolved != draftID {
		t.Fatalf("expected draft id %q, got %q", draftID, resolved)
	}

	_, err = resolveDraftIDFromInput(draftsDir, "draft_exact")
	if err == nil {
		t.Fatal("expected draft id prefix to be rejected")
	}
	var normalized *errnorm.Error
	if !errors.As(err, &normalized) || normalized.Code != "draft_not_found" {
		t.Fatalf("expected draft_not_found for prefix input, got %v", err)
	}
}

func TestDraftCreateInterventionNeededRequiresAskPayloadFields(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	env := map[string]string{}
	raw := runCLIForTest(t, home, env, strings.NewReader(`{"event":{"type":"human_attention_requested","summary":"unblock me","refs":["topic:top_1"],"provenance":{"sources":["event:event_seed"]}}}`), []string{
		"--json",
		"--as", "agent-a",
		"draft", "create",
		"--command", "events.create",
	})
	payload := assertEnvelopeError(t, raw)
	errObj, _ := payload["error"].(map[string]any)
	if errObj == nil || errObj["code"] != "draft_validation_failed" {
		t.Fatalf("unexpected error payload: %#v", payload)
	}
	details, _ := errObj["details"].(map[string]any)
	rawErrors, _ := details["errors"].([]any)
	joined := make([]string, 0, len(rawErrors))
	for _, item := range rawErrors {
		joined = append(joined, anyStringValue(item))
	}
	joinedText := strings.Join(joined, "\n")
	if !strings.Contains(joinedText, `event.payload.kind is required for event.type="human_attention_requested"`) {
		t.Fatalf("expected ask payload validation in payload=%#v", payload)
	}
}

func TestDraftRejectsMaintenanceAndPreservesExistingFile(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	raw := runCLIForTest(t, home, nil, strings.NewReader(`{}`), []string{
		"--json", "--as", "agent-a", "draft", "create", "--command", "derived.rebuild",
	})
	if got := asMap(assertEnvelopeError(t, raw)["error"])["code"]; got != "invalid_request" {
		t.Fatalf("draft create error = %v", got)
	}
	a := newTestAppWithHome(home)
	dir, err := a.draftsDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const id = "draft_legacy_projection"
	path, err := draftPathForID(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveDraftFile(path, persistedDraft{DraftID: id, CommandID: "derived.rebuild"}); err != nil {
		t.Fatal(err)
	}
	raw = runCLIForTest(t, home, nil, nil, []string{"--json", "--as", "agent-a", "draft", "commit", id})
	if got := asMap(assertEnvelopeError(t, raw)["error"])["code"]; got != "draft_validation_failed" {
		t.Fatalf("draft commit error = %v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("legacy draft was lost: %v", err)
	}
}

func TestDraftCreateResolvesCLITokensToCommandID(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	env := map[string]string{}
	raw := runCLIForTest(t, home, env, strings.NewReader(`{"topic":{"title":"Alpha","summary":"seed","owner_refs":["thread:thread_1"],"document_refs":[],"board_refs":[],"related_refs":[],"provenance":{"sources":["event:event_seed"]}}}`), []string{
		"--json",
		"--as", "agent-a",
		"draft", "create",
		"--command", "topics create",
	})
	payload := assertEnvelopeOK(t, raw)
	data, _ := payload["result"].(map[string]any)
	if strings.TrimSpace(anyStringValue(data["command_id"])) != "topics.create" {
		t.Fatalf("unexpected command resolution payload: %#v", payload)
	}
}

func TestDraftCreateHelpWithCommandShowsTargetSchema(t *testing.T) {
	t.Parallel()
	runDraftCreateHelpWithCommand(t, t.TempDir())
}

func runDraftCreateHelpWithCommand(t *testing.T, home string) {
	t.Helper()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cli := newTestAppWithHome(home)
	cli.Stdout = stdout
	cli.Stderr = stderr
	cli.Stdin = strings.NewReader("")
	cli.StdinIsTTY = func() bool { return true }
	cli.ReadFile = func(path string) ([]byte, error) {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
	}

	exitCode := cli.Run([]string{"draft", "create", "--command", "events.create", "--help"})
	if exitCode != 0 {
		t.Fatalf("unexpected exit code: %d stderr=%s stdout=%s", exitCode, stderr.String(), stdout.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "Target command: events.create") {
		t.Fatalf("expected target command help output=%s", output)
	}
	if !strings.Contains(output, "Inputs:") {
		t.Fatalf("expected input block in draft create help output=%s", output)
	}
	if !strings.Contains(output, "card_created") {
		t.Fatalf("expected enum values in draft create help output=%s", output)
	}
	if !strings.Contains(output, "Communication: direct communication or important non-structured information") {
		t.Fatalf("expected communication group hint in draft create help output=%s", output)
	}
}

func TestDraftCreateTreatsHelpAsFlagValue(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	env := map[string]string{}

	fromFile := filepath.Join(t.TempDir(), "help")
	body := `{"topic":{"title":"Alpha","summary":"seed","owner_refs":["thread:thread_1"],"document_refs":[],"board_refs":[],"related_refs":[],"provenance":{"sources":["event:event_seed"]}}}`
	if err := os.WriteFile(fromFile, []byte(body), 0o600); err != nil {
		t.Fatalf("write from-file body: %v", err)
	}

	raw := runCLIForTest(t, home, env, nil, []string{
		"--json",
		"--as", "agent-a",
		"draft", "create",
		"--command", "topics.create",
		"--from-file", fromFile,
		"--draft-id", "help",
	})
	payload := assertEnvelopeOK(t, raw)
	data, _ := payload["result"].(map[string]any)
	if strings.TrimSpace(anyStringValue(data["draft_id"])) != "help" {
		t.Fatalf("expected draft id=help payload=%#v", payload)
	}
}

func TestValidateDraftBodySupportsInboxRespond(t *testing.T) {
	t.Parallel()

	errors := validateDraftBody("inbox.respond", map[string]any{
		"actor_id":      "actor_1",
		"inbox_item_id": "inbox:ask:thread_1:none:event_1",
		"response_text": "Approved.",
		"outcome":       "approved",
	})
	if len(errors) != 0 {
		t.Fatalf("expected inbox.respond draft validation to pass, got %#v", errors)
	}
	invalid := validateDraftBody("inbox.respond", map[string]any{
		"inbox_item_id": "inbox:ask:thread_1:none:event_1",
		"response_text": "Approved.",
		"outcome":       "maybe",
	})
	if len(invalid) != 1 || !strings.Contains(invalid[0], "outcome must be") {
		t.Fatalf("expected invalid outcome, got %#v", invalid)
	}
}

func anyStringValue(raw any) string {
	text, _ := raw.(string)
	return strings.TrimSpace(text)
}

func TestDraftListStableJSON(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	draftsDir := profile.DraftsDir(home)
	if err := os.MkdirAll(draftsDir, 0o700); err != nil {
		t.Fatalf("mkdir drafts: %v", err)
	}
	draft := persistedDraft{
		Version:   1,
		DraftID:   "draft-test",
		CommandID: "topics.create",
		Agent:     "agent-a",
		BaseURL:   "http://127.0.0.1:8000",
		Body:      map[string]any{"topic": map[string]any{"title": "Alpha"}},
		CreatedAt: "2026-03-05T00:00:00Z",
		UpdatedAt: "2026-03-05T00:00:00Z",
	}
	encoded, err := json.Marshal(draft)
	if err != nil {
		t.Fatalf("marshal draft: %v", err)
	}
	if err := os.WriteFile(filepath.Join(draftsDir, "draft-test.json"), encoded, 0o600); err != nil {
		t.Fatalf("write draft: %v", err)
	}

	env := map[string]string{}
	raw := runCLIForTest(t, home, env, nil, []string{"--json", "--as", "agent-a", "draft", "list"})
	payload := assertEnvelopeOK(t, raw)
	data, _ := payload["result"].(map[string]any)
	drafts, _ := data["drafts"].([]any)
	if len(drafts) != 1 {
		t.Fatalf("unexpected drafts payload: %#v", payload)
	}
}
