package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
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

type Envelope struct {
	OK            bool         `json:"ok"`
	SchemaVersion int          `json:"schema_version"`
	Command       string       `json:"command,omitempty"`
	Result        any          `json:"result,omitempty"`
	Workspace     any          `json:"workspace,omitempty"`
	Warnings      []Warning    `json:"warnings,omitempty"`
	NextActions   []NextAction `json:"next_actions,omitempty"`
	// OpenURL is the browser link already stored as result.web_url. Text
	// renders it once as an `open url=<url>` line instead of result facts for
	// web_url and the API-base-derived result.url, which is not for humans.
	OpenURL string `json:"-"`
	// Verbatim keeps null and empty fields, for results that are a contract
	// object returned as-is.
	Verbatim bool `json:"-"`
}

func (e *Envelope) Init() {
	e.SchemaVersion = SchemaVersion
	if e.OK && e.Result == nil {
		e.Result = map[string]any{}
	}
}

// WriteEnvelopeJSON writes the envelope as one compact line. Null and empty
// fields are dropped; empty lists directly under result stay, so a caller can
// tell "no rows" from "no such field".
func WriteEnvelopeJSON(w io.Writer, envelope Envelope) error {
	envelope.Init()
	if !envelope.Verbatim {
		result, err := pruneResult(envelope.Result)
		if err != nil {
			return fmt.Errorf("marshal envelope: %w", err)
		}
		envelope.Result = result
	}
	encoded, err := encodeCompact(envelope)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}
	if _, err := w.Write(encoded); err != nil {
		return fmt.Errorf("write envelope: %w", err)
	}
	return nil
}

// encodeCompact is json.Marshal plus a newline, without HTML escaping.
func encodeCompact(value any) ([]byte, error) {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	return b.Bytes(), err
}

// normalize converts typed results to plain JSON values, keeping number text.
func normalize(value any) (any, error) {
	encoded, err := encodeCompact(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var out any
	err = decoder.Decode(&out)
	return out, err
}

func pruneResult(result any) (any, error) {
	value, err := normalize(result)
	if err != nil {
		return nil, err
	}
	root, ok := value.(map[string]any)
	if !ok {
		return value, nil
	}
	for key, item := range root {
		if rows, isList := item.([]any); isList && len(rows) == 0 {
			continue
		}
		if item = prune(item); item == nil {
			delete(root, key)
		} else {
			root[key] = item
		}
	}
	return root, nil
}

// prune returns nil for null and empty values. List elements keep their
// position, so only object fields are removed.
func prune(value any) any {
	switch v := value.(type) {
	case string:
		if v == "" {
			return nil
		}
	case map[string]any:
		for key, item := range v {
			if item = prune(item); item == nil {
				delete(v, key)
			} else {
				v[key] = item
			}
		}
		if len(v) == 0 {
			return nil
		}
	case []any:
		if len(v) == 0 {
			return nil
		}
		for i, item := range v {
			if pruned := prune(item); pruned != nil {
				v[i] = pruned
			}
		}
	}
	return value
}

var apiURLLine = regexp.MustCompile(`(?m)^URL: \S+\n?`)

// WriteEnvelopeText writes the --text view: the command's own summary when it
// has one, else the result as one compact JSON line, then warnings and
// runnable next commands.
func WriteEnvelopeText(w io.Writer, envelope Envelope, text string) error {
	envelope.Init()
	var lines []string
	if envelope.OpenURL != "" {
		// The web link replaces the API URL that create texts end with.
		text = apiURLLine.ReplaceAllString(text, "")
	}
	if text = strings.TrimRight(text, "\n"); text != "" {
		lines = append(lines, text)
	} else if !projectCommand(&lines, envelope.Command, envelope.Result) {
		result, err := pruneResult(envelope.Result)
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		encoded, err := encodeCompact(result)
		if err != nil {
			return fmt.Errorf("marshal result: %w", err)
		}
		lines = append(lines, strings.TrimSuffix(string(encoded), "\n"))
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
		lines = append(lines, "next "+ShellJoin(action.Argv)+" label="+quote(action.Label)+" mutates="+strconv.FormatBool(action.Mutates)+" side_effect_class="+action.SideEffectClass)
	}
	_, err := io.WriteString(w, strings.Join(lines, "\n")+"\n")
	return err
}

// projectCommand renders the few commands with a dedicated line format.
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

func projectCardsList(lines *[]string, root map[string]any) {
	items, _ := root["cards"].([]any)
	for _, raw := range items {
		card, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ref := card["ref"]
		if ref == nil || ref == "" {
			ref = card["id"]
		}
		line := appendField("card", "ref", ref)
		line = appendField(line, "title", card["title"])
		line = appendField(line, "column_key", card["column_key"])
		*lines = append(*lines, appendField(line, "assignees", card["assignee_refs"]))
	}
	summary := fmt.Sprintf("cards shown=%d", len(items))
	for _, key := range []string{"board_ref", "truncated", "next_cursor"} {
		summary = appendField(summary, key, root[key])
	}
	*lines = append(*lines, summary)
}

func quote(value string) string {
	if value == "" || strings.IndexFunc(value, func(r rune) bool { return r <= ' ' || strings.ContainsRune("\"'\\=", r) }) >= 0 {
		return strconv.Quote(value)
	}
	return value
}

// ShellJoin renders argv as one copyable shell command.
func ShellJoin(argv []string) string {
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = shellQuote(arg)
	}
	return strings.Join(quoted, " ")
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
		line = appendField(line, key, root[key])
	}
	if next, ok := root["next"].(map[string]any); ok {
		line = appendField(appendField(line, "next_at", next["at"]), "next_what", next["what"])
	}
	*lines = append(*lines, appendField(line, "evidence", root["evidence_refs"]))
}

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
	ref, handle := card["ref"], card["handle"]
	if ref == nil {
		ref = root["ref"]
	}
	if full, isString := ref.(string); isString && handle == nil {
		if _, suffix, found := strings.Cut(full, ":"); found {
			handle = suffix
		}
	}
	line := appendField(appendField("created", "ref", ref), "handle", handle)
	*lines = append(*lines, appendField(line, "url", root["url"]))
	if hint, ok := root["run_parent_default"].(map[string]any); ok {
		if message, ok := hint["message"].(string); ok && message != "" {
			*lines = append(*lines, "grouped message="+quote(message))
		}
	}
	return true
}
