package desk

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"slices"
	"time"
)

const overdueSQL = `((follow_up_picked_up_at IS NULL AND follow_up_pickup_due_at<=?) OR follow_up_due_at<=?)`

type cursor struct {
	At int64
	ID ThreadID
	W  WorkspaceID
}

func (s *scope) List(ctx context.Context, box Mailbox, after string) (Page, error) {
	p := Page{Counts: map[Mailbox]int{"fyi": 0, "done": 0, "waiting": 0, "snoozed": 0, "inbox": 0}}
	if !s.human || s.h.ID == "" {
		return p, Forbidden
	}
	if _, ok := p.Counts[box]; !ok && box != "all" {
		return p, Invalid
	}
	var c cursor
	if after != "" {
		b, err := base64.RawURLEncoding.DecodeString(after)
		if err != nil || json.Unmarshal(b, &c) != nil {
			return p, Invalid
		}
	}
	now := time.Now().UnixNano()
	tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	const bucket = `CASE WHEN closed_at IS NOT NULL THEN 'done' WHEN tell=1 THEN 'fyi' WHEN snoozed_until>? THEN 'snoozed' WHEN turn='needs_human' OR ` + overdueSQL + ` THEN 'inbox' ELSE 'waiting' END`
	var workspaces []WorkspaceID
	var keys []cursor
	for _, w := range s.h.Workspaces {
		if !s.allows(w) {
			continue
		}
		workspaces = append(workspaces, w)
		query := "SELECT last_activity_at,thread_id FROM desk_threads t JOIN desk_asks USING(workspace_id,thread_id) WHERE workspace_id=? "
		args := []any{w}
		if box != "all" {
			query += "AND " + bucket + "=? "
			args = append(args, now, now, now, box)
		}
		if after != "" {
			query += "AND last_activity_at<=? AND (last_activity_at<? OR (thread_id,t.workspace_id)>(?,?)) "
			args = append(args, c.At, c.At, c.ID, c.W)
		}
		rows, err := tx.QueryContext(ctx, query+"ORDER BY last_activity_at DESC,thread_id LIMIT 51", args...)
		if err != nil {
			return p, err
		}
		for rows.Next() {
			t := cursor{W: w}
			err := rows.Scan(&t.At, &t.ID)
			if err != nil {
				rows.Close()
				return p, err
			}
			keys = append(keys, t)
		}
		if err = rows.Err(); err != nil {
			return p, err
		}
	}
	if err := addCounts(ctx, tx, workspaces, now, p.Counts); err != nil {
		return p, err
	}
	// Merge only keys before reading the fifty selected summaries.
	slices.SortFunc(keys, func(a, b cursor) int {
		return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(a.ID, b.ID), cmp.Compare(a.W, b.W))
	})
	if len(keys) > 50 {
		keys = keys[:50]
		p.Next = base64.RawURLEncoding.EncodeToString(pack(keys[49]))
	}
	stmt, err := tx.PrepareContext(ctx, projection+"AND thread_id=?")
	if err != nil {
		return p, err
	}
	defer stmt.Close()
	for _, k := range keys {
		t, err := scan(stmt.QueryRowContext(ctx, k.W, k.ID), k.W)
		if err != nil {
			return p, err
		}
		s.applySignal(&t)
		t.refresh(time.Unix(0, now))
		p.Threads = append(p.Threads, t)
	}
	return p, nil
}
