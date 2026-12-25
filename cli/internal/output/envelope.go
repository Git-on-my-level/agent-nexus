package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

const SchemaVersion = 2

type NextAction struct {
	Label           string   `json:"label"`
	Argv            []string `json:"argv"`
	Mutates         bool     `json:"mutates"`
	SideEffectClass string   `json:"side_effect_class"`
}

type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// ErrorPayload is a failed command. WriteError prints it as one compact line;
// Details, ExitCode and Phase are only shown when the caller asks for detail.
type ErrorPayload struct {
	Code      string
	Message   string
	Retryable bool
	ExitCode  int
	Details   any
	// Next is one runnable command, or empty when none is known.
	Next string
	// Phase is preflight (nothing mutating was sent), write (the mutating
	// request failed or its outcome is unknown) or postflight (a write
	// succeeded and a later step failed). WriteSent is true when a mutating
	// request reached the server or may have.
	Phase     string
	WriteSent bool
}

type Envelope struct {
	OK            bool         `json:"ok"`
	SchemaVersion int          `json:"schema_version"`
	Command       string       `json:"command,omitempty"`
	Result        any          `json:"result,omitempty"`
	Workspace     any          `json:"workspace,omitempty"`
	Warnings      []Warning    `json:"warnings,omitempty"`
	NextActions   []NextAction `json:"next_actions,omitempty"`
	// KeepEmpty retains null and empty fields in Result, for raw API bodies
	// and documents that are edited and sent back.
	KeepEmpty bool `json:"-"`
	// Text is the command's own human rendering, printed by --text.
	Text string `json:"-"`
	// OpenURL is the browser link already stored as result.web_url. Text
	// renders it once as an `open url=<url>` line instead of result fields for
	// web_url and the API-base-derived result.url, which is not for humans.
	OpenURL string `json:"-"`
}

// WriteEnvelopeJSON writes the envelope as one compact line.
func WriteEnvelopeJSON(w io.Writer, envelope Envelope) error {
	envelope.SchemaVersion = SchemaVersion
	if !envelope.KeepEmpty {
		result, err := omitEmpty(envelope.Result)
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		envelope.Result = result
	}
	if envelope.OK && envelope.Result == nil {
		envelope.Result = map[string]any{}
	}
	encoded, err := CompactJSON(envelope)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}
	if _, err := w.Write(append(encoded, '\n')); err != nil {
		return fmt.Errorf("write envelope: %w", err)
	}
	return nil
}

// CompactJSON encodes value on one line without HTML escaping.
func CompactJSON(value any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// omitEmpty drops null and empty object fields at every depth. Array items
// keep their positions, and an empty array directly on the result stays: it
// says "no rows" to callers that iterate over it.
func omitEmpty(value any) (any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.UseNumber()
	var plain any
	if err := dec.Decode(&plain); err != nil {
		return nil, err
	}
	pruneEmpty(plain, true)
	return plain, nil
}

func pruneEmpty(value any, top bool) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			pruneEmpty(item, false)
		}
	case map[string]any:
		for key, item := range v {
			pruneEmpty(item, false)
			empty := item == nil || item == ""
			switch nested := item.(type) {
			case map[string]any:
				empty = len(nested) == 0
			case []any:
				empty = len(nested) == 0 && !top
			}
			if empty {
				delete(v, key)
			}
		}
	}
}

// MaxErrorBytes bounds one default error line, newline included.
const MaxErrorBytes = 300

// WriteError prints an error as one line: compact JSON, or plain text. The
// message is shortened to fit MaxErrorBytes; detailed prints everything.
func WriteError(w io.Writer, payload ErrorPayload, jsonMode, detailed bool) error {
	// A next command is never cut: a partial command is not runnable.
	if !detailed && len(payload.Next) > MaxErrorBytes/2 {
		payload.Next = ""
	}
	payload.Message = strings.Join(strings.Fields(payload.Message), " ")
	message := []rune(payload.Message)
	for {
		line, err := errorLine(payload, jsonMode, detailed)
		if err != nil {
			return err
		}
		over := len(line) + 1 - MaxErrorBytes
		if detailed || over <= 0 || len(message) == 0 {
			_, err = w.Write(append(line, '\n'))
			return err
		}
		// Drop at least one rune per round; multi-byte text converges quickly.
		message = message[:max(0, len(message)-max(1, over/4))]
		payload.Message = string(message) + "…"
	}
}

func errorLine(payload ErrorPayload, jsonMode, detailed bool) ([]byte, error) {
	if !jsonMode {
		line := "error: " + payload.Message + " (" + payload.Code + ")"
		if payload.Next != "" {
			line += "; next: " + payload.Next
		}
		if detailed && payload.Details != nil {
			details, err := CompactJSON(payload.Details)
			if err != nil {
				return nil, err
			}
			line += "; details: " + string(details)
		}
		return []byte(line), nil
	}
	out := struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Retryable bool   `json:"retryable"`
		WriteSent bool   `json:"write_sent"`
		Next      string `json:"next,omitempty"`
		ExitCode  int    `json:"exit_code,omitempty"`
		Phase     string `json:"phase,omitempty"`
		Details   any    `json:"details,omitempty"`
	}{Code: payload.Code, Message: payload.Message, Retryable: payload.Retryable, WriteSent: payload.WriteSent, Next: payload.Next}
	if detailed {
		out.ExitCode, out.Phase, out.Details = payload.ExitCode, payload.Phase, payload.Details
	}
	return CompactJSON(out)
}

// WriteEnvelopeText renders a result for people: a command projection where one
// exists, else the command's own text, else the result as compact JSON.
// detailed prints the whole result as indented JSON instead.
func WriteEnvelopeText(w io.Writer, envelope Envelope, detailed bool) error {
	var lines []string
	result := envelope.Result
	if envelope.OpenURL != "" {
		result = withoutWebURL(result)
	}
	switch {
	case detailed:
		encoded, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		lines = append(lines, string(encoded))
	case projectCommand(&lines, envelope.Command, result):
	case strings.TrimSpace(envelope.Text) != "":
		text := envelope.Text
		if root, ok := envelope.Result.(map[string]any); ok && envelope.OpenURL != "" {
			// The open line replaces the API address.
			text = strings.Replace(text, fmt.Sprintf("\nURL: %v", root["url"]), "", 1)
		}
		lines = append(lines, strings.TrimRight(text, "\n"))
	default:
		plain, err := omitEmpty(result)
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		encoded, err := CompactJSON(plain)
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		lines = append(lines, string(encoded))
	}
	if envelope.OpenURL != "" {
		lines = append(lines, "open url="+quote(envelope.OpenURL))
	}
	for _, warning := range envelope.Warnings {
		line := "warning code=" + quote(warning.Code) + " message=" + quote(warning.Message)
		if details, ok := warning.Details.(map[string]any); ok {
			if argv, ok := details["suggest"].([]string); ok {
				line += " suggest=" + quote(ShellJoin(argv))
			}
		}
		lines = append(lines, line)
	}
	for _, action := range envelope.NextActions {
		lines = append(lines, "next "+ShellJoin(action.Argv))
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n")+"\n")
	return err
}

func projectCommand(lines *[]string, command string, result any) bool {
	root, ok := result.(map[string]any)
	if !ok {
		return false
	}
	switch {
	case isPlanCommand(command):
		projectPlan(lines, root)
	case command == "note":
		projectNote(lines, root)
	case command == "cards create" || command == "work create":
		return projectCardCreate(lines, root)
	case command == "cards list":
		projectCardsList(lines, root)
	default:
		return false
	}
	return true
}

// addField prints one key=value line; objects and lists stay on it as JSON.
func addField(lines *[]string, key string, value any) {
	switch v := value.(type) {
	case nil:
	case string, bool, int, int64, float64, json.Number:
		*lines = append(*lines, key+"="+quote(fmt.Sprint(v)))
	default:
		if encoded, err := CompactJSON(v); err == nil {
			*lines = append(*lines, key+"="+string(encoded))
		}
	}
}

// ShellJoin quotes argv as one runnable command line.
func ShellJoin(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = shellQuote(arg)
	}
	return strings.Join(quoted, " ")
}

func projectCardsList(lines *[]string, root map[string]any) {
	keys := make([]string, 0, len(root))
	for key := range root {
		if key != "cards" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		addField(lines, key, root[key])
	}
	items, _ := root["cards"].([]any)
	for _, raw := range items {
		card, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ref := fmt.Sprint(card["ref"])
		if ref == "<nil>" || ref == "" {
			ref = fmt.Sprint(card["id"])
		}
		line := "card ref=" + quote(ref)
		for _, key := range []string{"title", "column_key", "assignee_refs"} {
			if v, ok := card[key]; ok {
				if key == "assignee_refs" {
					var refs []string
					switch values := v.(type) {
					case []any:
						for _, item := range values {
							refs = append(refs, fmt.Sprint(item))
						}
					case []string:
						refs = append(refs, values...)
					}
					line += " assignees=" + quote(strings.Join(refs, ","))
				} else {
					line += " " + key + "=" + quote(fmt.Sprint(v))
				}
			}
		}
		*lines = append(*lines, line)
	}
}

func quote(value string) string {
	if value == "" || strings.IndexFunc(value, func(r rune) bool { return r <= ' ' || strings.ContainsRune("\"'\\=", r) }) >= 0 {
		return strconv.Quote(value)
	}
	return value
}

func shellQuote(value string) string {
	if value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_./:@+-", r))
	}) < 0 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func projectNote(lines *[]string, root map[string]any) {
	line := "saved"
	for _, key := range []string{"note_ref", "card_ref", "note"} {
		if v, ok := root[key]; ok {
			line += " " + key + "=" + quote(fmt.Sprint(v))
		}
	}
	if next, ok := root["next"].(map[string]any); ok {
		line += " next_at=" + quote(fmt.Sprint(next["at"])) + " next_what=" + quote(fmt.Sprint(next["what"]))
	}
	*lines = append(*lines, line)
	addField(lines, "evidence_refs", root["evidence_refs"])
}

// projectCardCreate reports false when there is no created card to summarize.
func projectCardCreate(lines *[]string, root map[string]any) bool {
	if root["dry_run"] == true {
		return false
	}
	card, ok := root["card"].(map[string]any)
	if !ok {
		card, ok = root["work"].(map[string]any)
	}
	if !ok {
		return false
	}
	line := "created"
	for _, key := range []string{"ref", "handle"} {
		if v, ok := card[key]; ok {
			line += " " + key + "=" + quote(fmt.Sprint(v))
		}
	}
	if _, ok := card["ref"]; !ok {
		if ref, ok := root["ref"]; ok {
			line += " ref=" + quote(fmt.Sprint(ref))
		}
	}
	if _, ok := card["handle"]; !ok {
		if ref, ok := root["ref"].(string); ok {
			_, handle, _ := strings.Cut(ref, ":")
			line += " handle=" + quote(handle)
		}
	}
	if u, ok := root["url"]; ok {
		line += " url=" + quote(fmt.Sprint(u))
	}
	*lines = append(*lines, line)
	if hint, ok := root["run_parent_default"].(map[string]any); ok {
		if message, ok := hint["message"].(string); ok && message != "" {
			*lines = append(*lines, "grouped message="+quote(message))
		}
	}
	return true
}

// withoutWebURL drops the top-level web_url and API-derived url fields that the
// open line replaces. JSON keeps both fields.
func withoutWebURL(result any) any {
	root, ok := result.(map[string]any)
	if !ok {
		return result
	}
	out := make(map[string]any, len(root))
	for key, value := range root {
		if key != "web_url" && key != "url" {
			out[key] = value
		}
	}
	return out
}
