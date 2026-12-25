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
	var buf bytes.Buffer
	if err := WriteEnvelopeJSON(&buf, Envelope{OK: true, Command: "version", Result: map[string]any{
		"cli_version": "dev",
		"base_url":    "http://127.0.0.1:8000",
	}}); err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(filepath.Join("testdata", "success.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != string(expected) {
		t.Fatalf("got %s want %s", buf.String(), expected)
	}
}

func TestWriteEnvelopeJSONIsOneLineWithoutEmptyFields(t *testing.T) {
	t.Parallel()
	doc := Envelope{OK: true, Command: "x", Result: map[string]any{
		"rows": []any{}, "count": 0, "ready": false, "gone": nil, "blank": "", "big": json.Number("9007199254740993"), "link": "a&b",
		"row": map[string]any{"title": "T", "owner": nil, "tags": []any{}, "nested": map[string]any{"x": ""}},
	}}
	var buf bytes.Buffer
	if err := WriteEnvelopeJSON(&buf, doc); err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"schema_version":2,"command":"x","result":{"big":9007199254740993,"count":0,"link":"a&b","ready":false,"row":{"title":"T"},"rows":[]}}` + "\n"
	if buf.String() != want {
		t.Fatalf("got  %swant %s", buf.String(), want)
	}
	buf.Reset()
	doc.Verbatim = true
	if err := WriteEnvelopeJSON(&buf, doc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"gone":null`) || strings.Count(buf.String(), "\n") != 1 {
		t.Fatalf("verbatim result was changed: %s", buf.String())
	}
}

func TestWriteErrorStaysWithinBudget(t *testing.T) {
	t.Parallel()
	long := strings.Repeat(`é"\ <b> `, 200)
	for _, text := range []bool{false, true} {
		for _, payload := range []ErrorPayload{
			{Code: "unknown_command", Message: `unknown command "wrok"`, Next: "anx help work"},
			{Code: "conflict", Message: long, Next: "anx help work"},
			{Code: "conflict", Message: "board changed", Hint: long, Next: "anx help work"},
		} {
			var buf bytes.Buffer
			if err := WriteError(&buf, payload, text, false); err != nil {
				t.Fatal(err)
			}
			line := buf.String()
			if len(line) > MaxErrorBytes || strings.Count(line, "\n") != 1 || !strings.Contains(line, payload.Code) || !strings.Contains(line, payload.Next) {
				t.Fatalf("text=%t %d bytes: %s", text, len(line), line)
			}
			if text {
				continue
			}
			var got map[string]any
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"code", "message", "retryable", "write_sent", "next"} {
				if _, ok := got[key]; !ok {
					t.Fatalf("missing %s: %s", key, line)
				}
			}
			if len(got) != 5 {
				t.Fatalf("unexpected fields: %s", line)
			}
		}
	}
}

func TestWriteErrorVerboseKeepsDetails(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 200)
	var buf bytes.Buffer
	if err := WriteError(&buf, ErrorPayload{Code: "conflict", Message: long, Hint: "Re-read it.", ExitCode: 4, Details: map[string]any{"status": 409}}, false, true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{long, `"hint":"Re-read it."`, `"exit_code":4`, `"details":{"status":409}`} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("missing %q: %s", want, buf.String())
		}
	}
}

func TestCardsListTextProjection(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	doc := Envelope{OK: true, Command: "cards list", Result: map[string]any{"cards": []any{map[string]any{"ref": "card:launch", "title": "Launch plan", "assignee_refs": []any{"actor:alice"}, "thread_id": "thread-1", "rank": "a"}}}}
	if err := WriteEnvelopeText(&buf, doc, ""); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "card ref=card:launch title=\"Launch plan\" assignees=actor:alice\ncards shown=1\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTextShowsWebLinkInsteadOfAPIURL(t *testing.T) {
	t.Parallel()
	text := "Document document:x\nURL: https://api.example/docs/x"
	for link, want := range map[string]string{
		"":                      text + "\n",
		"https://web.example/x": "Document document:x\nopen url=https://web.example/x\n",
	} {
		var buf bytes.Buffer
		if err := WriteEnvelopeText(&buf, Envelope{OK: true, Command: "docs create", OpenURL: link}, text); err != nil {
			t.Fatal(err)
		}
		if buf.String() != want {
			t.Fatalf("got %q want %q", buf.String(), want)
		}
	}
}

func TestShellJoinQuotesArguments(t *testing.T) {
	t.Parallel()
	if got, want := ShellJoin([]string{"anx", "note", "card:ship", "two words", "--next", "<when>", "it's"}), `anx note card:ship 'two words' --next '<when>' 'it'\''s'`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}
