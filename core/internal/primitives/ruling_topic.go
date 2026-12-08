package primitives

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"agent-nexus-core/internal/askpolicy"
)

// supersedeTopicProposals clears other unconfirmed proposals in the same
// scope and topic when a ruling becomes active. Relations of kind independent
// or amends keep those proposals open. At most 50 proposals are updated.
func supersedeTopicProposals(ctx context.Context, tx *accessTx, r OperatingRuling, actor, decidedAt string) error {
	keep := map[string]bool{r.RulingID: true}
	for _, rel := range r.Relations {
		if rel.Kind == "independent" || rel.Kind == "amends" {
			keep[rel.RulingID] = true
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT ruling_id FROM standing_rulings WHERE status='proposed' AND scope=? AND topic=? AND ruling_id IS NOT NULL ORDER BY ruling_id LIMIT 50`, r.Scope, r.Topic)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if !keep[id] {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE standing_rulings SET status='superseded',superseded_by=?,decided_by=COALESCE(NULLIF(decided_by,''),?),decided_at=COALESCE(NULLIF(decided_at,''),?) WHERE ruling_id=? AND status='proposed'`, r.RulingID, actor, decidedAt, id); err != nil {
			return err
		}
	}
	return nil
}

func opsAgentMayWithdraw(ctx context.Context, tx *accessTx, actor, supersededBy, reason string, proposal OperatingRuling) (bool, error) {
	reason = strings.TrimSpace(reason)
	supersededBy = strings.TrimSpace(supersededBy)
	if utf8.RuneCountInString(reason) < 10 || utf8.RuneCountInString(reason) > 500 || !ValidOperatingRulingID(supersededBy) {
		return false, nil
	}
	var scope, topic, status string
	err := tx.QueryRowContext(ctx, `SELECT scope,topic,status FROM standing_rulings WHERE ruling_id=?`, supersededBy).Scan(&scope, &topic, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != "active" || scope != proposal.Scope || topic != proposal.Topic {
		return false, nil
	}
	return actorIsOpsAgent(ctx, tx, actor)
}

func actorIsOpsAgent(ctx context.Context, tx *accessTx, actor string) (bool, error) {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(rules_json,'') FROM ask_policy WHERE status='active'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || raw == "" {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rules, err := askpolicy.Decode([]byte(raw))
	if err != nil {
		return false, err
	}
	ops := stripActor(rules.Routing.OpsAgent)
	return ops != "" && ops == stripActor(actor), nil
}
