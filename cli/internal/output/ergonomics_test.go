package output

import (
	"bytes"
	"testing"
)

func TestNextActionsPrintAsRunnableCommandLines(t *testing.T) {
	var text bytes.Buffer
	e := Envelope{OK: true, Command: "other", Result: map[string]any{"id": "x"}, Warnings: []Warning{{Code: "note_no_next", Message: "no --next", Details: map[string]any{"suggest": []string{"anx", "note", "card:ship", "--next", "<when>"}}}}, NextActions: []NextAction{{Argv: []string{"anx", "note", "card:ship", "two words", "--next", "<when>"}}}}
	if err := WriteEnvelopeText(&text, e, false); err != nil {
		t.Fatal(err)
	}
	if text.String() != "{\"id\":\"x\"}\nwarning code=note_no_next message=\"no --next\" suggest=\"anx note card:ship --next '<when>'\"\nnext anx note card:ship 'two words' --next '<when>'\n" {
		t.Fatal(text.String())
	}
}
