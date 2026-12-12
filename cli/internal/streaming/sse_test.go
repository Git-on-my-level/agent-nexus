package streaming

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReadEventParsesFrame(t *testing.T) {
	t.Parallel()
	input := strings.NewReader(": keepalive\n\nid: e-1\nevent: event\ndata: {\"ok\":true}\ndata: {\"line\":2}\n\n")
	reader := bufio.NewReader(input)

	event, err := ReadEvent(reader)
	if err != nil {
		t.Fatalf("ReadEvent: %v", err)
	}
	if event.ID != "e-1" {
		t.Fatalf("unexpected id: %q", event.ID)
	}
	if event.Type != "event" {
		t.Fatalf("unexpected type: %q", event.Type)
	}
	if event.Data != "{\"ok\":true}\n{\"line\":2}" {
		t.Fatalf("unexpected data: %q", event.Data)
	}
}

func TestReadEventRequiresBlankLine(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"",
		"id: e-",
		"id: e-2\n",
		"id: e-2\ndata: {\"ok\":",
		"id: e-2\ndata: {}\n",
	} {
		event, err := ReadEvent(bufio.NewReader(strings.NewReader(input)))
		if err != io.EOF || event != (Event{}) {
			t.Errorf("ReadEvent(%q) = %+v, %v, want empty event and EOF", input, event, err)
		}
	}
}

func TestReadEventResumeThenTruncated(t *testing.T) {
	t.Parallel()
	reader := bufio.NewReader(strings.NewReader("id: e-1\r\nevent: resume\r\n\r\nid: e-2\r\n"))
	event, err := ReadEvent(reader)
	if err != nil || event != (Event{ID: "e-1", Type: "resume"}) {
		t.Fatalf("unexpected resume frame: %+v, %v", event, err)
	}
	event, err = ReadEvent(reader)
	if err != io.EOF || event != (Event{}) {
		t.Fatalf("unexpected truncated frame: %+v, %v", event, err)
	}
}

func TestReadEventReadError(t *testing.T) {
	t.Parallel()
	input := io.MultiReader(strings.NewReader("id: e-2\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
	event, err := ReadEvent(bufio.NewReader(input))
	if !errors.Is(err, io.ErrUnexpectedEOF) || event != (Event{}) {
		t.Fatalf("unexpected read result: %+v, %v", event, err)
	}
}
