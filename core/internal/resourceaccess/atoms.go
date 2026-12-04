package resourceaccess

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"agent-nexus-core/internal/handles"
	"modernc.org/sqlite"

	"agent-nexus-core/internal/storagecodec"
)

// Scan explicit references in both structured content and prose/Markdown. The
// complete string is retained too, for bare IDs, aliases and external URLs.
const referenceKinds = `(thread|board|card|topic|document|doc|event|artifact|card_revision|document_revision|wakeup|plan|inbox|run)`
const referenceSpace = `[\s\p{Z}\x{85}\x{0B}]*`

var embeddedRef = regexp.MustCompile(`(?i)\b` + referenceKinds + referenceSpace + ":" + referenceSpace + `[^\s\p{Z}\x{85}\x{0B}<>()\[\]{}"'` + "`" + `,;!?]+`)

// Legacy document IDs admit punctuation and internal whitespace, so prose has
// no unambiguous closing delimiter. Keep one text candidate instead of emitting
// every possible ID prefix. Denied identities resolve these candidates at read
// time, including resources created after the text was written.
const textReferencePrefix = "$anx-ref-text$"

const referenceKindStart = `(?i)(?:^|[^[:alnum:]])` + referenceKinds

var (
	embeddedRefStart = regexp.MustCompile(referenceKindStart + referenceSpace + ":" + referenceSpace)
	kindBeforeColon  = regexp.MustCompile(referenceKindStart + "$")
)

type referenceStart struct{ start, end, kindStart, kindEnd int }

// A typed reference must contain a colon. Seek colons and run the kind
// matcher only on their short prefixes, even for very large prose atoms.
func visitReferenceStarts(text string, visit func(referenceStart) bool) {
	const kindWindow = len("document_revision")*utf8.UTFMax + utf8.UTFMax
	nextStart := 0
	for offset := 0; offset < len(text); {
		colon := strings.IndexByte(text[offset:], ':')
		if colon < 0 {
			return
		}
		colon += offset
		offset = colon + 1
		before := strings.TrimRightFunc(text[:colon], unicode.IsSpace)
		if len(before) == 0 {
			continue
		}
		// No kind ends in a letter with non-ASCII Unicode fold partners.
		if !strings.ContainsRune("dctnpxDCTNPX", rune(before[len(before)-1])) {
			continue
		}
		tail := max(0, len(before)-kindWindow)
		loc := kindBeforeColon.FindStringSubmatchIndex(before[tail:])
		if loc == nil || tail+loc[0] < nextStart {
			continue
		}
		nextStart = len(text) - len(strings.TrimLeftFunc(text[offset:], unicode.IsSpace))
		if !visit(referenceStart{tail + loc[0], nextStart, tail + loc[2], tail + loc[3]}) {
			return
		}
	}
}

// Only identifier continuations suppress a boundary. Controls (including NUL),
// punctuation, symbols and malformed UTF-8 all separate identifiers.
func referenceIdentifierRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '-' || r == '_'
}

func textHasReference(atom, target string) bool {
	if !strings.HasPrefix(atom, textReferencePrefix) {
		return false
	}
	kind, id, ok := strings.Cut(target, ":")
	if !ok || id == "" {
		return false
	}
	text := strings.TrimPrefix(atom, textReferencePrefix)
	matched := false
	visitReferenceStarts(text, func(loc referenceStart) bool {
		found := text[loc.kindStart:loc.kindEnd]
		if strings.EqualFold(found, "doc") {
			found = "document"
		}
		if strings.EqualFold(found, kind) && len(text)-loc.end >= len(id) && strings.EqualFold(text[loc.end:loc.end+len(id)], id) {
			end := loc.end + len(id)
			// Paired underscores are Markdown wrappers, not identifier bytes.
			markupUnderscore := loc.kindStart > 0 && text[loc.kindStart-1] == '_' && end < len(text) && text[end] == '_'
			if loc.kindStart > 0 {
				prev, _ := utf8.DecodeLastRuneInString(text[:loc.kindStart])
				if referenceIdentifierRune(prev) && !markupUnderscore {
					return true
				}
			}
			if end == len(text) {
				matched = true
				return false
			}
			next, _ := utf8.DecodeRuneInString(text[end:])
			if !referenceIdentifierRune(next) || markupUnderscore {
				matched = true
				return false
			}
		}
		return true
	})
	return matched
}

// TextHasReference is the Go form of anx_resource_text_has_ref. Callers that
// have already selected a prose candidate use it on the same bytes.
func TextHasReference(atom, target string) bool { return textHasReference(atom, target) }

// The LIKE range selects only prose candidates from the indexed atom ledger.
func TextReferenceCandidateSQL(atom string) string {
	return atom + " LIKE '" + textReferencePrefix + "%'"
}

func TextReferenceMatchSQL(atom, target string) string {
	return "(" + TextReferenceCandidateSQL(atom) + " AND anx_resource_text_has_ref(CAST(" + atom + " AS BLOB),CAST(" + target + " AS BLOB)))"
}

var embeddedURL = regexp.MustCompile(`(?i)https?://[^\s\p{Z}\x{85}\x{0B}<>()\[\]{}"'` + "`" + `]+`)

var exactModernReference = regexp.MustCompile(`(?i)^(thread|board|card|topic|document|doc|event|artifact|card_revision|document_revision|wakeup|plan|inbox|run)[\s\p{Z}\x{85}\x{0B}]*:[\s\p{Z}\x{85}\x{0B}]*[a-z0-9_-]+$`)

func ReferenceAtoms(value string) []string { return referenceAtoms(value, false) }

// StructuredReferenceAtoms extracts atoms from a JSON storage field without
// treating the serialization of a container as a bare resource ID.
func StructuredReferenceAtoms(value string) []string { return referenceAtoms(value, true) }

// Structured values contribute their string atoms, never the serialization of
// a container. Scalar fields separately retain even JSON-shaped legacy IDs.
func referenceAtoms(value string, structured bool) []string {
	// Malformed text must not suppress otherwise readable references. Replacement
	// separates valid text runs without joining bytes into a different identifier.
	value = strings.ToValidUTF8(value, " ")
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if kind, ref, ok := strings.Cut(s, ":"); ok {
			kind = strings.ToLower(strings.TrimSpace(kind))
			switch kind {
			case "doc":
				kind = "document"
				fallthrough
			case "thread", "board", "card", "topic", "document", "event", "artifact", "card_revision", "document_revision", "wakeup", "plan", "inbox", "run":
				s = kind + ":" + strings.TrimSpace(ref)
				// Public point resolution accepts normalized handles. Index that
				// spelling too, while retaining exact legacy IDs (including long
				// virtual revision refs). External identities remain opaque.
				if normalized := handles.Normalize(ref); normalized != "" {
					seen[kind+":"+normalized] = true
				}
			}
		}
		// Explicit legacy document IDs have no length bound. Never silently
		// drop an atom based on size: that would create an authorization bypass.
		if s != "" {
			seen[s] = true
		}
	}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			add(v)
			if strings.HasPrefix(v, textReferencePrefix) {
				return // An already-indexed candidate remains idempotent on backfill.
			}
			// Exact modern refs have complete indexed atoms already. A prose
			// candidate would force every denied identity to rescan them, making
			// large private event collections quadratic. Keep the fallback for
			// punctuation/whitespace legacy IDs and refs embedded in actual text.
			typed := false
			visitReferenceStarts(v, func(referenceStart) bool {
				typed = true
				return false
			})
			if typed {
				if !exactModernReference.MatchString(strings.TrimSpace(v)) {
					seen[textReferencePrefix+v] = true
				}
				for _, ref := range embeddedRef.FindAllString(v, -1) {
					add(ref)
					add(strings.TrimRight(ref, "."))
				}
			}
			// Generic JSON envelopes (notably series label/state arrays) can contain
			// encoded structured values. Preserve their bare IDs as well as typed refs.
			container := strings.TrimLeft(v, " \t\r\n")
			if len(container) != 0 && (container[0] == '{' || container[0] == '[') {
				var nested any
				if json.Unmarshal([]byte(v), &nested) == nil {
					walk(nested)
				}
			}
			if strings.Contains(v, "://") {
				for _, ref := range embeddedURL.FindAllString(v, -1) {
					add(ref)
					add(strings.TrimRight(ref, ".,;!?"))
				}
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		case map[string]any:
			for key, item := range v {
				// Snapshots and maps can use resource IDs as keys.
				walk(key)
				walk(item)
			}
		}
	}
	// A SQL TEXT value can be an explicit legacy ID even when its bytes are
	// also valid JSON (including {}, [], or a quoted string). Retain both views.
	if !structured {
		add(value)
	}
	var decoded any
	if json.Unmarshal([]byte(value), &decoded) == nil {
		switch decoded.(type) {
		case map[string]any, []any, string:
			walk(decoded)
		default:
			// Scalar TEXT IDs may also happen to be valid JSON numbers/bools/null.
			if !structured {
				add(value)
			}
		}
	} else {
		walk(value)
	}
	refs := make([]string, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	return refs
}

func ReferenceAtomsJSON(value string) string {
	b, _ := json.Marshal(ReferenceAtoms(value))
	return string(b)
}

// ReferenceManifest is an internal derived index, not user text. Binary and
// legacy blob bytes may contain NUL and must remain fully indexed. Public JSON
// decoding never constructs this type; authorization still scans its contents.
type ReferenceManifest string

func (m ReferenceManifest) Value() (driver.Value, error) {
	mode, err := storagecodec.Environment()
	if err != nil {
		return nil, err
	}
	packed, err := storagecodec.PackRow([]byte(m), mode)
	if err != nil || packed != nil {
		return packed, err
	}
	return string(m), nil
}

func ContentReferenceAtomsJSON(value, contentType string) ReferenceManifest {
	contentType = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	structured := contentType == "structured" || contentType == "application/json" || strings.HasSuffix(contentType, "+json")
	b, _ := json.Marshal(referenceAtoms(value, structured))
	return ReferenceManifest(b)
}

// ReferenceSQLAtoms preserves the storage field's JSON/scalar distinction.
func ReferenceSQLAtoms(column string, structured bool) string {
	name := "anx_resource_refs"
	if structured {
		name = "anx_resource_json_refs"
	}
	return name + "(CAST(" + column + " AS BLOB))"
}

// The SQLite driver decodes TEXT scalar arguments as NUL-terminated strings.
// Require byte-preserving BLOBs; a future unsafe caller must fail, not truncate.
func referenceBytes(v driver.Value) (string, error) {
	if v == nil {
		return "", nil
	}
	if b, ok := v.([]byte); ok {
		return string(b), nil
	}
	return "", fmt.Errorf("reference scalar functions require BLOB arguments")
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("anx_resource_text_has_ref", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		atom, err := referenceBytes(args[0])
		if err != nil {
			return nil, err
		}
		target, err := referenceBytes(args[1])
		if err != nil {
			return nil, err
		}
		if textHasReference(atom, target) {
			return int64(1), nil
		}
		return int64(0), nil
	})
	for _, structured := range []bool{false, true} {
		name := "anx_resource_refs"
		if structured {
			name = "anx_resource_json_refs"
		}
		sqlite.MustRegisterDeterministicScalarFunction(name, 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			value, err := referenceBytes(args[0])
			if err != nil {
				return nil, err
			}
			b, _ := json.Marshal(referenceAtoms(value, structured))
			return string(b), nil
		})
	}
}
