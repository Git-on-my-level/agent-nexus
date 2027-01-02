package desk

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"slices"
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

// Other processes cannot signal changed. A WAL change invalidates cached
// snapshots even for clients that only use nonblocking polls.
type cachedHead struct {
	seq   int64
	stamp walStamp
}

type walStamp struct {
	modified time.Time
	size     int64
}

func (s *SQLiteStore) snapshot() walStamp {
	if s.wal == "" {
		return walStamp{}
	}
	info, err := os.Stat(s.wal)
	if err != nil {
		return walStamp{modified: time.Now()}
	}
	return walStamp{info.ModTime(), info.Size()}
}

func (s *scope) notify(head eventHead) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if head > 0 {
		h := s.heads[s.w]
		h.seq = max(h.seq, int64(head))
		s.heads[s.w] = h
	}
	s.revisions[s.w]++
	close(s.changed)
	s.changed = make(chan struct{})
}

// Idle polls must not acquire the writer just to refresh online status.
// Keep their latest signal available to inbox projections in this process.
func (s *scope) signal(ctx context.Context, agent AgentID, idle bool) error {
	a := Agent{agent, s.w}
	now := time.Now().UTC()
	s.mu.Lock()
	if now.Sub(s.active[a]) < 30*time.Second {
		s.mu.Unlock()
		return nil
	}
	if idle {
		s.active[a] = now
	}
	s.mu.Unlock()
	if idle {
		return nil
	}
	_, err := s.db.ExecContext(ctx, "UPDATE desk_agents SET last_used_at=? WHERE workspace_id=? AND agent_id=? AND (last_used_at IS NULL OR last_used_at<=?)", now.UnixNano(), s.w, agent, now.Add(-30*time.Second).UnixNano())
	if err == nil {
		s.mu.Lock()
		if now.After(s.active[a]) {
			s.active[a] = now
		}
		s.mu.Unlock()
	}
	return err
}

func (s *scope) applySignal(t *Thread) {
	s.mu.RLock()
	at := s.active[Agent{t.Agent, t.Workspace}]
	s.mu.RUnlock()
	if !at.IsZero() && (t.lastUsed == nil || at.After(*t.lastUsed)) {
		t.lastUsed = &at
	}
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
	page := EventPage{Events: []Change{}, NextPollMS: 5000}
	if after == nil {
		if err := s.signal(ctx, agent, false); err != nil {
			return page, err
		}
		if _, err := s.eventHead(ctx); err != nil {
			return page, err
		}
		err := s.db.QueryRowContext(ctx, "SELECT coalesce(max(seq),0) FROM desk_outbox WHERE workspace_id=? AND agent_id=? AND actor_kind='human'", s.w, agent).Scan(&page.NextCursor)
		return page, err
	}
	page.NextCursor = *after
	var timeout, tick <-chan time.Time
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		timeout = timer.C
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		if err := ctx.Err(); err != nil {
			return EventPage{}, err
		}
		// Subscribe before inspecting the head so commits cannot slip past the wait.
		changed := s.Changed()
		head, err := s.eventHead(ctx)
		if err == nil {
			err = s.signal(ctx, agent, *after >= head)
		}
		if err == nil && page.NextCursor < head {
			err = s.readEvents(ctx, agent, page.NextCursor, limit, kinds, &page)
		}
		if err != nil || wait == 0 || len(page.Events) > 0 || page.NextCursor > *after {
			return page, err
		}
		select {
		case <-ctx.Done():
			return EventPage{}, ctx.Err()
		case <-timeout:
			wait = 0
		case <-tick:
		case <-changed:
		}
	}
}

func (s *scope) eventHead(ctx context.Context) (int64, error) {
	if s.sharedMem {
		var seq int64
		if err := s.db.QueryRowContext(ctx, "SELECT coalesce(max(seq),0) FROM desk_outbox WHERE workspace_id=?", s.w).Scan(&seq); err != nil {
			return 0, err
		}
		return seq, nil
	}
	lookup := func() (cachedHead, bool) {
		stamp := s.snapshot()
		s.mu.RLock()
		h, ok := s.heads[s.w]
		s.mu.RUnlock()
		return h, ok && h.stamp == stamp
	}
	if h, ok := lookup(); ok {
		return h.seq, nil
	}
	// Coalesce concurrent cold polls. Never hold mu while waiting on SQLite.
	s.seed.Lock()
	defer s.seed.Unlock()
	if h, ok := lookup(); ok {
		return h.seq, nil
	}
	stamp := s.snapshot()
	var seq int64
	if err := s.db.QueryRowContext(ctx, "SELECT coalesce(max(seq),0) FROM desk_outbox WHERE workspace_id=?", s.w).Scan(&seq); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// A commit may have published a higher sequence during the SELECT.
	seq = max(seq, s.heads[s.w].seq)
	s.heads[s.w] = cachedHead{seq, stamp}
	return seq, nil
}

func (s *scope) readEvents(ctx context.Context, agent AgentID, after int64, limit int, kinds []string, page *EventPage) error {
	cursor := after
	kindsJSON := string(pack(kinds))
	for {
		remaining := limit - len(page.Events)
		rows, err := s.db.QueryContext(ctx, `SELECT seq,data FROM desk_outbox WHERE workspace_id=? AND agent_id=? AND actor_kind='human'
 AND seq>? AND kind IN (SELECT value FROM json_each(?)) ORDER BY seq LIMIT ?`, s.w, agent, cursor, kindsJSON, remaining+1)
		if err != nil {
			return err
		}
		var scanned int
		var lastSeq int64
		var done bool
		for rows.Next() {
			scanned++
			var seq int64
			var raw []byte
			if err = rows.Scan(&seq, &raw); err != nil {
				rows.Close()
				return err
			}
			lastSeq = seq
			var e Change
			if err = json.Unmarshal(raw, &e); err != nil {
				// Skip a corrupt outbox blob and advance past its seq so one bad row cannot stick the feed.
				if len(page.Events) < limit {
					page.NextCursor = seq
				}
				continue
			}
			if len(page.Events) == limit {
				page.HasMore = true
				done = true
				break
			}
			if e.Answer != nil && e.Answer.ProposalRevision == 0 {
				e.Answer.ProposalRevision = e.ProposalRevision
			}
			page.Events = append(page.Events, e)
			page.NextCursor = e.Seq
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err = rows.Close(); err != nil {
			return err
		}
		if done || scanned < remaining+1 {
			break
		}
		cursor = lastSeq
	}
	if !slices.ContainsFunc(page.Events, func(e Change) bool { return e.Kind == "reply" }) {
		return nil
	}
	// Best-effort pickup timestamp; never discard an already-read page if the writer is busy.
	_ = s.write(ctx, func(tx *sql.Tx) error {
		now := time.Now()
		for _, e := range page.Events {
			if e.Kind != "reply" {
				continue
			}
			// A replay of an older reply cannot acknowledge a newer follow-up.
			if _, err := tx.Exec(`UPDATE desk_threads SET follow_up_picked_up_at=? WHERE workspace_id=? AND agent_id=? AND thread_id=?
 AND closed_at IS NULL AND turn='needs_agent' AND follow_up_version=? AND follow_up_picked_up_at IS NULL`, now.UnixNano(), s.w, agent, e.ID, e.Version); err != nil {
				return err
			}
		}
		return nil
	})
	return nil
}
