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
	lintByRef, err := b.filedLint(asks)
	if err != nil {
		return err
	}
	for _, ask := range asks {
		if lint, ok := lintByRef[anyStringValue(ask["event_ref"])]; ok {
			ask["lint"] = lint
		}
	}
	return nil
}

type briefFilerNotes struct {
	whyDifferent string
	waivers      []any
}

func (b *briefBuild) fillDecisionLint(items []map[string]any, metas []briefDecisionMeta) error {
	lintByRef, err := b.filedLint(items)
	if err != nil {
		return err
	}
	for i, item := range items {
		lint := lintByRef[anyStringValue(item["event_ref"])]
		notes := metas[i].filing
		hasFindings := len(lint.Findings) > 0
		hasExplanation := strings.TrimSpace(notes.whyDifferent) != ""
		if hasFindings {
			item["lint"] = map[string]any{"policy_version": lint.PolicyVersion, "mode": lint.Mode, "findings": lint.Findings}
		}
		if hasExplanation {
			item["why_different"] = notes.whyDifferent
		}
		if (hasFindings || hasExplanation) && len(notes.waivers) > 0 {
			item["lint_waivers"] = notes.waivers
		}
	}
	return nil
}

// filedLint looks up only the rendered page's scoped ask IDs. Findings already
// carry their filing-time redactions and require no further resource lookup.
func (b *briefBuild) filedLint(asks []map[string]any) (map[string]asklint.Result, error) {
	ids := make([]string, 0, len(asks))
	for _, ask := range asks {
		if id, ok := strings.CutPrefix(anyStringValue(ask["event_ref"]), "event:"); ok {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	raw, _ := json.Marshal(ids)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT ask_id,findings_json FROM ask_lint_findings WHERE ask_id IN (SELECT value FROM json_each(?))`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byRef := make(map[string]asklint.Result, len(ids))
	for rows.Next() {
		var id, raw string
		if err = rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var lint asklint.Result
		if err = json.Unmarshal([]byte(raw), &lint); err != nil {
			return nil, err
		}
		byRef["event:"+id] = lint
	}
	return byRef, rows.Err()
}
