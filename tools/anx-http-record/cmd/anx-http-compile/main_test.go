package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-tools-anx-http-record/internal/compiled"
)

func TestRunFlagValidationAndExitCodes(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	if code := run([]string{"--help"}, &stderr); code != 0 {
		t.Fatalf("--help exit code = %d, want 0", code)
	}

	stderr.Reset()
	if code := run(nil, &stderr); code != 2 {
		t.Fatalf("missing flags exit code = %d, want 2", code)
	}

	stderr.Reset()
	if code := run([]string{"--input", "a.jsonl", "--output", "b.json", "extra"}, &stderr); code != 2 || !strings.Contains(stderr.String(), "unexpected arguments") {
		t.Fatalf("extra arg exit code = %d stderr=%q, want 2", code, stderr.String())
	}

	stderr.Reset()
	if code := run([]string{"--input", filepath.Join(t.TempDir(), "missing.jsonl"), "--output", filepath.Join(t.TempDir(), "out.json")}, &stderr); code != 1 {
		t.Fatalf("missing input file exit code = %d, want 1", code)
	}
}

func TestRunCompilesRecordingToJSON(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "recording.jsonl")
	outputPath := filepath.Join(dir, "compiled.json")

	line := `{"seq":1,"method":"POST","path":"/topics","request_body_encoding":"json","request_body":"{\"topic\":{\"id\":\"alpha\"}}","status_code":201,"response_body_encoding":"json","response_body":"{\"topic\":{\"id\":\"topic_1\",\"thread_id\":\"thread_1\"}}"}` + "\n"
	if err := os.WriteFile(inputPath, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	if code := run([]string{"--input", inputPath, "--output", outputPath}, &stderr); code != 0 {
		t.Fatalf("run() exit code = %d, stderr=%s", code, stderr.String())
	}

	raw, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var got compiled.Run
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode compiled output: %v", err)
	}
	if len(got.Exchanges) != 1 || got.Exchanges[0].Path != "/topics" {
		t.Fatalf("unexpected compiled output: %+v", got)
	}
}
