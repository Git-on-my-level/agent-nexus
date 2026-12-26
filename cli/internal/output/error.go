package output

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// MaxErrorBytes bounds one error line on stderr, newline included.
const MaxErrorBytes = 300

const errorMoreSuffix = "… (--verbose for all)"

// ErrorPayload is the single line a failed command writes to stderr.
type ErrorPayload struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	// WriteSent is true when a mutating request reached the server or may have.
	WriteSent bool `json:"write_sent"`
	// Next is one runnable command that helps recover.
	Next string `json:"next,omitempty"`
	// Hint is guidance beyond Next. It joins the message when the line has room.
	// It is a field of its own only in verbose output.
	Hint string `json:"hint,omitempty"`
	// The rest is only filled for --verbose, which lifts the size limit.
	Command  string `json:"command,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
	// Phase is preflight (nothing mutating was sent), write (the mutating
	// request failed or its outcome is unknown) or postflight (a write
	// succeeded and a later step failed).
	Phase   string `json:"phase,omitempty"`
	Details any    `json:"details,omitempty"`
}

// WriteError writes one error line: compact JSON, or plain text for --text.
func WriteError(w io.Writer, payload ErrorPayload, text, verbose bool) error {
	render := func() ([]byte, error) {
		if !text {
			return encodeCompact(payload)
		}
		line := fmt.Sprintf("error %s: %s (retryable=%t write_sent=%t)", payload.Code, strings.Join(strings.Fields(payload.Message), " "), payload.Retryable, payload.WriteSent)
		if payload.Next != "" {
			line += "; next: " + payload.Next
		}
		if payload.Hint != "" {
			line += " hint: " + payload.Hint
		}
		if payload.Details != nil {
			details, err := encodeCompact(payload.Details)
			if err != nil {
				return nil, err
			}
			line += " details=" + strings.TrimSuffix(string(details), "\n")
		}
		return []byte(line + "\n"), nil
	}
	if !verbose {
		if hint := strings.TrimSpace(payload.Hint); hint != "" && !strings.Contains(payload.Message, hint) {
			payload.Message = strings.TrimRight(payload.Message, ". ") + ". " + hint
		}
		payload.Hint = ""
	}
	encoded, err := render()
	message := payload.Message
	for err == nil && !verbose && len(encoded) > MaxErrorBytes && message != "" {
		// Escaping makes encoded length differ from message length, so trim by
		// the overrun and measure again.
		overrun := len(encoded) - MaxErrorBytes
		if payload.Message == message {
			overrun += len(errorMoreSuffix)
		}
		message = truncateBytes(message, len(message)-overrun)
		payload.Message = message + errorMoreSuffix
		encoded, err = render()
	}
	if err != nil {
		return fmt.Errorf("marshal error: %w", err)
	}
	_, err = w.Write(encoded)
	return err
}

func truncateBytes(value string, size int) string {
	if size <= 0 {
		return ""
	}
	for size > 0 && !utf8.RuneStart(value[size]) {
		size--
	}
	return strings.TrimRight(value[:size], " ")
}
