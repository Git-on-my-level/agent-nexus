package app

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// errorEnvelopeFrom finds the compact error line on stderr and nests it under
// "error", so tests read payload["error"]["code"] whether or not a command
// wrote progress first. It returns "" when no error line was printed.
func errorEnvelopeFrom(stderr string) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if last := lines[len(lines)-1]; strings.HasPrefix(last, `{"code":`) {
		return `{"ok":false,"error":` + last + `}`
	}
	return ""
}

// errorsTo is a stderr for tests that read one JSON document per run: the
// error line goes to out in the errorEnvelopeFrom shape, all else to rest.
func errorsTo(out, rest io.Writer) io.Writer { return errorTee{out, rest} }

type errorTee struct{ out, rest io.Writer }

func (t errorTee) Write(p []byte) (int, error) {
	if envelope := errorEnvelopeFrom(string(p)); envelope != "" {
		_, err := io.WriteString(t.out, envelope+"\n")
		return len(p), err
	}
	return t.rest.Write(p)
}

// stderrOf returns what a test app wrote to stderr besides its error line.
func stderrOf(a *App) *bytes.Buffer {
	if tee, ok := a.Stderr.(errorTee); ok {
		return tee.rest.(*bytes.Buffer)
	}
	return a.Stderr.(*bytes.Buffer)
}

// errorHelpTopic names the command an error's `next` points at.
func errorHelpTopic(payload map[string]any) string {
	return strings.TrimPrefix(anyString(asMap(payload["error"])["next"]), "anx help ")
}

// referenceFor checks that help fits its budget, then returns the reference
// text behind it for content assertions. `anx debug meta doc` prints that text.
func referenceFor(t *testing.T, args []string, shown string) string {
	t.Helper()
	topic, all, help := helpRequest(args, false)
	if !help || topic == "" || all {
		return shown
	}
	if !guideTopics[strings.TrimPrefix(topic, "debug ")] && len(shown) > leafHelpMaxBytes {
		t.Fatalf("help %s is %d bytes, over %d", topic, len(shown), leafHelpMaxBytes)
	}
	reference, _ := helpTopicText(topic)
	return reference
}
