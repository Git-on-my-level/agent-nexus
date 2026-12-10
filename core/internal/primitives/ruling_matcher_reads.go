package primitives

import (
	"agent-nexus-core/internal/auth"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"agent-nexus-core/internal/askmatcher"
)

// Hydrate a page in one read. Preview examples inherit the original ask's
// visibility, which can change after the preview was recorded.
func (s *Store) fillRulingMatchers(ctx context.Context, rulings []OperatingRuling) error {
	return fillRulingMatchersQuery(ctx, s.db, rulings)
}

func fillRulingMatchersQuery(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, rulings []OperatingRuling) error {
	if len(rulings) == 0 {
		return nil
	}
	byID := make(map[string]int, len(rulings))
	ids := make([]string, 0, len(rulings))
	for i, r := range rulings {
		byID[r.RulingID] = i
		ids = append(ids, r.RulingID)
	}
	raw, _ := json.Marshal(ids)
	rows, err := q.QueryContext(ctx, `SELECT m.ruling_id,m.predicates_json,m.regex,m.regex_field,m.effect,m.answer,m.mode,m.expires_at,
		CASE WHEN EXISTS(SELECT 1 FROM json_each(m.preview_json,'$.example_refs') ref
			WHERE NOT EXISTS(SELECT 1 FROM events WHERE id=substr(ref.value,7) AND trashed_at IS NULL))
		THEN json_remove(m.preview_json,'$.examples','$.example_refs') ELSE m.preview_json END
		FROM ruling_matchers m WHERE m.ruling_id IN (SELECT value FROM json_each(?))`, string(raw))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, predicates, preview string
		var spec askmatcher.Spec
		if err := rows.Scan(&id, &predicates, &spec.Regex, &spec.RegexField, &spec.Effect, &spec.Answer, &spec.Mode, &spec.ExpiresAt, &preview); err != nil {
			return err
		}
		if err := decodeRulingMatcher(&rulings[byID[id]], spec, predicates, preview); err != nil {
			return err
		}
	}
	return rows.Err()
}

func requireRulingMatcherSource(ctx context.Context, tx *accessTx, ref, quote string) error {
	visible, err := readablePolicyEvidence(ctx, tx, []string{ref})
	if err != nil {
		return workInvalid("an answer matcher needs three answered matches or a readable human source event")
	}
	if len(visible) != 1 {
		return ErrNotFound
	}
	var actor, agent, raw string
	err = tx.QueryRowContext(ctx, `SELECT e.actor_id,a.id,e.payload_json FROM events e JOIN agents a ON a.actor_id=e.actor_id WHERE e.id=?`,
		strings.TrimPrefix(visible[0], "event:")).Scan(&actor, &agent, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return workInvalid("the cited source must be a readable human-authored event")
	}
	if err != nil {
		return err
	}
	var event map[string]any
	if err = json.Unmarshal([]byte(raw), &event); err != nil {
		return err
	}
	payload := asMapValue(event["payload"])
	words := firstNonEmpty(anyStringValue(payload["response_text"]), anyStringValue(payload["text"]), anyStringValue(payload["body"]))
	if !strings.Contains(words, strings.TrimSpace(quote)) {
		return workInvalid("the cited human source event must contain the source quote")
	}
	return auth.RequireHumanTx(ctx, tx, auth.Principal{ActorID: actor, AgentID: agent})
}
