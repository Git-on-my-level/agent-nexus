package primitives

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// AskFollowupLimit is how many follow-up replies an open ask carries.
const AskFollowupLimit = 5

// askFollowupScan bounds how many newest thread messages after an ask are
// read to find its follow-ups (and to count them). A thread busier than this
// still reports its newest replies; the count is then a lower bound.
const askFollowupScan = 50

// askFollowupBatch bounds one batched read (one page of open asks).
const askFollowupBatch = 200

// AskFollowup is one human reply posted on an open ask's inbox thread after
// the ask was filed, so the requester can see it while still waiting.
type AskFollowup struct {
	EventID      string `json:"event_id"`
	ActorID      string `json:"actor_id"`
	ActorDisplay string `json:"actor_display"`
	Text         string `json:"text"`
	At           string `json:"at"`
}

// Map renders the contract shape.
func (f AskFollowup) Map() map[string]any {
	return map[string]any{"event_id": f.EventID, "actor_id": f.ActorID, "actor_display": f.ActorDisplay, "text": f.Text, "at": f.At}
}

// AskFollowups are one ask's newest replies in chronological order, plus how
// many the bounded scan found.
type AskFollowups struct {
	ThreadID string
	Replies  []AskFollowup
	Count    int
}

// Latest is the newest reply, or nil.
func (f AskFollowups) Latest() map[string]any {
	if len(f.Replies) == 0 {
		return nil
	}
	return f.Replies[len(f.Replies)-1].Map()
}

// Attach adds human_replies, latest_human_reply and the inbox_thread_ref to
// reply on to an ask item when there are follow-ups; it leaves the item
// untouched otherwise.
func (f AskFollowups) Attach(item map[string]any) {
	if len(f.Replies) == 0 {
		return
	}
	replies := make([]map[string]any, 0, len(f.Replies))
	for _, r := range f.Replies {
		replies = append(replies, r.Map())
	}
	item["human_replies"] = replies
	item["latest_human_reply"] = f.Latest()
	if f.ThreadID != "" {
		item["inbox_thread_ref"] = "thread:" + f.ThreadID
	}
}

// askFollowupsSQL reads, for each ask id, the newest askFollowupScan message
// entries on the ask's inbox thread after the ask: a seek on
// idx_inbox_thread_entries_thread per ask, then primary-key reads. Events go
// through the scoped relation, so a reply the reader may not see drops out;
// the requester's own messages and system messages are not follow-ups.
// Timestamps are variable-width RFC3339Nano, so SQL seeks from the ask's
// second and Go keeps only messages strictly after the ask.
const askFollowupsSQL = `SELECT k.value,ask.thread_id,ask.ts,m.event_id,m.ts,COALESCE(e.actor_id,''),e.payload_json,COALESCE(x.display_name,'')
	FROM json_each(?) k
	CROSS JOIN inbox_thread_entries ask ON ask.event_id=k.value
	CROSS JOIN events q ON q.id=k.value
	CROSS JOIN inbox_thread_entries m ON m.event_id IN (
		SELECT c.event_id FROM inbox_thread_entries c INDEXED BY idx_inbox_thread_entries_thread
		WHERE c.thread_id=ask.thread_id AND c.kind='message' AND c.ts>=substr(ask.ts,1,19)
		ORDER BY c.ts DESC, c.event_id DESC LIMIT ?)
	CROSS JOIN events e ON e.id=m.event_id
	LEFT JOIN actors x ON x.id=e.actor_id
	WHERE q.type='human_attention_requested' AND COALESCE(e.trashed_at,'')=''
	AND COALESCE(e.actor_id,'') NOT IN ('','system',COALESCE(NULLIF(trim(json_extract(q.payload_json,'$.payload.requester_actor_id')),''),q.actor_id,''))
	ORDER BY k.value, m.ts DESC, m.event_id DESC`

// LoadAskFollowups batch-loads follow-ups for up to askFollowupBatch asks in
// one statement. Ids may carry the event: prefix; the result is keyed by the
// bare event id. Asks without follow-ups are absent from the map.
func (s *Store) LoadAskFollowups(ctx context.Context, askIDs []string) (map[string]AskFollowups, error) {
	out := map[string]AskFollowups{}
	ids := make([]string, 0, len(askIDs))
	for _, id := range askIDs {
		if id = strings.TrimPrefix(strings.TrimSpace(id), "event:"); id != "" {
			ids = append(ids, id)
		}
	}
	ids = uniqueSortedStrings(ids)
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > askFollowupBatch {
		ids = ids[:askFollowupBatch]
	}
	encoded, _ := json.Marshal(ids)
	rows, err := s.db.QueryContext(ctx, askFollowupsSQL, string(encoded), askFollowupScan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var askID, threadID, askTS, raw string
		var f AskFollowup
		if err := rows.Scan(&askID, &threadID, &askTS, &f.EventID, &f.At, &f.ActorID, &raw, &f.ActorDisplay); err != nil {
			return nil, err
		}
		if !askFollowupAfter(f.At, askTS) {
			continue
		}
		var wrapper map[string]any
		if json.Unmarshal([]byte(raw), &wrapper) == nil {
			payload := asMapValue(wrapper["payload"])
			f.Text = strings.TrimSpace(firstNonEmptyString(anyStringValue(payload["text"]), anyStringValue(payload["body"])))
		}
		if f.ActorDisplay == "" {
			f.ActorDisplay = strings.TrimPrefix(f.ActorID, "actor:")
		}
		entry := out[askID]
		entry.ThreadID = threadID
		entry.Count++
		if len(entry.Replies) < AskFollowupLimit {
			entry.Replies = append(entry.Replies, f)
		}
		out[askID] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Rows arrive newest first; present each ask's replies chronologically.
	for id, entry := range out {
		for i, j := 0, len(entry.Replies)-1; i < j; i, j = i+1, j-1 {
			entry.Replies[i], entry.Replies[j] = entry.Replies[j], entry.Replies[i]
		}
		out[id] = entry
	}
	return out, nil
}

// attachOpenAskFollowups adds follow-ups to the open items of an ask page in
// one batched read. idKey names the item field holding the ask ref.
func (s *Store) attachOpenAskFollowups(ctx context.Context, items []map[string]any, idKey string) error {
	var ids []string
	for _, item := range items {
		if anyStringValue(item["status"]) == "open" {
			ids = append(ids, anyStringValue(item[idKey]))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	followups, err := s.LoadAskFollowups(ctx, ids)
	if err != nil {
		return err
	}
	for _, item := range items {
		if anyStringValue(item["status"]) == "open" {
			followups[strings.TrimPrefix(anyStringValue(item[idKey]), "event:")].Attach(item)
		}
	}
	return nil
}

// askFollowupAfter reports whether a message timestamp is strictly after the
// ask's. Unparseable values fall back to text order.
func askFollowupAfter(at, askTS string) bool {
	a, errA := time.Parse(time.RFC3339Nano, at)
	b, errB := time.Parse(time.RFC3339Nano, askTS)
	if errA != nil || errB != nil {
		return at > askTS
	}
	return a.After(b)
}
