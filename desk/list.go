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

type cursor struct {
	At int64
	ID ThreadID
	W  WorkspaceID
}

func (s *scope) List(ctx context.Context, box Mailbox, after string) (Page, error) {
	p := Page{Counts: map[Mailbox]int{"done": 0, "waiting": 0, "snoozed": 0, "inbox": 0}}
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
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	const bucket = `CASE WHEN closed_at IS NOT NULL THEN 'done' WHEN snoozed_until>? THEN 'snoozed' WHEN turn='needs_human' THEN 'inbox' ELSE 'waiting' END`
	var keys []cursor
	for _, w := range s.h.Workspaces {
		if !s.allows(w) {
			continue
		}
		// Count bounded ranges in covering indexes, including expired snoozes.
		var done, snoozed, inbox, waiting int
		err := tx.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM desk_threads WHERE workspace_id=?1 AND closed_at IS NOT NULL),
 (SELECT count(*) FROM desk_threads WHERE workspace_id=?1 AND closed_at IS NULL AND snoozed_until>?2),
 (SELECT count(*) FROM desk_threads WHERE workspace_id=?1 AND closed_at IS NULL AND turn='needs_human' AND coalesce(snoozed_until,0)<=?2),
 (SELECT count(*) FROM desk_threads WHERE workspace_id=?1 AND closed_at IS NULL AND turn='needs_agent' AND coalesce(snoozed_until,0)<=?2)`, w, now).Scan(&done, &snoozed, &inbox, &waiting)
		if err != nil {
			return p, err
		}
		p.Counts["done"] += done
		p.Counts["snoozed"] += snoozed
		p.Counts["inbox"] += inbox
		p.Counts["waiting"] += waiting
		query := "SELECT last_activity_at,thread_id FROM desk_threads t WHERE workspace_id=? "
		args := []any{w}
		if box != "all" {
			query += "AND " + bucket + "=? "
			args = append(args, now, box)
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
		p.Threads = append(p.Threads, t)
	}
	return p, nil
}
