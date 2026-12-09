package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"agent-nexus-core/internal/askpolicy"
)

// supersedeTopicProposals clears other unconfirmed proposals in the same scope
// and topic when r becomes active. A proposal stays open when either side
// declared a relation that keeps it alive: r names it as independent or
// amends, or the proposal itself names r with any relation (independent,
// amends, or supersedes, which makes it a successor draft rather than a
// competitor). A losing proposal's relations are read from its own row.
func supersedeTopicProposals(ctx context.Context, tx *accessTx, r OperatingRuling, actor, decidedAt string) error {
	keep := map[string]bool{r.RulingID: true}
	for _, rel := range r.Relations {
		if rel.Kind == "independent" || rel.Kind == "amends" {
			keep[rel.RulingID] = true
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT ruling_id,relations_json FROM standing_rulings WHERE status='proposed' AND scope=? AND topic=? AND ruling_id IS NOT NULL ORDER BY ruling_id`, r.Scope, r.Topic)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return err
		}
		if keep[id] {
			continue
		}
		var relations []OperatingRulingRelation
		if err := json.Unmarshal([]byte(raw), &relations); err != nil {
			return err
		}
		if !proposalRelatesTo(relations, r.RulingID) {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE standing_rulings SET status='superseded',superseded_by=?,decided_by=COALESCE(NULLIF(decided_by,''),?),decided_at=COALESCE(NULLIF(decided_at,''),?) WHERE ruling_id=? AND status='proposed'`, r.RulingID, actor, decidedAt, id); err != nil {
			return err
		}
	}
	return nil
}

// proposalRelatesTo reports whether a proposal declared any relation to target.
func proposalRelatesTo(relations []OperatingRulingRelation, target string) bool {
	for _, rel := range relations {
		if rel.RulingID == target && (rel.Kind == "independent" || rel.Kind == "amends" || rel.Kind == "supersedes") {
			return true
		}
	}
	return false
}

// opsAgentMayWithdraw lets the workspace ops agent withdraw another agent's
// proposal when it names the active ruling in the same scope and topic that
// replaced it and gives a reason of 10 to 500 characters.
func opsAgentMayWithdraw(ctx context.Context, tx *accessTx, actor, supersededBy, reason string, proposal OperatingRuling) (bool, error) {
	reason = strings.TrimSpace(reason)
	supersededBy = strings.TrimSpace(supersededBy)
	if n := utf8.RuneCountInString(reason); n < 10 || n > 500 || !ValidOperatingRulingID(supersededBy) {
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
	if errors.Is(err, sql.ErrNoRows) || (err == nil && raw == "") {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rules, err := askpolicy.Decode([]byte(raw))
	if err != nil {
		return false, err
	}
	ops := stripActor(rules.OpsAgent())
	return ops != "" && ops == stripActor(actor), nil
}
