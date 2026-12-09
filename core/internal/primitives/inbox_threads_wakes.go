package primitives

import (
	"context"
	"strings"
)

// InboxThreadWakesLimit bounds one batched wake read to one inbox page.
const InboxThreadWakesLimit = 100

// InboxThreadWakes returns, per waiting inbox thread, the latest wake queued
// for the thread's current owner by an event on that thread's timeline. One
// query per page: a primary-key seek per thread, then a backwards seek on
// idx_agent_wakeups_thread_trigger_created for the anchor thread, bounded to
// wakes created since the inbox thread began (second-precision prefix, so
// fractional timestamps compare safely), with the trigger event checked
// against the inbox_thread_entries primary key so a wake from another inbox
// thread that shares an anchor never matches.
// Threads that are not waiting, or have no matching wake, are absent.
func (s *Store) InboxThreadWakes(ctx context.Context, threadIDs []string) (map[string]AgentWakeup, error) {
	out := map[string]AgentWakeup{}
	ids := make([]any, 0, len(threadIDs))
	seen := map[string]bool{}
	for _, id := range threadIDs {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] && len(ids) < InboxThreadWakesLimit {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if s == nil || s.db == nil || len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, inboxThreadWakesSQL(len(ids)), ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var threadID string
		wake, err := scanAgentWakeup(prefixedScanner{prefix: &threadID, row: rows})
		if err != nil {
			return nil, err
		}
		out[threadID] = wake
	}
	return out, rows.Err()
}

// prefixedScanner scans one leading column before an agent wakeup row.
type prefixedScanner struct {
	prefix *string
	row    agentWakeupScanner
}

func (p prefixedScanner) Scan(dest ...any) error {
	return p.row.Scan(append([]any{p.prefix}, dest...)...)
}

// inboxThreadWakesSQL selects the latest matching owner wake for n threads.
func inboxThreadWakesSQL(n int) string {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", n), ",")
	return `SELECT s.thread_id, w.wakeup_id, w.status, w.notification_status, w.target_handle, w.target_actor_id,
		w.workspace_id, w.workspace_name, w.thread_id, w.thread_title, w.trigger_event_id, w.trigger_created_at,
		w.trigger_text, w.refs_json, w.bridge_instance_id,
		w.failure_reason, w.created_at, w.claimed_at, w.completed_at, w.failed_at, w.read_at, w.dismissed_at, w.updated_at
		FROM inbox_thread_state s
		JOIN agent_wakeups w ON w.wakeup_id = (
			SELECT x.wakeup_id FROM agent_wakeups x
			WHERE x.thread_id = s.anchor_thread_id AND x.created_at >= substr(s.created_at, 1, 19)
			  AND x.target_actor_id = s.owner_agent_actor_id
			  AND EXISTS (SELECT 1 FROM inbox_thread_entries e WHERE e.event_id = x.trigger_event_id AND e.thread_id = s.thread_id)
			ORDER BY x.created_at DESC, x.wakeup_id DESC LIMIT 1)
		WHERE s.thread_id IN (` + placeholders + `) AND s.mailbox = 'waiting'
		  AND s.owner_agent_actor_id <> '' AND s.anchor_thread_id <> ''`
}
