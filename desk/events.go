package desk

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

var actionable = []string{"decide", "answer.corrected", "reply", "resolve", "reopen"}

type EventPage struct {
	Events     []Change `json:"events"`
	NextCursor int64    `json:"next_cursor"`
	HasMore    bool     `json:"has_more"`
	NextPollMS int      `json:"next_poll_ms"`
}
type Change struct {
	Receipt
	Seq              int64           `json:"seq"`
	DeliveryID       string          `json:"delivery_id"`
	Kind             string          `json:"kind"`
	Version          int64           `json:"version"`
	ProposalRevision int64           `json:"proposal_revision"`
	Entry            Entry           `json:"entry"`
	Answer           *Answer         `json:"answer"`
	RequestState     json.RawMessage `json:"request_state"`
	CreatedAt        time.Time       `json:"created_at"`
}

func (s *SQLiteStore) notify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *scope) Events(ctx context.Context, agent AgentID, after *int64, wait time.Duration, limit int, kinds []string) (EventPage, error) {
	if !s.agent() || agent == "" {
		return EventPage{}, Forbidden
	}
	if wait < 0 || wait > 30*time.Second || limit < 1 || limit > 100 || after != nil && *after < 0 {
		return EventPage{}, Invalid
	}
	if len(kinds) == 0 {
		kinds = actionable
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	// Another handle or process may write without closing this handle's channel.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		s.mu.Lock()
		changed := s.changed
		s.mu.Unlock()
		page := EventPage{Events: []Change{}, NextPollMS: 5000}
		err := s.write(ctx, func(tx *sql.Tx) error {
			now := time.Now().UTC()
			if _, err := tx.Exec("UPDATE desk_agents SET last_used_at=? WHERE workspace_id=? AND agent_id=? AND (last_used_at IS NULL OR last_used_at<=?)", now.UnixNano(), s.w, agent, now.Add(-30*time.Second).UnixNano()); err != nil {
				return err
			}
			if after == nil {
				return tx.QueryRow("SELECT coalesce(max(seq),0) FROM desk_outbox WHERE workspace_id=? AND agent_id=? AND actor_kind='human'", s.w, agent).Scan(&page.NextCursor)
			}
			page.NextCursor = *after
			rows, err := tx.Query(`SELECT data FROM desk_outbox WHERE workspace_id=? AND agent_id=? AND actor_kind='human'
 AND seq>? AND kind IN (SELECT value FROM json_each(?)) ORDER BY seq LIMIT ?`, s.w, agent, *after, string(pack(kinds)), limit+1)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				if len(page.Events) == limit {
					page.HasMore = true
					break
				}
				var raw []byte
				var e Change
				if err = rows.Scan(&raw); err != nil {
					return err
				}
				if err = json.Unmarshal(raw, &e); err != nil {
					return err
				}
				if e.Answer != nil && e.Answer.ProposalRevision == 0 {
					e.Answer.ProposalRevision = e.ProposalRevision
				}
				page.Events = append(page.Events, e)
				page.NextCursor = e.Seq
			}
			if err = rows.Err(); err != nil {
				return err
			}
			if err = rows.Close(); err != nil {
				return err
			}
			for _, e := range page.Events {
				if e.Kind != "reply" {
					continue
				}
				// A replay of an older reply cannot acknowledge a newer follow-up.
				if _, err = tx.Exec(`UPDATE desk_threads SET follow_up_picked_up_at=? WHERE workspace_id=? AND agent_id=? AND thread_id=?
 AND closed_at IS NULL AND turn='needs_agent' AND follow_up_version=? AND follow_up_picked_up_at IS NULL`, now.UnixNano(), s.w, agent, e.ID, e.Version); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || after == nil || wait == 0 || len(page.Events) > 0 {
			return page, err
		}
		select {
		case <-ctx.Done():
			return EventPage{}, ctx.Err()
		case <-timer.C:
			wait = 0
		case <-tick.C:
		case <-changed:
		}
	}
}
