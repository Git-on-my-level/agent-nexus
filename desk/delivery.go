package desk

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"time"
)

const MaxAttempts = 5

func (s *scope) Claim(ctx context.Context, a AgentID, now time.Time) (o OutboxEvent, err error) {
	if !s.agent() {
		return o, Forbidden
	}
	empty := false
	var failed []string
	err = s.write(ctx, func(tx *sql.Tx) error {
		var err error
		if failed, err = failExhausted(tx, s.w, a, now); err != nil {
			return err
		}
		var data []byte
		var attempts int
		err = tx.QueryRow(`SELECT data,attempts FROM desk_deliveries d JOIN desk_outbox USING(workspace_id,id) WHERE d.workspace_id=? AND d.agent_id=? AND status IN ('recorded','delivered') AND next_attempt_at<=? ORDER BY next_attempt_at,id LIMIT 1`, s.w, a, now.UnixNano()).Scan(&data, &attempts)
		if err == sql.ErrNoRows {
			empty = true
			return nil
		}
		if err != nil {
			return err
		}
		if err = json.Unmarshal(data, &o); err != nil {
			return err
		}
		o.Attempts = attempts + 1
		o.LeaseUntil = now.Add(30 * time.Second)
		return checked(tx.Exec("UPDATE desk_deliveries SET attempts=?,lease_until=?,next_attempt_at=?,status='delivered' WHERE workspace_id=? AND id=?", o.Attempts, o.LeaseUntil.UnixNano(), o.LeaseUntil.UnixNano(), s.w, o.DeliveryID))
	})
	if err == nil {
		for _, id := range failed {
			slog.ErrorContext(ctx, "desk delivery failed: no acknowledgement after the last attempt", "workspace_id", s.w, "agent_id", a, "delivery_id", id, "attempts", MaxAttempts)
		}
	}
	if empty && err == nil {
		err = sql.ErrNoRows
	}
	return
}

// failExhausted gives up on deliveries whose last attempt lapsed.
func failExhausted(tx *sql.Tx, w WorkspaceID, a AgentID, now time.Time) ([]string, error) {
	rows, err := tx.Query("UPDATE desk_deliveries SET status='failed',lease_until=NULL WHERE workspace_id=? AND agent_id=? AND status='delivered' AND next_attempt_at<=? AND attempts>=? RETURNING id", w, a, now.UnixNano(), MaxAttempts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// FailedDeliveries counts the agent's deliveries that will not be offered
// again, including those no later claim has marked failed yet. Their events
// stay readable in the event feed.
func (s *scope) FailedDeliveries(ctx context.Context, a AgentID, now time.Time) (n int, err error) {
	if !s.agent() {
		return 0, Forbidden
	}
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM desk_deliveries WHERE workspace_id=? AND agent_id=? AND (status='failed' OR status='delivered' AND next_attempt_at<=? AND attempts>=?)", s.w, a, now.UnixNano(), MaxAttempts).Scan(&n)
	return
}
func (s *scope) Ack(ctx context.Context, a AgentID, id string, now time.Time) error {
	if !s.agent() {
		return Forbidden
	}
	return checked(s.db.ExecContext(ctx, `UPDATE desk_deliveries SET status='acknowledged',acknowledged_at=coalesce(acknowledged_at,?),lease_until=NULL WHERE workspace_id=? AND agent_id=? AND id=? AND (status='acknowledged' OR status='delivered' AND lease_until>?)`, now.UnixNano(), s.w, a, id, now.UnixNano()))
}
