package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// MaxOperatingRulingWithdrawals bounds one withdrawal request.
const MaxOperatingRulingWithdrawals = 200

// ErrRulingNotYours rejects an agent withdrawing a proposal it did not make.
var ErrRulingNotYours = errors.New("only the proposer or a human may withdraw this proposal")

// ErrRulingStillReferenced reports a referrer the caller may not see.
var ErrRulingStillReferenced = errors.New("conflict: a ruling you cannot see still refers to one of these proposals")

// WithdrawOperatingRulings removes unconfirmed proposals together with their
// names, so a merged ruling can carry those names. Each withdrawn row is kept
// whole in standing_ruling_withdrawals, so its text is never lost. Only proposals can be withdrawn: an
// active or retired ruling changes through a human revoke or a superseding
// ruling. An agent withdraws only its own proposals; a human may withdraw any.
//
// The set is withdrawn atomically. A proposal outside the set that still
// relates to one inside it fails the request, so no remaining row points at a
// missing ruling.
func (s *Store) WithdrawOperatingRulings(ctx context.Context, actor string, human bool, ids []string, now time.Time) ([]OperatingRuling, error) {
	return s.WithdrawOperatingRulingsAudited(ctx, actor, human, ids, "", "", now)
}

// WithdrawOperatingRulingsAudited withdraws proposals. A non-author agent may
// withdraw when supersededBy is an active ruling in the same scope and topic,
// reason explains why, and the agent is the workspace ops agent.
func (s *Store) WithdrawOperatingRulingsAudited(ctx context.Context, actor string, human bool, ids []string, supersededBy, reason string, now time.Time) ([]OperatingRuling, error) {
	if len(ids) == 0 || len(ids) > MaxOperatingRulingWithdrawals {
		return nil, workInvalid(fmt.Sprintf("withdraw 1 to %d proposals at a time", MaxOperatingRulingWithdrawals))
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !ValidOperatingRulingID(id) || set[id] {
			return nil, workInvalid("withdraw distinct ruling date IDs")
		}
		set[id] = true
	}
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	raw, _ := json.Marshal(sorted)
	// The archive is metered storage. It replaces rows already counted, so
	// charge only its per-row overhead.
	if s.quota.enabled() && !replayOwnsQuota(ctx, s) {
		s.quotaMu.Lock()
		defer s.quotaMu.Unlock()
		if s.quota.MaxBlobBytes > 0 {
			if err := s.ensureBlobUsageLedgerInitialized(ctx); err != nil {
				return nil, err
			}
		}
	}
	var archiveBytes int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)*1024 FROM standing_rulings WHERE ruling_id IN (SELECT value FROM json_each(?))`, string(raw)).Scan(&archiveBytes); err != nil {
		return nil, err
	}
	if err := s.checkWorkspaceWriteQuota(ctx, 0, quotaWriteDelta{dbBytes: archiveBytes}, blobLedgerWritePlan{}); err != nil {
		return nil, err
	}
	var out []OperatingRuling
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE standing_ruling_revision SET version=version WHERE singleton=1`); err != nil {
			return err
		}
		out = out[:0]
		pending := make([]string, 0, len(sorted))
		for _, id := range sorted {
			r, err := scanOperatingRuling(tx.QueryRowContext(ctx, "SELECT "+operatingRulingColumns+" FROM standing_rulings WHERE ruling_id=?", id))
			if errors.Is(err, ErrNotFound) {
				// A retry after a committed withdrawal: the archive proves it.
				var archived int
				// Only the caller's own withdrawals count, so the archive is
				// not an oracle over rulings the caller cannot see.
				if qerr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM standing_ruling_withdrawals WHERE ruling_id=? AND withdrawn_by=?`, id, actor).Scan(&archived); qerr != nil {
					return qerr
				}
				if archived > 0 {
					out = append(out, OperatingRuling{OperatingRulingProposal: OperatingRulingProposal{RulingID: id}, Status: "withdrawn"})
					continue
				}
			}
			if err != nil {
				return fmt.Errorf("%w: %s", err, id)
			}
			if r.Status != "proposed" {
				return fmt.Errorf("%w: %s is %s; only a proposal can be withdrawn", ErrConflict, id, r.Status)
			}
			if !human && r.CreatedBy != actor {
				ok, err := opsAgentMayWithdraw(ctx, tx, actor, supersededBy, reason, r)
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("%w: %s", ErrRulingNotYours, id)
				}
			}
			out = append(out, r)
			pending = append(pending, id)
		}
		if len(pending) == 0 {
			return nil
		}
		raw, _ := json.Marshal(pending)
		var referrer, target, referrerStatus string
		err := tx.QueryRowContext(ctx, `SELECT s.ruling_id, w.value, s.status FROM standing_rulings s, json_each(?) w
		 WHERE s.ruling_id IS NOT NULL AND s.ruling_id NOT IN (SELECT value FROM json_each(?))
		 AND (s.superseded_by=w.value OR s.superseded_by_hint=w.value
		  OR EXISTS (SELECT 1 FROM json_each(s.relations_json) rel WHERE json_extract(rel.value,'$.ruling_id')=w.value))
		 ORDER BY s.ruling_id LIMIT 1`, string(raw), string(raw)).Scan(&referrer, &target, &referrerStatus)
		if err == nil && referrerStatus == "proposed" {
			return fmt.Errorf("%w: %s still refers to %s; withdraw both together", ErrConflict, referrer, target)
		}
		if err == nil {
			return fmt.Errorf("%w: %s is %s and still refers to %s, so %s cannot be withdrawn", ErrConflict, referrer, referrerStatus, target, target)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE standing_rulings SET status='withdrawing' WHERE ruling_id IN (SELECT value FROM json_each(?))`, string(raw)); err != nil {
			return err
		}
		withdrawnAt := now.UTC().Format(time.RFC3339Nano)
		for _, r := range out {
			if r.Status == "withdrawn" {
				continue
			}
			// The matcher lives in ruling_matchers, which this withdrawal deletes.
			// Archive it with the row so the inbox can still show what the proposal applied to.
			if err := readRulingMatcher(ctx, tx, &r); err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			recorded := r.JSON()
			if strings.TrimSpace(reason) != "" {
				recorded["withdrawal_reason"] = strings.TrimSpace(reason)
			}
			if strings.TrimSpace(supersededBy) != "" {
				recorded["withdrawal_superseded_by"] = strings.TrimSpace(supersededBy)
			}
			record, _ := json.Marshal(recorded)
			if _, err := tx.ExecContext(ctx, `INSERT INTO standing_ruling_withdrawals(ruling_id,withdrawn_by,withdrawn_at,record_json) VALUES (?,?,?,?)`, r.RulingID, actor, withdrawnAt, string(record)); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM standing_ruling_names WHERE ruling_id IN (SELECT value FROM json_each(?))`, string(raw)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ruling_matchers WHERE ruling_id IN (SELECT value FROM json_each(?))`, string(raw)); err != nil {
			return err
		}
		// The delete triggers guard hidden referrers and bump the revision.
		_, err = tx.ExecContext(ctx, `DELETE FROM standing_rulings WHERE ruling_id IN (SELECT value FROM json_each(?))`, string(raw))
		return operatingRulingError(err)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// HumanAttentionAnswer returns the answer event and the answering actor for an
// ask, or empty strings when it has no answer, and whether the ask was ever
// revised. Callers verify the actor.
func (s *Store) HumanAttentionAnswer(ctx context.Context, askID string) (string, string, bool, error) {
	var responseID, actor string
	var revised bool
	err := s.db.QueryRowContext(ctx, `SELECT r.resolution_event_id, r.actor_id, EXISTS(SELECT 1 FROM ask_presentation_heads h WHERE h.ask_id=r.request_event_id)
	 FROM human_attention_request_resolutions r WHERE r.request_event_id=? AND r.resolution_type='answered'`, askID).Scan(&responseID, &actor, &revised)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return responseID, actor, revised, err
}
