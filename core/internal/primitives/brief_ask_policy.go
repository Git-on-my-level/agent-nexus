package primitives

import (
	"encoding/json"
	"strings"
	"time"

	"agent-nexus-core/internal/asklint"
)

// Read the policy revision with the bounded, scoped sections that accompany it.
// The policy cache avoids hydrating unchanged rules. Matchers are only needed
// if the reader has an ask topic, and automatic answers are for humans.
func (b *briefBuild) askPolicySections(result map[string]any) error {
	asks, _ := result["your_asks"].([]map[string]any)
	topics := map[string]bool{}
	for _, ask := range asks {
		if topic := anyStringValue(ask["topic"]); topic != "" {
			topics[topic] = true
		}
	}

	id, prefixed := b.readerIDs()
	skipSince := b.now.AddDate(0, 0, -14).Format(time.RFC3339Nano)
	answerSince := b.now.Add(-briefAnsweredWindow).Format(time.RFC3339)
	const limit = BriefSectionLimit + 1
	fields := `,` + briefSkipSignalsJSON + `, CASE WHEN ? THEN ` + scopedAskMatchersJSON +
		` ELSE '[]' END, CASE WHEN ? THEN ` + briefAutomaticAnswersJSON + ` ELSE '[]' END`
	args := []any{id, skipSince, prefixed, skipSince, len(topics) > 0, b.reader.human(),
		id, answerSince, limit, answerSince, limit, limit, answerSince, limit, id, limit}
	var rawSkips, rawMatchers, rawAnswers string
	p, err := b.s.readCachedAskPolicy(b.groupingContext(), b.s.db, fields, args, &rawSkips, &rawMatchers, &rawAnswers)
	if err != nil {
		return err
	}
	result["ask_policy"] = p.brief(b.now, askLintEnvCap())
	var skips, answers []map[string]any
	if err = json.Unmarshal([]byte(rawSkips), &skips); err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(rawAnswers), &answers); err != nil {
		return err
	}
	for _, row := range answers {
		row["requester_actor_id"] = stripActor(anyStringValue(row["requester_actor_id"]))
	}
	answers, truncated := trimSection(answers, BriefSectionLimit)
	result["skipped_signals"], result["decided_for_you"] = skips, answers
	if flags, ok := result["truncated"].(map[string]bool); ok {
		flags["decided_for_you"] = truncated
	}

	visible, err := b.s.decodeAskMatchers(rawMatchers)
	if err != nil {
		return err
	}
	rulings := []map[string]any{}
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
	result["rulings_for_you"] = rulings
	return nil
}

func (b *briefBuild) yourAsks() ([]map[string]any, bool, error) {
	id, prefixed := b.readerIDs()
	rows, err := b.queryAsks(`a.requester IN (?,?) AND a.state='open' ORDER BY a.created_at DESC,a.ask_id LIMIT ?`, id, prefixed, briefAskCandidates)
	if err != nil {
		return nil, false, err
	}
	items, _, truncated, err := b.renderAsks(rows, len(rows) == briefAskCandidates, true)
	if err != nil {
		return nil, false, err
	}
	return items, truncated, b.s.AddInboxRefs(b.ctx, items, "inbox_item_id", "inbox_ref")
}

type briefAskDetails struct {
	topic string
	lint  *asklint.Result
}

// Match the page's scoped ask IDs by primary key. Topics and filing-time
// findings use the same batch, including on a permalink or a batch decision.
func (b *briefBuild) askDetails(asks []BriefAsk) (map[string]briefAskDetails, error) {
	if len(asks) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(asks))
	for _, ask := range asks {
		ids = append(ids, ask.AskID)
	}
	raw, _ := json.Marshal(ids)
	rows, err := b.s.db.QueryContext(b.ctx, `SELECT a.ask_id,a.topic,l.findings_json
		FROM brief_asks a LEFT JOIN ask_lint_findings l ON l.ask_id=a.ask_id
		WHERE a.ask_id IN (SELECT value FROM json_each(?)) AND (a.topic<>'' OR l.ask_id IS NOT NULL)`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]briefAskDetails, len(ids))
	for rows.Next() {
		var id, topic string
		var findings *string
		if err = rows.Scan(&id, &topic, &findings); err != nil {
			return nil, err
		}
		details := briefAskDetails{topic: topic}
		if findings != nil {
			if err = json.Unmarshal([]byte(*findings), &details.lint); err != nil {
				return nil, err
			}
		}
		out[id] = details
	}
	return out, rows.Err()
}

func (d briefAskDetails) project(item, payload map[string]any, ownAsk bool) {
	if d.topic != "" {
		item["topic"] = d.topic
	}
	hasFindings := d.lint != nil && len(d.lint.Findings) > 0
	if ownAsk && d.lint != nil {
		item["lint"] = d.lint
	} else if hasFindings {
		item["lint"] = map[string]any{"policy_version": d.lint.PolicyVersion, "mode": d.lint.Mode, "findings": d.lint.Findings}
	}
	why, _ := payload["why_different"].(string)
	waivers, _ := payload["lint_waivers"].([]any)
	hasExplanation := strings.TrimSpace(why) != ""
	if hasExplanation {
		item["why_different"] = why
	}
	if (hasFindings || hasExplanation) && len(waivers) > 0 {
		item["lint_waivers"] = waivers
	}
}
