package visualreport

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateEmbeddedPanels(t *testing.T) {
	check := func(name, want string, panels ...string) {
		t.Helper()
		raw := []json.RawMessage{}
		for _, panel := range panels {
			raw = append(raw, json.RawMessage(panel))
		}
		got := ValidateEmbeddedPanels(raw)
		if got.Errors == nil || got.Valid != (want == "") || !strings.Contains(strings.Join(got.Errors, "\n"), want) {
			t.Errorf("%s: got %+v, want %q", name, got, want)
		}
	}
	const note = `{"type":"callout","title":"Note","data":{"tone":"info","text":"Hi"}}`
	check("none", "")
	check("minimal", "", note, note, note, note)
	check("count", "0–4 items", note, note, note, note, note)
	check("null", "panels[0]: must be an object", "null")
	check("array", "panels[1]: must be an object", note, "[]")
	check("bad data", "panels[0].data.tone", strings.Replace(note, "info", "loud", 1))
	check("unknown field", "unsupported fields: html", `{"html":"<b>","type":"callout","title":"Note","data":{"tone":"info","text":"Hi"}}`)
	check("live", "panels[0].type", `{"type":"live-asks","title":"Asks","data":{}}`)
	check("unresolvable source", "missing source", `{"type":"callout","title":"Note","source_ids":["s"],"data":{"tone":"info","text":"Hi"}}`)
	check("binding", "panels[0].source", `{"type":"metric","title":"N","data":{},"source":{"ctx":{"circle":"a","view":"v"}}}`)
	check("fallback", "panels[0].fallback", `{"type":"metric","title":"N","data":{},"fallback":{"as_of":"2026-01-01T00:00:00Z","data":{"value":1}}}`)
	check("duplicate", "must be unique", `{"id":"x",`+note[1:], `{"id":"x",`+note[1:])
	check("large", "64 KiB", note+strings.Repeat(" ", MaxEmbeddedBytes))

	for _, typ := range snapshotTypes {
		raw, _ := json.Marshal(panelExample(typ))
		if got := ValidateEmbeddedPanels([]json.RawMessage{raw}); !got.Valid {
			t.Errorf("%s: %v", typ, got.Errors)
		}
	}
}

func TestEmbeddedSizeSurvivesStorage(t *testing.T) {
	text := strings.Repeat("<&>", 3900)
	panel := json.RawMessage(`{"type":"callout","title":"Note","data":{"tone":"info","text":"` + text + `"}}`)
	stored, err := json.Marshal([]json.RawMessage{panel, panel, panel, panel})
	if err != nil || len(stored) <= MaxEmbeddedBytes {
		t.Fatal(len(stored), err)
	}
	var loaded []json.RawMessage
	if err := json.Unmarshal(stored, &loaded); err != nil {
		t.Fatal(err)
	}
	if got := ValidateEmbeddedPanels(loaded); !got.Valid {
		t.Fatal(got.Errors)
	}
}
