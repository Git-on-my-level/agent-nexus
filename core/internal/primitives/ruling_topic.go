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
// Edges from a loser to a proposal that stays open are removed: the loser
// cannot be withdrawn, and withdrawal will not delete a proposal any
// remaining row still names.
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
	type loser struct {
		id        string
		relations []OperatingRulingRelation
	}
	var losers []loser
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
			losers = append(losers, loser{id, relations})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if len(losers) == 0 {
		return nil
	}
	retain := make(map[string]bool, len(losers))
	var targets []string
	seen := map[string]bool{}
	for _, row := range losers {
		retain[row.id] = true
		for _, rel := range row.relations {
			if !seen[rel.RulingID] {
				seen[rel.RulingID] = true
				targets = append(targets, rel.RulingID)
			}
		}
	}
	open, err := proposedRulingIDs(ctx, tx, targets)
	if err != nil {
		return err
	}
	for _, row := range losers {
		if err := writeSupersededProposal(ctx, tx, row.id, filterProposalRelations(row.relations, open, retain), r.RulingID, actor, decidedAt); err != nil {
			return err
		}
	}
	return nil
}

// supersedeOpenProposal marks a still-open proposal superseded and drops
// relations to proposals that stay open. retain names rulings whose edges
// stay even while they are still proposed, such as the confirmer that is
// about to become active. The proposal's own id is always retained.
func supersedeOpenProposal(ctx context.Context, tx *accessTx, id, by, actor, decidedAt string, retain map[string]bool) error {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT relations_json FROM standing_rulings WHERE ruling_id=? AND status='proposed'`, id).Scan(&raw)
	if err != nil {
		return err
	}
	var relations []OperatingRulingRelation
	if err := json.Unmarshal([]byte(raw), &relations); err != nil {
		return err
	}
	targets := make([]string, len(relations))
	for i, rel := range relations {
		targets[i] = rel.RulingID
	}
	open, err := proposedRulingIDs(ctx, tx, targets)
	if err != nil {
		return err
	}
	if retain == nil {
		retain = map[string]bool{}
	}
	retain[id] = true
	return writeSupersededProposal(ctx, tx, id, filterProposalRelations(relations, open, retain), by, actor, decidedAt)
}

// filterProposalRelations drops edges to proposals that remain open. retain
// names proposals closed by the same decision, so edges among them stay.
func filterProposalRelations(relations []OperatingRulingRelation, open, retain map[string]bool) []OperatingRulingRelation {
	kept := make([]OperatingRulingRelation, 0, len(relations))
	for _, rel := range relations {
		if open[rel.RulingID] && !retain[rel.RulingID] {
			continue
		}
		kept = append(kept, rel)
	}
	return kept
}

func proposedRulingIDs(ctx context.Context, tx *accessTx, ids []string) (map[string]bool, error) {
	found := map[string]bool{}
	if len(ids) == 0 {
		return found, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT ruling_id FROM standing_rulings WHERE status='proposed' AND ruling_id IN (SELECT value FROM json_each(?))`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found[id] = true
	}
	return found, rows.Err()
}

func writeSupersededProposal(ctx context.Context, tx *accessTx, id string, relations []OperatingRulingRelation, by, actor, decidedAt string) error {
	raw, err := json.Marshal(relations)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE standing_rulings SET status='superseded',superseded_by=?,decided_by=COALESCE(NULLIF(decided_by,''),?),decided_at=COALESCE(NULLIF(decided_at,''),?),relations_json=? WHERE ruling_id=? AND status='proposed'`, by, actor, decidedAt, string(raw), id)
	return err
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
