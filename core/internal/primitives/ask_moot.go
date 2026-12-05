package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

type decisionQuery interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// AnnotateDecisionMoot flags open asks whose subject has a newer human
// decision (a note with decided_by) or a newer active ruling linked by source.
// It is evidence, not a close. The lookup is two indexed reads bounded by the
// page: at most 50 subjects and 50 sources.
func (s *Store) AnnotateDecisionMoot(ctx context.Context, items []map[string]any) error {
	if s == nil || s.db == nil {
		return nil
	}
	return annotateDecisionMoot(ctx, s.db, items)
}

func annotateDecisionMoot(ctx context.Context, q decisionQuery, items []map[string]any) error {
	if len(items) == 0 {
		return nil
	}
	subjects := map[string]bool{}
	sources := map[string]bool{}
	for _, item := range items {
		if ref := decisionSubject(item); strings.HasPrefix(ref, "card:") {
			subjects[ref] = true
		}
		if ref := strings.TrimSpace(anyStringValue(item["event_ref"])); ref != "" {
			sources[ref] = true
		}
	}
	notes, err := newerCardDecisions(ctx, q, subjects)
	if err != nil {
		return err
	}
	rulings, err := newerLinkedRulings(ctx, q, sources)
	if err != nil {
		return err
	}
	for _, item := range items {
		if flagged, _ := item["possibly_moot"].(map[string]any); flagged["flagged"] == true {
			continue
		}
		created := parseWatcherTime(anyStringValue(item["created_at"]))
		if note, ok := notes[decisionSubject(item)]; ok && note.at.After(created) {
			item["possibly_moot"] = map[string]any{
				"flagged": true, "sources": 1, "code": "subject_decided",
				"reason":  "A later decision by " + note.by + " is on this card.",
				"ask_ref": "event:" + note.event, "decided_at": note.at.UTC().Format(time.RFC3339),
			}
			continue
		}
		if ruling, ok := rulings[strings.TrimSpace(anyStringValue(item["event_ref"]))]; ok && ruling.at.After(created) {
			item["possibly_moot"] = map[string]any{
				"flagged": true, "sources": 1, "code": "linked_ruling",
				"reason":     "Ruling " + ruling.id + " (" + ruling.title + ") is newer than this ask.",
				"decided_at": ruling.at.UTC().Format(time.RFC3339),
			}
		}
	}
	return nil
}

type cardDecision struct {
	by, event string
	at        time.Time
}

type linkedRuling struct {
	id, title string
	at        time.Time
}

func newerCardDecisions(ctx context.Context, q decisionQuery, subjects map[string]bool) (map[string]cardDecision, error) {
	out := map[string]cardDecision{}
	if len(subjects) == 0 {
		return out, nil
	}
	raw, _ := json.Marshal(mapKeys(subjects))
	// The index is a projection of events. Keep only notes the reader can
	// already open, and do that before the newest-first limit.
	rows, err := q.QueryContext(ctx, `SELECT subject_ref, decided_by, decided_at, event_id
		FROM card_human_decisions
		WHERE subject_ref IN (SELECT value FROM json_each(?))
		  AND EXISTS (SELECT 1 FROM events e WHERE e.id=card_human_decisions.event_id)
		ORDER BY decided_at DESC LIMIT 200`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var subject, by, at, event string
		if err := rows.Scan(&subject, &by, &at, &event); err != nil {
			return nil, err
		}
		if _, seen := out[subject]; seen {
			continue
		}
		out[subject] = cardDecision{by: by, event: event, at: parseWatcherTime(at)}
	}
	return out, rows.Err()
}

func newerLinkedRulings(ctx context.Context, q decisionQuery, sources map[string]bool) (map[string]linkedRuling, error) {
	out := map[string]linkedRuling{}
	if len(sources) == 0 {
		return out, nil
	}
	raw, _ := json.Marshal(mapKeys(sources))
	rows, err := q.QueryContext(ctx, `SELECT source, ruling_id, ruling_title, decided_at FROM standing_rulings WHERE status='active' AND source IN (SELECT value FROM json_each(?)) ORDER BY decided_at DESC LIMIT 50`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var source, id, title, at string
		if err := rows.Scan(&source, &id, &title, &at); err != nil {
			return nil, err
		}
		if _, seen := out[source]; seen {
			continue
		}
		out[source] = linkedRuling{id: id, title: title, at: parseWatcherTime(at)}
	}
	return out, rows.Err()
}

func decisionSubject(item map[string]any) string {
	if subject, ok := item["subject"].(map[string]any); ok {
		if ref := strings.TrimSpace(anyStringValue(subject["ref"])); ref != "" {
			return ref
		}
	}
	return strings.TrimSpace(anyStringValue(item["subject_ref"]))
}

func mapKeys(in map[string]bool) []string {
	out := make([]string, 0, len(in))
	for key := range in {
		out = append(out, key)
	}
	return out
}
