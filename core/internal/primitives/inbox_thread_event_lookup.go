package primitives

import (
	"context"
	"encoding/json"
	"strings"
)

// inboxThreadIDsByEventBatch bounds one lookup statement; callers with more
// event ids get them resolved in several statements.
const inboxThreadIDsByEventBatch = 500

// InboxThreadIDsByEvent maps event ids to the inbox thread whose timeline
// holds them, one indexed primary-key read per id in one statement per batch.
// Ids may carry the event: prefix; the result is keyed by the bare event id,
// and events outside any inbox thread are absent. It only resolves an id, so
// reading the thread still goes through the reader's scoped thread access.
func (s *Store) InboxThreadIDsByEvent(ctx context.Context, eventIDs []string) (map[string]string, error) {
	out := map[string]string{}
	ids := make([]string, 0, len(eventIDs))
	for _, id := range eventIDs {
		if id = strings.TrimPrefix(strings.TrimSpace(id), "event:"); id != "" {
			ids = append(ids, id)
		}
	}
	ids = uniqueSortedStrings(ids)
	for start := 0; start < len(ids); start += inboxThreadIDsByEventBatch {
		end := min(start+inboxThreadIDsByEventBatch, len(ids))
		encoded, _ := json.Marshal(ids[start:end])
		rows, err := s.db.QueryContext(ctx, `SELECT en.event_id,en.thread_id FROM json_each(?) k
			CROSS JOIN inbox_thread_entries en ON en.event_id=k.value`, string(encoded))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var eventID, threadID string
			if err = rows.Scan(&eventID, &threadID); err != nil {
				rows.Close()
				return nil, err
			}
			if threadID != "" {
				out[eventID] = threadID
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
