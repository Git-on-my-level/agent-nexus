package primitives

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// Source refs are generic card-backed work annotations. No adapter format or
// credentials enter this contract. Omitted lists preserve; empty lists clear.
func validateSourceRefs(raw any) error {
	body, err := json.Marshal(raw)
	var entries []map[string]any
	if err != nil || json.Unmarshal(body, &entries) != nil || entries == nil || len(entries) > 2000 {
		return workInvalid("source_refs must be an array of at most 2000 source identities")
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		for _, key := range []string{"authority", "connection_id", "native_id"} {
			value, ok := entry[key].(string)
			if !ok || strings.TrimSpace(value) == "" {
				return workInvalid("source_refs requires nonempty string %s", key)
			}
		}
		identity := workString(entry["authority"]) + "\x00" + workString(entry["connection_id"]) + "\x00" + workString(entry["native_id"])
		if seen[identity] {
			return workInvalid("source_refs contains duplicate source identity")
		}
		seen[identity] = true
		if err := validateIndexedAliases(entry, "source_refs"); err != nil {
			return err
		}
		for _, key := range []string{"identifier", "title", "url", "status", "phase", "observed_at", "source_activity_at"} {
			rawValue, exists := entry[key]
			if !exists || rawValue == nil {
				continue
			}
			value, ok := rawValue.(string)
			if !ok {
				return workInvalid("source_refs.%s must be a string or null", key)
			}
			if value == "" {
				continue
			}
			switch key {
			case "url":
				u, err := url.Parse(value)
				if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
					return workInvalid("source_refs.url must be an absolute HTTP(S) URL without credentials")
				}
			case "observed_at", "source_activity_at":
				if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
					return workInvalid("source_refs.%s must be an RFC3339 timestamp", key)
				}
			}
		}
	}
	return nil
}

// All inputs projected into the index share alias caps, including source and
// observation facts/evidence extensions. Unknown non-indexed fields round-trip.
func validateIndexedAliases(entry map[string]any, path string) error {
	for _, key := range []string{"authority", "connection_id", "native_id", "identifier", "url"} {
		raw, exists := entry[key]
		if !exists || raw == nil {
			continue
		}
		value, ok := raw.(string)
		if !ok || len(value) > 2048 {
			return workInvalid("%s.%s must be a string of at most 2048 bytes", path, key)
		}
	}
	for _, key := range []string{"identifier_aliases", "aliases"} {
		raw, exists := entry[key]
		if !exists {
			continue
		}
		data, _ := json.Marshal(raw)
		var aliases []string
		if json.Unmarshal(data, &aliases) != nil || aliases == nil || len(aliases) > 50 {
			return workInvalid("%s.%s must be an array of at most 50 strings", path, key)
		}
		seen := map[string]bool{}
		for _, alias := range aliases {
			if strings.TrimSpace(alias) == "" || len(alias) > 2048 || seen[alias] {
				return workInvalid("%s.%s must contain unique nonempty strings of at most 2048 bytes", path, key)
			}
			seen[alias] = true
		}
	}
	return nil
}
func validateObservationAliases(observation map[string]any) error {
	if err := validateIndexedAliases(workMap(observation["facts"]), "facts"); err != nil {
		return err
	}
	raw, exists := observation["evidence"]
	if !exists {
		return nil
	}
	data, err := json.Marshal(raw)
	var entries []map[string]any
	if err != nil || json.Unmarshal(data, &entries) != nil || entries == nil || len(entries) > 2000 {
		return workInvalid("evidence must be an array of at most 2000 objects")
	}
	for _, entry := range entries {
		if err := validateIndexedAliases(entry, "evidence"); err != nil {
			return err
		}
	}
	return nil
}

// This internal watermark is written with canonical source changes. It is not
// a client annotation and is not projected into work responses.
const sourceEvidenceKey = "_anx_source_evidence_at"

// Retain the ownership inputs behind the watermark after unlinking. The
// publication inventory gives these identities the same treatment as source_refs.
const sourceEvidenceRefsKey = "_anx_source_evidence_refs"

// sourceEvidenceRefsSame (JSON true) records that the retained refs are
// exactly the current source_refs. Storing a second copy doubled every large
// row (a card with ~560 refs carried ~1 MB twice) and every trigger that
// scans it. Publication reads source_refs.* and _anx_source_evidence_refs.*,
// and a boolean contributes no reference atom, so the marker publishes and
// references the same identities while the lists agree.
const sourceEvidenceRefsSame = true

// effectiveSourceEvidenceRefs returns the retained refs, resolving the marker.
func effectiveSourceEvidenceRefs(m map[string]any) (any, bool) {
	value, ok := m[sourceEvidenceRefsKey]
	if marker, isBool := value.(bool); ok && isBool && marker == sourceEvidenceRefsSame {
		return m["source_refs"], true
	}
	return value, ok
}

// setSourceEvidenceRefs stores refs relative to m's (final) source_refs.
// When refs and m["source_refs"] represent the same source evidence set
// (ignoring observed_at and list order), store the compact marker so polls
// that only refresh observed_at do not re-duplicate large source_refs arrays.
func setSourceEvidenceRefs(m map[string]any, refs any) {
	if refs != nil && (jsonEqual(refs, m["source_refs"]) || sameSourceEvidenceSet(refs, m["source_refs"])) {
		m[sourceEvidenceRefsKey] = sourceEvidenceRefsSame
		return
	}
	m[sourceEvidenceRefsKey] = refs
}

// sameSourceEvidenceSet reports whether a and b are non-empty JSON arrays of
// objects containing the exact same entries when observed_at and order are
// ignored. Removals return false so unlinked source identities stay retained.
func sameSourceEvidenceSet(a, b any) bool {
	parse := func(raw any) ([]map[string]any, bool) {
		if raw == nil {
			return nil, false
		}
		data, err := json.Marshal(raw)
		if err != nil {
			return nil, false
		}
		var out []map[string]any
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, false
		}
		return out, true
	}
	ea, okA := parse(a)
	eb, okB := parse(b)
	if !okA || !okB || len(ea) != len(eb) {
		return false
	}
	return !sourceEvidenceChanged(eb, ea) && !sourceEvidenceChanged(ea, eb)
}

// sourceEvidenceChanged compares generic structured evidence in O(input) at
// write time. Poll timestamps, order and removals alone are not progress.
func sourceEvidenceChanged(before, after any) bool {
	entries := func(raw any) []map[string]any {
		data, _ := json.Marshal(raw)
		var out []map[string]any
		_ = json.Unmarshal(data, &out)
		return out
	}
	signature := func(entry map[string]any) string {
		entry = workClone(entry)
		delete(entry, "observed_at")
		return workJSON(entry)
	}
	prior := map[string]bool{}
	for _, entry := range entries(before) {
		prior[signature(entry)] = true
	}
	for _, entry := range entries(after) {
		if !prior[signature(entry)] {
			return true
		}
	}
	return false
}
