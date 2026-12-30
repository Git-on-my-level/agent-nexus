package desk

import (
	"context"
	"database/sql"
)

// Node zero holds totals before snoozing. Positive nodes form a sparse
// reverse Fenwick tree over Unix nanoseconds. Node x covers deadlines in
// [x, x+lowbit(x)). A write clears successive low bits to visit ancestors.
// A read starts just after now and skips whole intervals to the end of
// int64 time. Both visit at most 63 nodes, even if all snoozes expire at once.
// Rebuilt on every Open so an older binary writing during a rollback cannot
// leave stale counts behind after roll-forward.
func migrateCounts(tx *sql.Tx) error {
	if err := migrateTurns(tx); err != nil {
		return err
	}
	if err := migrateInbox(tx); err != nil {
		return err
	}
	_, err := tx.Exec(`
CREATE TABLE IF NOT EXISTS desk_counts(
 workspace_id TEXT, agent_id TEXT, bucket TEXT, node INTEGER, n INTEGER NOT NULL,
 PRIMARY KEY(workspace_id,agent_id,node,bucket)
) WITHOUT ROWID;
CREATE TRIGGER IF NOT EXISTS prune_counts AFTER UPDATE ON desk_counts WHEN NEW.n=0
BEGIN
 DELETE FROM desk_counts WHERE workspace_id=NEW.workspace_id AND agent_id=NEW.agent_id
 AND node=NEW.node AND bucket=NEW.bucket;
END;
DELETE FROM desk_counts;
WITH RECURSIVE buckets(w,b,x) AS (
 SELECT workspace_id,CASE WHEN closed_at IS NOT NULL THEN 'done'
 WHEN tell=1 THEN 'fyi' WHEN turn='needs_human' THEN 'inbox' ELSE 'waiting' END,
 CASE WHEN closed_at IS NULL AND tell=0 THEN max(coalesce(snoozed_until,0),0) ELSE 0 END
 FROM desk_threads JOIN desk_asks USING(workspace_id,thread_id)
 UNION ALL SELECT w,b,x & (x-1) FROM buckets WHERE x>0
)
INSERT INTO desk_counts SELECT w,'',b,x,count(*) FROM buckets GROUP BY w,b,x;
INSERT INTO desk_counts
 SELECT t.workspace_id,t.agent_id,'unanswered',0,count(*) FROM desk_threads t
 JOIN desk_asks USING(workspace_id,thread_id)
 WHERE closed_at IS NULL AND tell=0 AND NOT EXISTS(
 SELECT 1 FROM desk_answers a WHERE a.workspace_id=t.workspace_id AND a.thread_id=t.thread_id AND a.seq>t.answer_floor)
 GROUP BY t.workspace_id,t.agent_id;`)
	return err
}

func countKey(t Thread) (Mailbox, int64) {
	var deadline int64
	if t.AskID != "" && t.ClosedAt == nil && t.SnoozedUntil != nil {
		deadline = max(0, t.SnoozedUntil.UnixNano())
	}
	t.SnoozedUntil, t.FollowUpPickupDueAt, t.FollowUpDueAt = nil, nil, nil
	return t.Mailbox(t.Last.At), deadline
}

func updateCounts(tx *sql.Tx, before, after Thread) error {
	change := func(agent AgentID, box Mailbox, node int64, delta int) error {
		if err := migrateInbox(tx); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO desk_counts VALUES(?,?,?,?,?)
			ON CONFLICT DO UPDATE SET n=n+excluded.n`, after.Workspace, agent, box, node, delta)
		return err
	}
	old, from := countKey(before)
	next, to := countKey(after)
	for from > 0 {
		if err := change("", old, from, -1); err != nil {
			return err
		}
		from &= from - 1
	}
	for to > 0 {
		if err := change("", next, to, 1); err != nil {
			return err
		}
		to &= to - 1
	}
	if before.Version == 0 || old != next {
		if before.Version != 0 {
			if err := change("", old, 0, -1); err != nil {
				return err
			}
		}
		if err := change("", next, 0, 1); err != nil {
			return err
		}
	}
	// A relay answers the agent's ask but leaves it in the human inbox.
	unanswered := func(t Thread) bool {
		return t.AskID != "" && t.ClosedAt == nil && len(t.Answers) == 0
	}
	if unanswered(before) == unanswered(after) {
		return nil
	}
	if unanswered(after) {
		return change(after.Agent, "unanswered", 0, 1)
	}
	return change(after.Agent, "unanswered", 0, -1)
}

func addCounts(ctx context.Context, tx *sql.Tx, workspaces []WorkspaceID, now int64, counts map[Mailbox]int) error {
	nodes := []int64{0}
	for x := now + 1; x > 0; x += x & -x {
		nodes = append(nodes, x)
	}
	// Batch authorized workspaces. Probe node zero alone when there are
	// no deadlines. CROSS JOIN keeps both bounded inputs before the PK lookup.
	rows, err := tx.QueryContext(ctx, `SELECT bucket,node,n FROM json_each(?) w
		CROSS JOIN json_each(CASE WHEN EXISTS(
			SELECT 1 FROM desk_counts WHERE workspace_id=w.value AND agent_id='' AND node>0
		) THEN ? ELSE '[0]' END) x
		CROSS JOIN desk_counts
		WHERE workspace_id=w.value AND agent_id='' AND node=x.value`,
		string(pack(workspaces)), string(pack(nodes)))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var box Mailbox
		var node int64
		var n int
		if err := rows.Scan(&box, &node, &n); err != nil {
			return err
		}
		if node == 0 {
			counts[box] += n
		} else {
			counts[box] -= n
			counts["snoozed"] += n
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Adjust only unsnoozed waiting threads. Pickup changes this projection
	// at read time without rewriting the mailbox totals.
	var overdue int
	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM json_each(?) w CROSS JOIN desk_threads
 WHERE workspace_id=w.value AND closed_at IS NULL AND turn='needs_agent'
 AND follow_up_due_at IS NOT NULL AND coalesce(snoozed_until,0)<=? AND `+overdueSQL, string(pack(workspaces)), now, now, now).Scan(&overdue)
	counts["waiting"] -= overdue
	counts["inbox"] += overdue
	return err
}
