package primitives

import (
	"encoding/json"
	"strings"
	"time"

	"agent-nexus-core/internal/asklint"
)

func (b *briefBuild) askPolicySections(result map[string]any) error {
	p, err := b.s.activeAskPolicy(b.ctx, b.s.db)
	if err != nil {
		return err
	}
	result["ask_policy"] = p.brief(b.now, askLintEnvCap())
	skips, err := b.skippedSignals()
	if err != nil {
		return err
	}
	result["skipped_signals"] = skips
	asks, _ := result["your_asks"].([]map[string]any)
	if err = b.fillFiledLint(asks); err != nil {
		return err
	}
	topics := map[string]bool{}
	for _, ask := range asks {
		if topic := anyStringValue(ask["topic"]); topic != "" {
			topics[topic] = true
		}
	}
	rulings := []map[string]any{}
	if len(topics) > 0 {
		visible, err := b.s.visibleAskMatchers(b.ctx, b.s.db)
		if err != nil {
			return err
		}
		for _, v := range visible {
			r := v.ruling
			if !topics[r.Topic] || v.compiled.Expired(b.now) {
				continue
			}
			item := map[string]any{"ref": "ruling:" + r.RulingID, "summary": r.Title, "effect": r.Matcher.Effect}
			last, _ := time.Parse(time.RFC3339Nano, firstNonEmpty(r.LastUsedAt, r.DecidedAt))
			if !last.IsZero() && last.Before(b.now.AddDate(0, 0, -60)) {
				item["notice"] = "No match in 60 days. Review the matcher before renewing it."
			}
			rulings = append(rulings, item)
			if len(rulings) == 10 {
				break
			}
		}
	}
	result["rulings_for_you"] = rulings
	return nil
}

func (b *briefBuild) fillFiledLint(asks []map[string]any) error {
	if len(asks) == 0 {
		return nil
	}
	byID := map[string]map[string]any{}
	ids := make([]string, 0, len(asks))
	for _, ask := range asks {
		if id, ok := strings.CutPrefix(anyStringValue(ask["event_ref"]), "event:"); ok {
			ids = append(ids, id)
			byID[id] = ask
		}
	}
	raw, _ := json.Marshal(ids)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT ask_id,findings_json FROM ask_lint_findings WHERE ask_id IN (SELECT value FROM json_each(?))`, string(raw))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		if err = rows.Scan(&id, &raw); err != nil {
			return err
		}
		var lint asklint.Result
		if err = json.Unmarshal([]byte(raw), &lint); err != nil {
			return err
		}
		if item := byID[id]; item != nil {
			item["lint"] = lint
		}
	}
	return rows.Err()
}
