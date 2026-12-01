package resourceaccess

import (
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"modernc.org/sqlite"
)

// EventAliasGroupKind is a graph vertex without resource identity or
// spellings. The filter prefix excludes it from all candidate-ref rules.
const EventAliasGroupKind = "filter/event_source_aliases"

var plainEventAlias = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/#:@+-]*$`)

type eventAliasDefinition struct {
	Identity [3]string `json:"identity"`
	Aliases  []string  `json:"aliases"`
}

type eventAliasGroup struct {
	ID         string               `json:"id"`
	Definition eventAliasDefinition `json:"definition"`
}

func sourceIdentity(entry map[string]any) (id [3]string, valid bool) {
	for i, key := range [...]string{"authority", "connection_id", "native_id"} {
		id[i], _ = entry[key].(string)
		if strings.TrimSpace(id[i]) == "" || strings.ContainsRune(id[i], 0) {
			return id, false
		}
	}
	return id, !strings.EqualFold(strings.TrimSpace(id[0]), "nexus")
}

func sourceAliases(entry map[string]any, visit func(string) bool) {
	for _, name := range [...]string{"aliases", "identifier_aliases"} {
		values, ok := entry[name].([]any)
		if !ok {
			continue
		}
		kept := make([]any, 0, len(values))
		for _, item := range values {
			if value, ok := item.(string); !ok || !visit(value) {
				kept = append(kept, item)
			}
		}
		entry[name] = kept
	}
}

func movableEventAlias(value string) bool {
	// This recognizer intentionally excludes URL forms and legacy text.
	// In particular, a user-controlled publisher can attest an exact
	// spelling, but cannot certify that its embedded refs are harmless.
	return len(value) <= LongAtomBytes && plainEventAlias.MatchString(value) &&
		!strings.Contains(value, "://") && !strings.HasPrefix(strings.ToLower(value), "anx:") &&
		!strings.HasPrefix(strings.ToLower(value), "http:") && !strings.HasPrefix(strings.ToLower(value), "https:") &&
		!embeddedRefStart.MatchString(value) && !embeddedRef.MatchString(value)
}

// Event aliases are exact references even when the publisher classifies them
// as display spellings. Move them as an immutable set, never by rewriting the
// spelling to the source's canonical identifier.
func eventAliasGroups(payload, refs, trashReason, metadata, cardID string) []eventAliasGroup {
	if metadata == "" || cardID == "" || !utf8.ValidString(payload) {
		return nil
	}
	var event map[string]any
	if json.Unmarshal([]byte(payload), &event) != nil {
		return nil
	}
	body := event
	if wrapped, ok := event["payload"].(map[string]any); ok && hasEventSourceRefs(wrapped) {
		body = wrapped
	}
	if body["card_id"] != cardID {
		return nil
	}
	patch, _ := body["patch"].(map[string]any)
	rootRefs, _ := body["source_refs"].([]any)
	patchRefs, _ := patch["source_refs"].([]any)
	if len(rootRefs)+len(patchRefs) == 0 {
		return nil
	}
	var publication map[string]any
	var eventRefs []string
	if json.Unmarshal([]byte(refs), &eventRefs) != nil || !containsEventCardRef(eventRefs, cardID) ||
		json.Unmarshal([]byte(metadata), &publication) != nil {
		return nil
	}
	published := map[[3]string]map[string]bool{}
	entries, _ := publication["source_refs"].([]any)
	for _, item := range entries {
		entry, _ := item.(map[string]any)
		id, valid := sourceIdentity(entry)
		if !valid {
			continue
		}
		if published[id] == nil {
			published[id] = map[string]bool{}
		}
		sourceAliases(entry, func(value string) bool {
			published[id][value] = true
			return false
		})
	}

	movable := map[[3]string]map[string]bool{}
	for _, entries := range [][]any{rootRefs, patchRefs} {
		for _, item := range entries {
			entry, _ := item.(map[string]any)
			id, valid := sourceIdentity(entry)
			if !valid || len(published[id]) == 0 {
				continue
			}
			sourceAliases(entry, func(value string) bool {
				if !published[id][value] || !movableEventAlias(value) {
					return false
				}
				if movable[id] == nil {
					movable[id] = map[string]bool{}
				}
				movable[id][value] = true
				return true
			})
		}
	}
	if len(movable) == 0 {
		return nil
	}

	remaining, _ := json.Marshal(event)
	direct := map[string]bool{}
	for _, atoms := range [][]string{
		referenceAtoms(string(remaining), true), referenceAtoms(refs, true), ReferenceAtoms(trashReason),
	} {
		for _, atom := range atoms {
			direct[strings.ToLower(atom)] = true
		}
	}
	var groups []eventAliasGroup
	for identity, candidates := range movable {
		def := eventAliasDefinition{Identity: identity}
		for alias := range candidates {
			if !direct[strings.ToLower(alias)] {
				def.Aliases = append(def.Aliases, alias)
			}
		}
		if len(def.Aliases) < 2 {
			continue
		}
		sort.Strings(def.Aliases)
		encoded, _ := json.Marshal(def)
		digest := sha256.Sum256(encoded)
		groups = append(groups, eventAliasGroup{ID: hex.EncodeToString(digest[:]), Definition: def})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].ID < groups[j].ID })
	return groups
}

func hasEventSourceRefs(body map[string]any) bool {
	patch, _ := body["patch"].(map[string]any)
	_, root := body["source_refs"].([]any)
	_, patched := patch["source_refs"].([]any)
	return root || patched
}

func containsEventCardRef(refs []string, cardID string) bool {
	for _, ref := range refs {
		if ref == "card:"+cardID {
			return true
		}
	}
	return false
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("anx_event_alias_groups", 5, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		var values [5]string
		for i, arg := range args {
			value, err := referenceBytes(arg)
			if err != nil {
				return nil, err
			}
			values[i] = value
		}
		groups := eventAliasGroups(values[0], values[1], values[2], values[3], values[4])
		if len(groups) == 0 {
			return "[]", nil
		}
		raw, err := json.Marshal(groups)
		return string(raw), err
	})
}
