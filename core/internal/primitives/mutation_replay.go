package primitives

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"agent-nexus-core/internal/resourceaccess"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var ErrMutationReplayConflict = fmt.Errorf("%w: idempotency key conflicts with an existing receipt", ErrConflict)

// ExecuteWithReplay atomically commits an audited mutation and its public result.
// Nested primitive transactions remain scoped savepoints, including default-board
// creation, revision content and projection maintenance. No legacy ID adoption.
func (s *Store) ExecuteWithReplay(ctx context.Context, scope, actor, key, hash string, status int, run func(context.Context) (map[string]any, error)) (IdempotencyReplay, error) {
	return s.executeWithReplayStatus(ctx, scope, actor, key, hash, func(ctx context.Context) (int, map[string]any, error) {
		out, err := run(ctx)
		return status, out, err
	})
}

func (s *Store) executeWithReplayStatus(ctx context.Context, scope, actor, key, hash string, run func(context.Context) (int, map[string]any, error)) (IdempotencyReplay, error) {

	if s.quota.enabled() && !replayOwnsQuota(ctx, s) {
		end := InboxPhase(ctx, "quota_mutex")
		s.quotaMu.Lock()
		end()
		defer s.quotaMu.Unlock()
		ctx = context.WithValue(ctx, replayQuotaKey{}, s)
	}
	var out IdempotencyReplay
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *resourceaccess.Tx) error {
		// Establish a write snapshot before reading a replay, avoiding read-upgrade
		// contention among simultaneous exact retries.
		endLookup := InboxPhase(ctx, "replay_lookup")
		defer endLookup()
		if _, err := tx.ExecContext(ctx, `UPDATE idempotency_replays SET request_hash=request_hash WHERE scope=? AND actor_id=? AND request_key=?`, scope, actor, key); err != nil {
			return err
		}
		var raw string
		err := tx.QueryRowContext(ctx, `SELECT request_hash,response_status,response_json FROM idempotency_replays WHERE scope=? AND actor_id=? AND request_key=?`, scope, actor, key).Scan(&out.RequestHash, &out.Status, &raw)
		endLookup()
		if err == nil {
			if out.RequestHash != hash {
				return ErrMutationReplayConflict
			}
			return decodeMutationReceipt([]byte(raw), &out.Response)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		status, response, err := run(ctx)
		if err != nil {
			return err
		}
		endReceipt := InboxPhase(ctx, "receipt")
		defer endReceipt()
		encoded, err := json.Marshal(response)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO idempotency_replays(scope,actor_id,request_key,request_hash,response_status,response_json) VALUES(?,?,?,?,?,?)`, scope, actor, key, hash, status, string(encoded)); err != nil {
			// A current scoped read can hide an occupied key whose original
			// receipt now references inaccessible resources. Never replace it or
			// report an uncertain server failure; the transaction must roll back.
			var constraint *sqlite.Error
			if errors.As(err, &constraint) && (constraint.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || constraint.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY) {
				return ErrMutationReplayConflict
			}
			return err
		}
		out = IdempotencyReplay{RequestHash: hash, Status: status}
		// Return the stored JSON representation on the first send too. Typed
		// nested values otherwise encode in a different field order on replay.
		return decodeMutationReceipt(encoded, &out.Response)
	})
	return out, err
}

type replayQuotaKey struct{}

func replayOwnsQuota(ctx context.Context, s *Store) bool { return ctx.Value(replayQuotaKey{}) == s }

func decodeMutationReceipt(raw []byte, response *map[string]any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber() // Preserve integer receipts without float64 rounding.
	return decoder.Decode(response)
}
