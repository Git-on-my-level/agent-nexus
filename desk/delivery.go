package desk

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

const MaxAttempts = 5

func (s *scope) Claim(ctx context.Context, a AgentID, now time.Time) (o OutboxEvent, err error) {
	if !s.agent() {
		return o, Forbidden
	}
	empty := false
	err = s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE desk_deliveries SET status='failed',lease_until=NULL WHERE workspace_id=? AND agent_id=? AND status='delivered' AND next_attempt_at<=? AND attempts>=?", s.w, a, now.UnixNano(), MaxAttempts); err != nil {
			return err
		}
		const maxCorruptSkips = 20
		for range maxCorruptSkips {
			var id string
			var data []byte
			var attempts int
			err := tx.QueryRow(`SELECT d.id,data,attempts FROM desk_deliveries d JOIN desk_outbox USING(workspace_id,id) WHERE d.workspace_id=? AND d.agent_id=? AND status IN ('recorded','delivered') AND next_attempt_at<=? ORDER BY next_attempt_at,d.id LIMIT 1`, s.w, a, now.UnixNano()).Scan(&id, &data, &attempts)
			if err == sql.ErrNoRows {
				empty = true
				return nil
			}
			if err != nil {
				return err
			}
			o = OutboxEvent{}
			if err = json.Unmarshal(data, &o); err != nil {
				if _, uerr := tx.Exec("UPDATE desk_deliveries SET status='failed',lease_until=NULL WHERE workspace_id=? AND id=?", s.w, id); uerr != nil {
					return uerr
				}
				continue
			}
			o.Attempts = attempts + 1
			o.LeaseUntil = now.Add(30 * time.Second)
			return checked(tx.Exec("UPDATE desk_deliveries SET attempts=?,lease_until=?,next_attempt_at=?,status='delivered' WHERE workspace_id=? AND id=?", o.Attempts, o.LeaseUntil.UnixNano(), o.LeaseUntil.UnixNano(), s.w, o.DeliveryID))
		}
		empty = true
		return nil
	})
	if empty && err == nil {
		err = sql.ErrNoRows
	}
	return
}
func (s *scope) Ack(ctx context.Context, a AgentID, id string, attempts int, now time.Time) error {
	if !s.agent() {
		return Forbidden
	}
	if attempts < 1 {
		return Invalid
	}
	return checked(s.db.ExecContext(ctx, `UPDATE desk_deliveries SET status='acknowledged',acknowledged_at=coalesce(acknowledged_at,?),lease_until=NULL WHERE workspace_id=? AND agent_id=? AND id=? AND attempts=? AND (status='acknowledged' OR status='delivered' AND lease_until>?)`, now.UnixNano(), s.w, a, id, attempts, now.UnixNano()))
}

// PruneTerminalDeliveries deletes acknowledged and failed delivery rows older
// than 7 days while leaving recorded and in-flight delivered rows intact.
func (s *SQLiteStore) PruneTerminalDeliveries(ctx context.Context, now time.Time) (int64, error) {
	cutoff := now.Add(-7 * 24 * time.Hour).UnixNano()
	var deleted int64
	err := s.write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM desk_deliveries
 WHERE status IN ('acknowledged', 'failed')
   AND coalesce(acknowledged_at, next_attempt_at) < ?`, cutoff)
		if err != nil {
			return err
		}
		deleted, err = res.RowsAffected()
		return err
	})
	return deleted, err
}
