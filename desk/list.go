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
	const baseSelect = "SELECT t.last_activity_at,t.thread_id FROM desk_threads t JOIN desk_asks q USING(workspace_id,thread_id) WHERE t.workspace_id=? "
	type branch struct {
		where string
		args  []any
	}
	branchesFor := func(w WorkspaceID) []branch {
		switch box {
		case "all":
			return []branch{{args: []any{w}}}
		case "done":
			return []branch{{where: "AND t.closed_at IS NOT NULL ", args: []any{w}}}
		case "fyi":
			return []branch{{where: "AND t.closed_at IS NULL AND q.tell=1 ", args: []any{w}}}
		case "snoozed":
			return []branch{{where: "AND t.closed_at IS NULL AND q.tell=0 AND t.snoozed_until>? ", args: []any{w, now}}}
		case "inbox":
			return []branch{
				{
					where: "AND t.closed_at IS NULL AND t.turn='needs_human' AND coalesce(t.snoozed_until,0)<=? AND q.tell=0 ",
					args:  []any{w, now},
				},
				{
					where: "AND t.closed_at IS NULL AND t.turn='needs_agent' AND t.follow_up_due_at IS NOT NULL AND coalesce(t.snoozed_until,0)<=? AND " + overdueSQL + " AND q.tell=0 ",
					args:  []any{w, now, now, now},
				},
			}
		case "waiting":
			return []branch{{
				where: "AND t.closed_at IS NULL AND t.turn='needs_agent' AND coalesce(t.snoozed_until,0)<=? " +
					"AND (t.follow_up_due_at IS NULL OR t.follow_up_due_at>?) " +
					"AND (t.follow_up_picked_up_at IS NOT NULL OR t.follow_up_pickup_due_at IS NULL OR t.follow_up_pickup_due_at>?) " +
					"AND q.tell=0 ",
				args: []any{w, now, now, now},
			}}
		}
		return nil
	}
	var workspaces []WorkspaceID
	var keys []cursor
	for _, w := range s.h.Workspaces {
		if !s.allows(w) {
			continue
		}
		workspaces = append(workspaces, w)
		for _, br := range branchesFor(w) {
			query := baseSelect + br.where
			args := br.args
			if after != "" {
				query += "AND t.last_activity_at<=? AND (t.last_activity_at<? OR (t.thread_id,t.workspace_id)>(?,?)) "
				args = append(args, c.At, c.At, c.ID, c.W)
			}
			rows, err := tx.QueryContext(ctx, query+"ORDER BY t.last_activity_at DESC,t.thread_id LIMIT 51", args...)
			if err != nil {
				return p, err
			}
			for rows.Next() {
				t := cursor{W: w}
				if err := rows.Scan(&t.At, &t.ID); err != nil {
					rows.Close()
					return p, err
				}
				keys = append(keys, t)
			}
			if err = rows.Err(); err != nil {
				return p, err
			}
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
