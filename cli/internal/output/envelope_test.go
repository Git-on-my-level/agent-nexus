package output

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteEnvelopeJSONGolden(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		envelope Envelope
		golden   string
	}{
		{
			name: "success",
			envelope: Envelope{
				OK:      true,
				Command: "version",
				Result: map[string]any{
					"cli_version": "dev",
					"base_url":    "http://127.0.0.1:8000",
				},
			},
			golden: "success.golden.json",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			if err := WriteEnvelopeJSON(&buf, tc.envelope); err != nil {
				t.Fatalf("write envelope: %v", err)
			}
			goldenPath := filepath.Join("testdata", tc.golden)
			expected, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden %s: %v", goldenPath, err)
			}
			if buf.String() != string(expected) {
				t.Fatalf("unexpected envelope output\n--- got ---\n%s\n--- want ---\n%s", buf.String(), string(expected))
			}
		})
	}
}

func TestCardsListTextProjection(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	doc := Envelope{OK: true, Command: "cards list", Result: map[string]any{"cards": []any{map[string]any{"ref": "card:launch", "title": "Launch plan", "assignee_refs": []any{"actor:alice"}, "thread_id": "thread-1", "rank": "a"}}}}
	if err := WriteEnvelopeText(&buf, doc, false); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, `card ref=card:launch title="Launch plan" assignees=actor:alice`) {
		t.Fatalf("missing card row: %s", got)
	}
	if strings.Contains(got, "thread=") || strings.Contains(got, "rank=") || strings.Contains(got, "::") {
		t.Fatalf("old card fields: %s", got)
	}
}

func TestWriteEnvelopeJSONOmitsEmptyFields(t *testing.T) {
	t.Parallel()
	result := map[string]any{
		"cards": []any{}, "cursor": nil, "count": 0, "done": false,
		"card": map[string]any{"title": "A & B", "summary": "", "refs": []any{}, "plan": map[string]any{"steps": nil}},
	}
	var pruned, kept bytes.Buffer
	if err := WriteEnvelopeJSON(&pruned, Envelope{OK: true, Command: "x", Result: result}); err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"schema_version":2,"command":"x","result":{"card":{"title":"A & B"},"cards":[],"count":0,"done":false}}` + "\n"
	if pruned.String() != want {
		t.Fatalf("got  %swant %s", pruned.String(), want)
	}
	if err := WriteEnvelopeJSON(&kept, Envelope{OK: true, Command: "x", Result: result, KeepEmpty: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(kept.String(), `"cursor":null`) || !strings.Contains(kept.String(), `"summary":""`) {
		t.Fatalf("raw bodies must keep empty fields: %s", kept.String())
	}
}

func TestWriteErrorIsOneBoundedLine(t *testing.T) {
	t.Parallel()
	payload := ErrorPayload{Code: "invalid_request", Message: strings.Repeat("路径 \"x\"\n", 200), Next: "anx help cards list", ExitCode: 2, Phase: "preflight", Details: map[string]any{"flag": "--path"}}
	for _, jsonMode := range []bool{true, false} {
		var line, detailed bytes.Buffer
		if err := WriteError(&line, payload, jsonMode, false); err != nil {
			t.Fatal(err)
		}
		if line.Len() > MaxErrorBytes || strings.Count(line.String(), "\n") != 1 || !strings.Contains(line.String(), "anx help cards list") {
			t.Fatalf("json=%v len=%d %s", jsonMode, line.Len(), line.String())
		}
		if jsonMode && !json.Valid(line.Bytes()) {
			t.Fatalf("invalid JSON: %s", line.String())
		}
		if err := WriteError(&detailed, payload, jsonMode, true); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(detailed.String(), "--path") || strings.Contains(detailed.String(), "…") {
			t.Fatalf("detail lost: %s", detailed.String())
		}
	}
}
