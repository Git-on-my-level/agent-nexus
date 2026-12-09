package primitives

import (
	"context"
	"encoding/json"
	"strings"
)

// InboxTimelineLimit bounds one thread read.
const InboxTimelineLimit = 200

// InboxEntryRow is one timeline row: the indexed entry, its canonical event
// (through the scoped events relation, so hidden events drop out) and, for
// asks and answers, the resolution that links them.
type InboxEntryRow struct {
	Refs            []string
	AccessExpiresAt string
	EventID         string
	Kind            string
	TS              string
	Type            string
	ActorID         string
	InboxItemID     string
	Payload         map[string]any
	ResolutionType  string // for a proposal: answered | withdrawn | ""
	ResolutionEvent string // for a proposal: the answering/withdrawing event
	RequestEventID  string // for a decision or withdrawal: the proposal it closed
}

// InboxThreadTimeline returns the newest InboxTimelineLimit entries of one
// thread in chronological order: one seek on idx_inbox_thread_entries_thread
// and primary-key lookups per returned row.
func (s *Store) InboxThreadTimeline(ctx context.Context, threadID string) ([]InboxEntryRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT en.event_id,en.kind,en.ts,e.type,COALESCE(e.actor_id,''),en.inbox_item_id,e.payload_json,e.refs_json,COALESCE(ar.expires_at,''),
		COALESCE(r.resolution_type,''),COALESCE(r.resolution_event_id,''),COALESCE(closed.request_event_id,'')
		FROM (SELECT event_id,kind,ts,inbox_item_id FROM inbox_thread_entries INDEXED BY idx_inbox_thread_entries_thread
		      WHERE thread_id=? ORDER BY ts DESC, event_id DESC LIMIT ?) en
		CROSS JOIN events e ON e.id=en.event_id
		LEFT JOIN access_requests ar ON ar.request_event_id=en.event_id
		LEFT JOIN human_attention_request_resolutions r ON r.request_event_id=en.event_id
		LEFT JOIN human_attention_request_resolutions closed ON closed.resolution_event_id=en.event_id
		ORDER BY en.ts ASC, en.event_id ASC`, threadID, InboxTimelineLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxEntryRow{}
	for rows.Next() {
		var v InboxEntryRow
		var raw, refs string
		if err := rows.Scan(&v.EventID, &v.Kind, &v.TS, &v.Type, &v.ActorID, &v.InboxItemID, &raw, &refs, &v.AccessExpiresAt, &v.ResolutionType, &v.ResolutionEvent, &v.RequestEventID); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(refs), &v.Refs); err != nil {
			return nil, err
		}
		var wrapper map[string]any
		if err := json.Unmarshal([]byte(raw), &wrapper); err == nil {
			v.Payload = asMapValue(wrapper["payload"])
		}
		if v.Payload == nil {
			v.Payload = map[string]any{}
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	asks := []map[string]any{}
	for _, r := range out {
		if r.Kind == "proposal" {
			asks = append(asks, map[string]any{"id": r.EventID, "payload": r.Payload})
		}
	}
	states, err := s.AskPresentationStates(ctx, asks)
	if err != nil {
		return nil, err
	}
	for _, r := range out {
		ApplyAskPresentationState(r.Payload, states[r.EventID])
	}
	return out, nil
}

// InboxSubjectCard is the bounded subject context for a card-anchored thread.
type InboxSubjectCard struct {
	Ref, Title, State, Owner, Promise string
	ProgressDone, ProgressTotal       int
}

// InboxSubjectCardContext resolves a card subject ref and reads its title,
// phase, assignee and brief promise/progress by primary key.
func (s *Store) InboxSubjectCardContext(ctx context.Context, ref string) (InboxSubjectCard, bool, error) {
	kind, _, ok := splitTypedRef(ref)
	if !ok || kind != "card" {
		return InboxSubjectCard{}, false, nil
	}
	resolved, err := resolveResourceRef(ctx, s.db, ResourceRefInput{Type: "card", Ref: ref})
	if err != nil {
		if err == ErrNotFound {
			return InboxSubjectCard{}, false, nil
		}
		return InboxSubjectCard{}, false, err
	}
	v := InboxSubjectCard{Ref: resolved.CanonicalRef}
	err = s.db.QueryRowContext(ctx, `SELECT c.title,`+projectedWorkStringSQL("phase", `c.column_key`)+`,COALESCE(c.assignee,''),
		COALESCE(b.promise_what,''),COALESCE(b.progress_done,0),COALESCE(b.progress_total,0)
		FROM cards c LEFT JOIN work_metadata m ON m.card_id=c.id LEFT JOIN work_observations o ON o.id=m.latest_observation_id
		LEFT JOIN brief_initiatives b ON b.card_id=c.id WHERE c.id=?`, resolved.ID).Scan(&v.Title, &v.State, &v.Owner, &v.Promise, &v.ProgressDone, &v.ProgressTotal)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return InboxSubjectCard{}, false, nil
		}
		return InboxSubjectCard{}, false, err
	}
	return v, true, nil
}

// InboxThreadSubjects returns subjects for at most 100 visible thread ids
// (primary-key lookups), for spawned_from links on a page.
func (s *Store) InboxThreadSubjects(ctx context.Context, reader string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	ids = uniqueSortedStrings(ids)
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > 100 {
		ids = ids[:100]
	}
	encoded, _ := json.Marshal(ids)
	visible, visibleArgs := inboxThreadVisibleWhere(reader)
	rows, err := s.db.QueryContext(ctx, `SELECT s.thread_id,s.subject FROM inbox_thread_state s`+inboxThreadVisibleJoin+`
		WHERE s.thread_id IN (SELECT value FROM json_each(?)) AND `+visible, append([]any{string(encoded)}, visibleArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, subject string
		if err := rows.Scan(&id, &subject); err != nil {
			return nil, err
		}
		out[id] = subject
	}
	return out, rows.Err()
}

// InboxCardSubjects returns title, phase and assignee for at most 100 card
// subject refs (card:<id> or card:<handle>), keyed by the ref as given.
func (s *Store) InboxCardSubjects(ctx context.Context, refs []string) (map[string]InboxSubjectCard, error) {
	out := map[string]InboxSubjectCard{}
	keys := []string{}
	for _, ref := range uniqueSortedStrings(refs) {
		if kind, id, ok := splitTypedRef(ref); ok && kind == "card" && id != "" {
			keys = append(keys, id)
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	if len(keys) > 100 {
		keys = keys[:100]
	}
	encoded, _ := json.Marshal(keys)
	// Two primary/unique-key seeks per ref; an OR join would scan cards.
	columns := `SELECT k.value,c.id,COALESCE(NULLIF(c.handle,''),c.id),c.title,` + projectedWorkStringSQL("phase", `c.column_key`) + `,COALESCE(c.assignee,'')`
	tail := ` LEFT JOIN work_metadata m ON m.card_id=c.id LEFT JOIN work_observations o ON o.id=m.latest_observation_id`
	rows, err := s.db.QueryContext(ctx, columns+` FROM json_each(?) k CROSS JOIN cards c ON c.id=k.value`+tail+
		` UNION ALL `+columns+` FROM json_each(?) k CROSS JOIN cards c ON c.handle=k.value`+tail, string(encoded), string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, id, handle string
		var v InboxSubjectCard
		if err := rows.Scan(&key, &id, &handle, &v.Title, &v.State, &v.Owner); err != nil {
			return nil, err
		}
		v.Ref = "card:" + handle
		out["card:"+key] = v
	}
	return out, rows.Err()
}
