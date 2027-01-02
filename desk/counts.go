package desk

import (
	"context"
	"database/sql"
	"time"
)

// Node zero holds totals before snoozing. Positive nodes form a sparse
// reverse Fenwick tree over Unix nanoseconds. Node x covers deadlines in
// [x, x+lowbit(x)). A write clears successive low bits to visit ancestors.
// A read starts just after now and skips whole intervals to the end of
// int64 time. Both visit at most 63 nodes, even if all snoozes expire at once.
// Rebuilt on every Open so an older binary writing during a rollback cannot
// leave stale counts behind after roll-forward.
func ensureCountsSchema(tx *sql.Tx) error {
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
END;`)
	return err
}

const rebuildBucketCountsQuery = `
WITH RECURSIVE buckets(w,b,x) AS (
 SELECT workspace_id,CASE WHEN closed_at IS NOT NULL THEN 'done'
 WHEN tell=1 THEN 'fyi' WHEN turn='needs_human' THEN 'inbox' ELSE 'waiting' END,
 CASE WHEN closed_at IS NULL AND tell=0 THEN max(coalesce(snoozed_until,0),0) ELSE 0 END
 FROM desk_threads JOIN desk_asks USING(workspace_id,thread_id)
 UNION ALL SELECT w,b,x & (x-1) FROM buckets WHERE x>0
)
SELECT w,'',b,x,count(*) FROM buckets GROUP BY w,b,x`

const rebuildUnansweredCountsQuery = `
SELECT t.workspace_id,t.agent_id,'unanswered',0,count(*) FROM desk_threads t
JOIN desk_asks USING(workspace_id,thread_id)
WHERE closed_at IS NULL AND tell=0 AND NOT EXISTS(
 SELECT 1 FROM desk_answers a WHERE a.workspace_id=t.workspace_id AND a.thread_id=t.thread_id AND a.seq>t.answer_floor)
GROUP BY t.workspace_id,t.agent_id`

func rebuildCountsTx(tx *sql.Tx) error {
	_, err := tx.Exec(`
DELETE FROM desk_counts;
INSERT INTO desk_counts ` + rebuildBucketCountsQuery + `;
INSERT INTO desk_counts ` + rebuildUnansweredCountsQuery + `;`)
	return err
}

func migrateCounts(tx *sql.Tx) error {
	if err := ensureCountsSchema(tx); err != nil {
		return err
	}
	return rebuildCountsTx(tx)
}

// rebuildCounts computes the full Fenwick aggregates on the read pool so
// restarts do not hold the single writer lock across the full table scan.
// Before swapping the precomputed rows under the writer lock, it validates
// both local write counters (start/done, catching in-flight and new local
// commits) and SQLite's PRAGMA data_version (catching cross-handle commits),
// falling back to an in-transaction rebuild if any write intervened.
func (s *SQLiteStore) rebuildCounts(ctx context.Context) error {
	return s.rebuildCountsWithHook(ctx, nil)
}

func (s *SQLiteStore) rebuildCountsWithHook(ctx context.Context, afterRead func()) error {
	type countRow struct {
		ws     string
		agent  string
		bucket string
		node   int64
		n      int
	}
	var rowsData []countRow
	var startBefore, doneBefore uint64
	var dvBefore int64
	var computed bool
	for range 3 {
		if err := s.db.DB.QueryRowContext(ctx, "PRAGMA data_version").Scan(&dvBefore); err != nil {
			return err
		}
		startBefore = s.writeStart.Load()
		doneBefore = s.writeDone.Load()
		if startBefore != doneBefore {
			continue
		}
		rowsData = rowsData[:0]
		tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return err
		}
		scanQuery := func(q string) error {
			rows, err := tx.QueryContext(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var r countRow
				if err := rows.Scan(&r.ws, &r.agent, &r.bucket, &r.node, &r.n); err != nil {
					return err
				}
				rowsData = append(rowsData, r)
			}
			return rows.Err()
		}
		err = scanQuery(rebuildBucketCountsQuery)
		if err == nil {
			err = scanQuery(rebuildUnansweredCountsQuery)
		}
		_ = tx.Rollback()
		if err != nil {
			return err
		}
		if s.writeStart.Load() == startBefore && s.writeDone.Load() == doneBefore {
			computed = true
			break
		}
	}
	if afterRead != nil {
		afterRead()
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var dvNow int64
		if err := tx.QueryRowContext(ctx, "PRAGMA data_version").Scan(&dvNow); err != nil {
			return err
		}
		// write() incremented writeStart by 1 on entry; writeDone has not been
		// incremented yet. Any local write (started before or after sampling)
		// or any cross-handle commit (changing data_version) triggers fallback.
		if !computed || dvNow != dvBefore || s.writeStart.Load() != startBefore+1 || s.writeDone.Load() != doneBefore {
			return rebuildCountsTx(tx)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM desk_counts"); err != nil {
			return err
		}
		if len(rowsData) == 0 {
			return nil
		}
		stmt, err := tx.PrepareContext(ctx, "INSERT INTO desk_counts VALUES(?,?,?,?,?)")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, r := range rowsData {
			if _, err := stmt.ExecContext(ctx, r.ws, r.agent, r.bucket, r.node, r.n); err != nil {
				return err
			}
		}
		return nil
	})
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

// MailboxCounts returns per-workspace mailbox totals from desk_counts plus
// live overdue follow-up adjustments, avoiding a full-table thread scan.
func (s *SQLiteStore) MailboxCounts(ctx context.Context, workspaces []WorkspaceID) (map[WorkspaceID]map[Mailbox]int, error) {
	out := make(map[WorkspaceID]map[Mailbox]int)
	if len(workspaces) == 0 {
		return out, nil
	}
	now := time.Now().UnixNano()
	tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	nodes := []int64{0}
	for x := now + 1; x > 0; x += x & -x {
		nodes = append(nodes, x)
	}
	wsJSON := string(pack(workspaces))
	rows, err := tx.QueryContext(ctx, `SELECT workspace_id,bucket,node,n FROM json_each(?) w
		CROSS JOIN json_each(CASE WHEN EXISTS(
			SELECT 1 FROM desk_counts WHERE workspace_id=w.value AND agent_id='' AND node>0
		) THEN ? ELSE '[0]' END) x
		CROSS JOIN desk_counts
		WHERE workspace_id=w.value AND agent_id='' AND node=x.value`,
		wsJSON, string(pack(nodes)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ensure := func(ws WorkspaceID) map[Mailbox]int {
		m := out[ws]
		if m == nil {
			m = map[Mailbox]int{}
			out[ws] = m
		}
		return m
	}
	for rows.Next() {
		var ws WorkspaceID
		var box Mailbox
		var node int64
		var n int
		if err := rows.Scan(&ws, &box, &node, &n); err != nil {
			return nil, err
		}
		m := ensure(ws)
		if node == 0 {
			m[box] += n
		} else {
			m[box] -= n
			m["snoozed"] += n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	orows, err := tx.QueryContext(ctx, `SELECT workspace_id,count(*) FROM json_each(?) w CROSS JOIN desk_threads
 WHERE workspace_id=w.value AND closed_at IS NULL AND turn='needs_agent'
 AND follow_up_due_at IS NOT NULL AND coalesce(snoozed_until,0)<=? AND `+overdueSQL+` GROUP BY workspace_id`,
		wsJSON, now, now, now)
	if err != nil {
		return nil, err
	}
	defer orows.Close()
	for orows.Next() {
		var ws WorkspaceID
		var overdue int
		if err := orows.Scan(&ws, &overdue); err != nil {
			return nil, err
		}
		if overdue > 0 {
			m := ensure(ws)
			m["waiting"] -= overdue
			m["inbox"] += overdue
		}
	}
	if err := orows.Err(); err != nil {
		return nil, err
	}
	for ws, m := range out {
		for box, n := range m {
			if n == 0 {
				delete(m, box)
			}
		}
		if len(m) == 0 {
			delete(out, ws)
		}
	}
	return out, nil
}
