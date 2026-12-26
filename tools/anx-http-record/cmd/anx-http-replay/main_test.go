package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if code := run([]string{"--input", "in.json", "--base-url", "http://127.0.0.1:1", "extra"}, &stderr); code != 2 || !strings.Contains(stderr.String(), "unexpected arguments") {
		t.Fatalf("extra arg exit code = %d stderr=%q, want 2", code, stderr.String())
	}

	stderr.Reset()
	if code := run([]string{"--input", filepath.Join(t.TempDir(), "missing.json"), "--base-url", "http://127.0.0.1:1"}, &stderr); code != 1 {
		t.Fatalf("missing file exit code = %d, want 1", code)
	}
}

func TestRunReplaysAndWritesBindings(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/topics" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"topic":{"id":"topic_live"}}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	inputPath := filepath.Join(dir, "compiled.json")
	bindingsPath := filepath.Join(dir, "bindings.json")
	seed := compiled.Run{
		SchemaVersion: 1,
		Exchanges: []compiled.Exchange{{
			Seq:                1,
			Method:             http.MethodPost,
			Path:               "/topics",
			RequestBodyKind:    "json",
			RequestBody:        map[string]any{"topic": map[string]any{"id": "alpha"}},
			ExpectedStatusCode: http.StatusCreated,
			Captures:           []compiled.Capture{{Alias: "topic_alpha", ResponsePointer: "/topic/id"}},
		}},
	}
	raw, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inputPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	if code := run([]string{"--input", inputPath, "--base-url", srv.URL, "--bindings-output", bindingsPath}, &stderr); code != 0 {
		t.Fatalf("run() exit code = %d, stderr=%s", code, stderr.String())
	}

	bindingsRaw, err := os.ReadFile(bindingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var bindings map[string]string
	if err := json.Unmarshal(bindingsRaw, &bindings); err != nil {
		t.Fatal(err)
	}
	if bindings["topic_alpha"] != "topic_live" {
		t.Fatalf("bindings = %+v, want topic_alpha=topic_live", bindings)
	}
}
