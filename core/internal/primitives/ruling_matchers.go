package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/askmatcher"
	"agent-nexus-core/internal/auth"
)

type storedRulingPreview struct {
	askmatcher.Preview
	ExampleRefs []string `json:"example_refs,omitempty"`
}

func makeRulingMatcherView(payload map[string]any, a asklint.Ask, requester, subject string) askmatcher.View {
	return askmatcher.View{Title: a.Title, Action: a.Recommendation, Text: strings.Join([]string{a.Title, a.ReaderText, a.Details}, "\n"), Topic: a.Topic,
		Requester: requester, Subject: subject, Kind: firstNonEmpty(anyStringValue(payload["kind"]), "ask"),
		Irreversible: a.Irreversible, Proposals: anyStringSlice(payload["response_proposals"]), Links: a.Links, Facets: asMapValue(payload["facets"])}
}

func (s *Store) previewRulingMatcher(ctx context.Context, tx *accessTx, compiled askmatcher.Compiled, proposer string, now time.Time, p AskPolicyVersion) (storedRulingPreview, error) {
	preview := storedRulingPreview{Preview: askmatcher.Preview{Window: "90d", ByOutcome: map[string]int{}, Examples: []string{}}}
	rows, err := tx.QueryContext(ctx, `SELECT a.ask_id,a.state,a.subject_ref,a.topic,a.title,e.payload_json,
		COALESCE(json_extract(response.payload_json,'$.payload.response_text'),''),COALESCE(json_extract(response.payload_json,'$.payload.outcome'),'')
		FROM (SELECT ask_id,state,subject_ref,topic,title,response_event_id FROM brief_asks
		      WHERE requester=? AND kind='ask' AND created_at>=? ORDER BY created_at DESC,ask_id LIMIT 500) a
		JOIN events e ON e.id=a.ask_id LEFT JOIN events response ON response.id=a.response_event_id`, proposer, now.UTC().AddDate(0, 0, -90).Format(time.RFC3339Nano))
	if err != nil {
		return preview, err
	}
	defer rows.Close()
	var answered, agreement int
	for rows.Next() {
		var id, state, subject, topic, title, raw, answer, outcome string
		if err := rows.Scan(&id, &state, &subject, &topic, &title, &raw, &answer, &outcome); err != nil {
			return preview, err
		}
		preview.Scanned++
		var event map[string]any
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			return preview, err
		}
		payload := asMapValue(event["payload"])
		view, err := readAskLintPayload(payload, now)
		if err != nil {
			continue
		}
		view.Title, view.Topic = title, topic
		if !compiled.Matches(makeRulingMatcherView(payload, view, proposer, subject)) {
			continue
		}
		preview.Matched++
		preview.ByOutcome[firstNonEmpty(outcome, state)]++
		if state == "open" {
			preview.OpenNow++
		}
		if len(preview.Examples) < 5 {
			preview.Examples = append(preview.Examples, title)
			preview.ExampleRefs = append(preview.ExampleRefs, "event:"+id)
		}
		if outcome == "answered" && answer != "" {
			answered++
			if answer == compiled.Answer {
				agreement++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return preview, err
	}
	if preview.Scanned != 0 {
		preview.Share = float64(preview.Matched) / float64(preview.Scanned)
	}
	if preview.Share > p.Rules.Rulings.MaxHistoryShare {
		return preview, workInvalid(fmt.Sprintf("matcher covers %.0f%% of recent asks; narrow the predicates", preview.Share*100))
	}
	if compiled.Effect == "answer" {
		if answered > 0 {
			ratio := float64(agreement) / float64(answered)
			preview.AnswerAgreement = &ratio
			if ratio < p.Rules.Rulings.MinAgreement {
				return preview, workInvalid("too few matching historical answers agree with the proposed answer")
			}
		}
	}
	return preview, nil
}

func saveRulingMatcher(ctx context.Context, tx *accessTx, r OperatingRuling, preview storedRulingPreview) error {
	m := r.Matcher
	predicates, _ := json.Marshal(m.Predicates)
	raw, _ := json.Marshal(preview)
	_, err := tx.ExecContext(ctx, `INSERT INTO ruling_matchers(ruling_id,predicates_json,regex,regex_field,effect,answer,mode,expires_at,preview_json,proposed_by)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, r.RulingID, string(predicates), m.Regex, m.RegexField, m.Effect, m.Answer, m.Mode, m.ExpiresAt, string(raw), r.CreatedBy)
	return err
}

func readRulingMatcher(ctx context.Context, q queryRower, r *OperatingRuling) error {
	var spec askmatcher.Spec
	var predicates, raw string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(m.predicates_json,''),COALESCE(m.regex,''),COALESCE(m.regex_field,''),
		COALESCE(m.effect,''),COALESCE(m.answer,''),COALESCE(m.mode,''),COALESCE(m.expires_at,''),
		COALESCE(CASE WHEN EXISTS(SELECT 1 FROM json_each(m.preview_json,'$.example_refs') ref
			WHERE NOT EXISTS(SELECT 1 FROM events WHERE id=substr(ref.value,7) AND trashed_at IS NULL))
		THEN json_remove(m.preview_json,'$.examples','$.example_refs') ELSE m.preview_json END,'')
		FROM ruling_matcher_positions p LEFT JOIN ruling_matchers m ON m.ruling_id=p.ruling_id WHERE p.ruling_id=?`, r.RulingID).
		Scan(&predicates, &spec.Regex, &spec.RegexField, &spec.Effect, &spec.Answer, &spec.Mode, &spec.ExpiresAt, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if predicates == "" {
		return ErrNotFound
	}
	return decodeRulingMatcher(r, spec, predicates, raw)
}

func decodeRulingMatcher(r *OperatingRuling, spec askmatcher.Spec, predicates, raw string) error {
	if err := json.Unmarshal([]byte(predicates), &spec.Predicates); err != nil {
		return err
	}
	r.Matcher = &spec
	if raw != "" {
		var preview storedRulingPreview
		if err := json.Unmarshal([]byte(raw), &preview); err != nil {
			return err
		}
		r.Preview = &preview.Preview
		r.previewRefs = preview.ExampleRefs
	}
	return nil
}

func (s *Store) testAskMatcher(ctx context.Context, actor auth.Principal, payload map[string]any, id string, now time.Time) (map[string]any, error) {
	if !ValidOperatingRulingID(id) {
		return nil, workInvalid("provide a ruling date ID")
	}
	r, err := scanOperatingRuling(s.db.QueryRowContext(ctx, "SELECT "+operatingRulingColumns+" FROM standing_rulings WHERE ruling_id=? AND (source_ask_id='' OR EXISTS(SELECT 1 FROM events e WHERE e.id=source_ask_id))", id))
	if err != nil {
		return nil, err
	}
	if err = readRulingMatcher(ctx, s.db, &r); err != nil {
		return nil, err
	}
	if r.Matcher == nil {
		return nil, ErrNotFound
	}
	if err = deriveAskReviewLinks(payload); err != nil {
		return nil, err
	}
	a, err := readAskLintPayload(payload, now)
	if err != nil {
		return nil, err
	}
	compiled, err := askmatcher.Compile(*r.Matcher)
	if err != nil {
		return nil, err
	}
	subject := anyStringValue(payload["subject_ref"])
	return map[string]any{"matched": compiled.Matches(makeRulingMatcherView(payload, a, actor.ActorID, subject)),
		"mode": compiled.Mode, "effect": compiled.Effect}, nil
}

type rulingMatcherCache struct {
	mu       sync.Mutex
	revision int64
	matchers map[string]askmatcher.Compiled
}

type matchedAskRuling struct {
	ruling   OperatingRuling
	compiled askmatcher.Compiled
	effect   string
}

// The bounded active set is always read through the current scope. The
// compiled cache only retains parsed expressions and never authorizes a hit.
const scopedAskMatchersJSON = `(SELECT json_group_array(json_object(
	'revision',revision,'id',ruling_id,'title',ruling_title,'proposer',created_by,'confirmed_at',decided_at,
	'last_matched_at',last_matched_at,'topic',topic,'predicates',predicates_json,
	'regex',regex,'regex_field',regex_field,'effect',effect,'answer',answer,'mode',mode,'expires_at',expires_at))
	FROM (SELECT v.version AS revision,r.ruling_id,r.ruling_title,r.created_by,r.decided_at,m.last_matched_at,r.topic,
		m.predicates_json,m.regex,m.regex_field,m.effect,m.answer,m.mode,m.expires_at
		FROM ruling_matchers m CROSS JOIN standing_rulings r ON r.ruling_id=m.ruling_id
		CROSS JOIN standing_ruling_revision v
		WHERE m.active=1 AND v.singleton=1 AND (r.source_ask_id='' OR EXISTS(SELECT 1 FROM events e WHERE e.id=r.source_ask_id))
		ORDER BY m.ruling_id LIMIT 200))`

type askMatcherCandidate struct {
	askmatcher.Spec
	Revision      int64  `json:"revision"`
	ID            string `json:"id"`
	Title         string `json:"title"`
	Proposer      string `json:"proposer"`
	ConfirmedAt   string `json:"confirmed_at"`
	LastMatchedAt string `json:"last_matched_at"`
	Topic         string `json:"topic"`
	PredicateJSON string `json:"predicates"`
}

func (s *Store) decodeAskMatchers(raw string) ([]matchedAskRuling, error) {
	if raw == "[]" {
		return nil, nil
	}
	var entries []askMatcherCandidate
	// Predicates are carried as text so the cache-hit path never parses them.
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, err
	}
	out := make([]matchedAskRuling, 0, len(entries))
	for _, row := range entries {
		compiled, err := s.compiledAskMatcher(row.Revision, row.ID, row.Spec, row.PredicateJSON)
		if err != nil {
			return nil, err
		}
		ruling := OperatingRuling{OperatingRulingProposal: OperatingRulingProposal{
			RulingID: row.ID, Title: row.Title, Topic: row.Topic, Matcher: &compiled.Spec},
			CreatedBy: row.Proposer, DecidedAt: row.ConfirmedAt, LastUsedAt: row.LastMatchedAt}
		out = append(out, matchedAskRuling{ruling: ruling, compiled: compiled})
	}
	return out, nil
}

func (s *Store) compiledAskMatcher(revision int64, id string, spec askmatcher.Spec, predicates string) (askmatcher.Compiled, error) {
	cache := &s.rulingMatcherCache
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.matchers == nil || cache.revision != revision {
		cache.revision = revision
		cache.matchers = make(map[string]askmatcher.Compiled)
	}
	if compiled, ok := cache.matchers[id]; ok {
		return compiled, nil
	}
	if err := json.Unmarshal([]byte(predicates), &spec.Predicates); err != nil {
		return askmatcher.Compiled{}, err
	}
	compiled, err := askmatcher.Compile(spec)
	if err == nil {
		cache.matchers[id] = compiled
	}
	return compiled, err
}

func matchFilingAsk(candidates []matchedAskRuling, policy AskPolicyVersion, payload map[string]any, a asklint.Ask, requester, subject string, now time.Time) []matchedAskRuling {
	view := makeRulingMatcherView(payload, a, requester, subject)
	var hits []matchedAskRuling
	for _, candidate := range candidates {
		m := candidate.ruling.Matcher
		if candidate.compiled.Expired(now) || !candidate.compiled.Matches(view) {
			continue
		}
		effect := m.Effect
		switch {
		case m.Mode == "shadow":
			effect = "would_" + effect
		case requester == candidate.ruling.CreatedBy || a.Again && validAskLintReason(a.WhyDifferent, 20):
			effect = "surface"
		case anyStringValue(payload["batch_id"]) != "" || !matcherAllowsEffect(policy, effect):
			effect = "surface"
		case effect == "answer" && (a.Irreversible || !slices.Contains(view.Proposals, m.Answer)):
			effect = "surface"
		}
		candidate.effect = effect
		hits = append(hits, candidate)
	}
	return hits
}

func matcherAllowsEffect(policy AskPolicyVersion, effect string) bool {
	mode := policy.Rules.Rulings.AutoResolve
	switch effect {
	case "answer":
		return mode == "answer_reversible"
	case "tell":
		return mode == "tell" || mode == "answer_reversible"
	default:
		return true
	}
}

func recordMatcherHitsTx(ctx context.Context, tx *accessTx, id string, hits []matchedAskRuling, payload map[string]any, now time.Time) error {
	if len(hits) == 0 {
		return nil
	}
	type matchLog struct {
		RulingID string `json:"ruling_id"`
		Effect   string `json:"effect"`
	}
	logs := make([]matchLog, 0, len(hits))
	var usedIDs []string
	for _, h := range hits {
		rulingID, effect := h.ruling.RulingID, h.effect
		used := payload["redirected_by_ruling"] == "ruling:"+rulingID
		if (effect == "tell" || effect == "answer") && !used {
			effect = "surface"
		}
		logs = append(logs, matchLog{RulingID: rulingID, Effect: effect})
		if used || effect == "surface" {
			usedIDs = append(usedIDs, rulingID)
		}
	}
	// The active matcher cap bounds both arrays. Use one scoped write for
	// each table while keeping the per-ruling logs and use counts atomic.
	entries, _ := json.Marshal(logs)
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO ruling_match_log(ask_id,ruling_id,effect_applied,at)
		SELECT ?,json_extract(value,'$.ruling_id'),json_extract(value,'$.effect'),? FROM json_each(?)`,
		id, now.UTC().Format(time.RFC3339Nano), string(entries)); err != nil {
		return err
	}
	if len(usedIDs) == 0 {
		return nil
	}
	used, _ := json.Marshal(usedIDs)
	_, err := tx.ExecContext(ctx, `UPDATE standing_rulings SET uses=uses+1,last_used_at=?
		WHERE ruling_id IN (SELECT value FROM json_each(?))`, now.UTC().Format(time.RFC3339), string(used))
	return err
}

func (s *Store) confirmRulingMatcher(ctx context.Context, tx *accessTx, r *OperatingRuling, actor string, decision OperatingRulingDecision, now time.Time) (bool, error) {
	if err := readRulingMatcher(ctx, tx, r); err != nil {
		return false, err
	}
	if r.Matcher == nil {
		if decision.Mode != "" {
			return false, workInvalid("mode is only available for rulings with a matcher")
		}
		return false, nil
	}
	direct := decision.Ref == ""
	if firstNonEmpty(decision.HumanActor, actor) == r.CreatedBy {
		return false, workInvalid("a ruling proposer cannot confirm their own ruling")
	}
	if direct {
		if err := auth.RequireHumanTx(ctx, tx, decision.Principal); err != nil {
			return false, err
		}
	} else if r.Matcher.Effect != "surface" || decision.Mode == "live" {
		return false, auth.ErrHumanRequired
	}
	compiled, err := askmatcher.Compile(*r.Matcher)
	if err != nil {
		return false, err
	}
	if compiled.Expired(now) {
		return false, workInvalid("this matcher has expired; propose a new ruling with a fresh expiry")
	}
	if decision.Mode != "" && decision.Mode != "shadow" && decision.Mode != "live" {
		return false, workInvalid("mode must be shadow or live")
	}
	p, err := s.activeAskPolicy(ctx, tx)
	if err != nil {
		return false, err
	}
	if (r.Status == "active" || r.Status == "proposed") && decision.Mode == "live" && !matcherAllowsEffect(p, r.Matcher.Effect) {
		return false, workInvalid("the workspace ask policy does not permit this live effect")
	}
	if r.Status == "active" && decision.Mode == "live" {
		if r.Matcher.Mode != "live" {
			_, err = tx.ExecContext(ctx, `UPDATE ruling_matchers SET mode='live',active=1,confirmed_by=?,confirmed_at=? WHERE ruling_id=?`, actor, now.UTC().Format(time.RFC3339Nano), r.RulingID)
			r.Matcher.Mode = "live"
			return true, err
		}
		return false, nil
	}
	if r.Status != "proposed" {
		return false, nil
	}
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT used FROM ruling_matcher_capacity`).Scan(&count); err != nil {
		return false, err
	}
	if count >= p.Rules.Rulings.MaxActiveMatchers {
		return false, workInvalid("the active matcher limit is reached")
	}
	human := firstNonEmpty(decision.HumanActor, actor)
	mode := firstNonEmpty(decision.Mode, "shadow")
	_, err = tx.ExecContext(ctx, `UPDATE ruling_matchers SET mode=?,confirmed_by=?,confirmed_at=? WHERE ruling_id=?`, mode, human, now.UTC().Format(time.RFC3339Nano), r.RulingID)
	r.Matcher.Mode = mode
	return false, err
}
