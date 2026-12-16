package primitives

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// An ask's subject_key names the one thing being decided, such as
// github:pr:owner/repo#119, multica:SCA-9426 or loop:loop-audit. It is
// independent of subject_ref, the card that gives the ask strategic context:
// many keyed asks can share one card (or the standing Asks card) without
// being mistaken for each other. The key is exact and case-sensitive.
var askSubjectKeyShape = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,31}:[^\s]+$`)

// askSubjectKeyMaxRunes bounds a key so it stays a cheap index probe.
const askSubjectKeyMaxRunes = 256

// askSubjectKeyScan bounds the open asks one key resolves to. Filing keeps a
// key to one open ask, so more than a handful only exists for asks filed
// before keys coalesced or filed through a batch.
const askSubjectKeyScan = 20

// askSubjectKeyRetireMax bounds the asks one retire-by-key call closes. A
// key with more open asks is refused before anything changes, so the call
// never reports success while leaving matching asks open.
const askSubjectKeyRetireMax = 500

// NormalizeAskSubjectKey trims a subject key and reports whether it has the
// namespace:value shape. An empty key is valid and means "no key".
func NormalizeAskSubjectKey(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", true
	}
	return key, utf8.RuneCountInString(key) <= askSubjectKeyMaxRunes && askSubjectKeyShape.MatchString(key)
}

// askPayloadSubjectKey normalizes payload.subject_key in place and returns it.
// An absent key stays absent, so older callers' payloads are unchanged.
func askPayloadSubjectKey(payload map[string]any) (string, error) {
	raw, exists := payload["subject_key"]
	if !exists || raw == nil {
		return "", nil
	}
	text, ok := raw.(string)
	key, valid := NormalizeAskSubjectKey(text)
	if !ok || !valid {
		return "", workInvalid("subject_key must be namespace:value without spaces, at most 256 characters, such as github:pr:owner/repo#119")
	}
	if key == "" {
		delete(payload, "subject_key")
		return "", nil
	}
	payload["subject_key"] = key
	return key, nil
}

// openAskSubjectKeySQL reads open asks carrying a key, newest first, through
// idx_events_ask_subject_key. brief_asks holds each ask's lifecycle state.
const openAskSubjectKeySQL = `SELECT e.id FROM events e JOIN brief_asks a ON a.ask_id=e.id
	WHERE e.type='human_attention_requested' AND json_extract(e.payload_json,'$.payload.subject_key') IS NOT NULL
	AND json_extract(e.payload_json,'$.payload.subject_key')=? AND a.state='open' AND COALESCE(e.trashed_at,'')=''
	ORDER BY e.ts DESC, e.id DESC LIMIT ?`

// openAskBySubjectKeyTx returns the newest open ask with key as a duplicate,
// so filing coalesces onto it instead of adding a second inbox row. The
// excluded ids are the ask a new one supersedes and the incoming event.
func openAskBySubjectKeyTx(ctx context.Context, tx *accessTx, key string, exclude ...string) (*DuplicateAskError, error) {
	rows, err := tx.QueryContext(ctx, openAskSubjectKeySQL, key, askSubjectKeyScan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if !slices.Contains(exclude, id) {
			return &DuplicateAskError{AskID: id, State: "open", SubjectKey: key}, rows.Err()
		}
	}
	return nil, rows.Err()
}

// OpenAsksBySubjectKey lists every open ask the caller can see that carries
// key, newest first, as ask event ids. More than askSubjectKeyRetireMax is an
// invalid request, so a caller retiring by key never closes only some of them.
func (s *Store) OpenAsksBySubjectKey(ctx context.Context, key string) ([]string, error) {
	key, valid := NormalizeAskSubjectKey(key)
	if !valid || key == "" {
		return nil, workInvalid("subject_key must be namespace:value without spaces, at most 256 characters")
	}
	rows, err := s.db.QueryContext(ctx, openAskSubjectKeySQL, key, askSubjectKeyRetireMax+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) > askSubjectKeyRetireMax {
		return nil, workInvalid(fmt.Sprintf("more than %d open asks carry subject_key %s; retire them by id", askSubjectKeyRetireMax, key))
	}
	return ids, nil
}
