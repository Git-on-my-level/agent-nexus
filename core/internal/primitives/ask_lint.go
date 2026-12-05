package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/askpolicy"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/plans"
	"agent-nexus-core/internal/schema"
	"agent-nexus-reviewlinks"
)

type AskLintError struct{ Result asklint.Result }

func (e *AskLintError) Error() string {
	_, message := e.Result.BlockingMessage()
	return message
}

func (e *AskLintError) Is(target error) bool {
	code, _ := e.Result.BlockingMessage()
	return target == ErrReviewLinkRequired && code == reviewlinks.RequiredCode
}

func readAskLintPayload(payload map[string]any, now time.Time) (asklint.Ask, error) {
	get := func(k string) string { return strings.TrimSpace(anyStringValue(payload[k])) }
	a := asklint.Ask{Title: get("title"), Body: get("body"), Details: get("details"), Topic: get("topic"),
		Default: get("default"), WhyDifferent: get("why_different"), ReviewWaived: reviewlinks.ValidWaiver(get("review_links_waived")),
		Again: payload["again"] == true, Irreversible: asMapValue(payload["stakes"])["irreversible"] == true}
	kind := get("kind")
	strict := kind == "" || kind == "ask" || kind == "approval"
	if strict {
		if raw, exists := payload["why_different"]; exists {
			text, ok := raw.(string)
			if !ok || !a.Again || !validAskLintReason(text, 20) {
				return a, workInvalid("why_different requires again and a reason of 20 to 500 characters")
			}
		}
		if raw, exists := payload["facets"]; exists {
			facets := asMapValue(raw)
			if facets == nil || len(facets) > 8 {
				return a, workInvalid("facets must be an object with at most eight slug keys")
			}
			for k, v := range facets {
				text, ok := v.(string)
				if !askpolicy.Slug.MatchString(k) || !ok || utf8.RuneCountInString(text) > 80 {
					return a, workInvalid("facets require slug keys and string values up to 80 characters")
				}
			}
		}
		if raw, exists := payload["lint_waivers"]; exists {
			encoded, _ := json.Marshal(raw)
			if raw == nil || json.Unmarshal(encoded, &a.Waivers) != nil || len(a.Waivers) > 16 {
				return a, workInvalid("lint_waivers must contain up to 16 code and reason objects")
			}
			seen := map[string]bool{}
			for _, w := range a.Waivers {
				if !slices.Contains(askpolicy.Codes, w.Code) || seen[w.Code] || !validAskLintReason(w.Reason, 10) {
					return a, workInvalid("lint waivers require distinct known codes and a reason of 10 to 500 characters")
				}
				seen[w.Code] = true
			}
		}
	}
	if raw := get("by"); raw != "" {
		var ok bool
		a.By, ok = plans.ParseWhen(raw, now)
		if !ok && strict {
			return a, workInvalid("by must be a date, timestamp or positive duration")
		}
		a.ExplicitBy = ok
	}
	rec := asMapValue(payload["recommendation"])
	a.Recommendation = anyStringValue(rec["action"])
	text := []string{get("situation"), get("impact"), a.Recommendation, anyStringValue(rec["why"]), get("if_no_answer")}
	if alternatives, ok := payload["alternatives"].([]any); ok {
		a.Alternatives = len(alternatives)
		for _, raw := range alternatives {
			alt := asMapValue(raw)
			text = append(text, anyStringValue(alt["action"]), anyStringValue(alt["consequence"]))
		}
	}
	a.ReaderText = strings.TrimSpace(strings.Join(text, " "))
	if a.ReaderText == "" {
		a.ReaderText = a.Body
	}
	a.Links = reviewlinks.Effective(payload)
	if get("batch_id") != "" {
		a.Links = append(a.Links, reviewlinks.Effective(asMapValue(payload["batch_context"]))...)
	}
	a.Subject = get("subject_ref")
	a.MissingContext = get("missing_context")
	if sources, ok := payload["checked_sources"].([]any); ok {
		a.CheckedSources = len(sources)
	}
	if items, ok := payload["items"].([]any); ok {
		a.Items = len(items)
	}
	return a, nil
}

func validAskLintReason(text string, min int) bool {
	length := utf8.RuneCountInString(strings.TrimSpace(text))
	return length >= min && length <= 500
}

func askLintEligible(ctx context.Context, p AskPolicyVersion, requester, kind string) (bool, bool) {
	human, _ := ctx.Value(humanAskRequesterKey{}).(bool)
	ordinary := kind == "" || kind == "ask" || kind == "approval"
	agent := !human && requester != "system" && requester != "actor:system" &&
		!slices.Contains(p.Rules.Lint.ExemptRequesters, requester) && !slices.Contains(p.Rules.Lint.ExemptRequesters, stripActor(requester))
	return ordinary && agent, agent
}

func applyLintPolicy(ctx context.Context, p AskPolicyVersion, a asklint.Ask, payload map[string]any, requester string, facts asklint.Facts, now time.Time) asklint.Result {
	kind := anyStringValue(payload["kind"])
	eligible, reviewEligible := askLintEligible(ctx, p, requester, kind)
	level := askpolicy.Off
	rule := p.Rules.Ask.ReviewLink.RequiredFor
	if reviewEligible {
		// Preserve the legacy AN-26 review-link check for agent-filed non-ask kinds.
		if p.Version == 0 || !eligible {
			level = askpolicy.Level(askReviewLinksMode())
			a.ReviewRequired = reviewlinks.NeedsReview(payload)
		} else {
			a.ReviewRequired = rule == "all" || rule == "approval" &&
				(kind == "approval" || slices.Contains(p.Rules.Ask.ApprovalTopics, a.Topic) || reviewlinks.NeedsReview(payload))
			level = p.Rules.Lint.Effective(reviewlinks.RequiredCode, p.Rules.Lint.Mode, now, askLintEnvCap())
			if os.Getenv("ANX_ASK_REVIEW_LINKS") != "" {
				level = askpolicy.Level(askReviewLinksMode())
				a.ReviewRequired = a.ReviewRequired || reviewlinks.NeedsReview(payload)
			}
		}
	}
	if reviewEligible && p.Rules.Lint.QualityBase() == askpolicy.Enforce && os.Getenv("ANX_ASK_REVIEW_LINKS") == "" &&
		askpolicy.Rank(level) < askpolicy.Rank(askpolicy.Enforce) && !explicitReviewRule(p.Rules) {
		// Approval links follow lint.quality (enforce unless the workspace
		// set quality or this rule lower). ANX_ASK_REVIEW_LINKS still wins.
		raised := p.Rules.Lint.Effective(reviewlinks.RequiredCode, askpolicy.Enforce, now, askLintEnvCap())
		if askpolicy.Rank(raised) > askpolicy.Rank(level) {
			level = raised
		}
	}
	result := asklint.Lint(p.Rules, a, facts, asklint.Options{Version: p.Version, Now: now, Cap: askLintEnvCap(), ReviewLevel: level, Exempt: !eligible})
	if eligible {
		result = mergeHookFindings(ctx, p.Rules.Lint.Hook, a, result)
	}
	if len(result.Findings) > 0 && p.Version > 0 {
		result.Policy = p.brief(now, askLintEnvCap())
	}
	return result
}

type askLintPeer struct {
	ID, Title, Topic, Subject, State, Requester string
	HiddenDuplicate, HiddenOther                bool
	Exact                                       bool
	Response, Outcome                           string
}

// Recent peer candidates come from two fixed indexed windows. The scoped
// relation can report a redacted match, with no private id, title or ref.
type askExactPeerLookup struct{ recipient string }

func lintPeers(ctx context.Context, q askPolicyQuery, requester, subject, topic, key, batchID string, exact *askExactPeerLookup) ([]askLintPeer, error) {
	relation := "brief_asks"
	extra := ", 1 AS visible"
	if _, scoped := accessScopeFrom(ctx); scoped {
		relation = "ask_lint_peer_candidates"
		extra = ", visible"
	}
	columns := "ask_id,title,topic,subject_ref,state,requester,kind" + extra
	own := "SELECT " + columns + " FROM " + relation + " WHERE requester=? AND (?='' OR batch_id<>?) ORDER BY created_at DESC,ask_id LIMIT 64"
	other := "SELECT " + columns + " FROM " + relation + " WHERE subject_ref=? AND state='open' AND (?='' OR batch_id<>?) ORDER BY created_at DESC,ask_id LIMIT 64"
	query := `WITH peers AS MATERIALIZED (SELECT * FROM (` + own + `) WHERE kind='ask' UNION ALL SELECT * FROM (` + other + `) WHERE kind='ask' AND requester<>?),
		hidden AS (SELECT *,CASE WHEN NOT visible THEN (state='open' AND ?<>'' AND anx_ask_key_no_num(title)=?) ELSE 0 END AS same_key FROM peers)
		SELECT CASE WHEN visible THEN ask_id ELSE '' END,CASE WHEN visible THEN title ELSE '' END,
			CASE WHEN visible THEN topic ELSE '' END,CASE WHEN visible THEN subject_ref ELSE '' END,
			CASE WHEN visible THEN state ELSE '' END,CASE WHEN visible THEN requester ELSE '' END,
			(same_key AND requester=? AND ((?<>'' AND subject_ref=?) OR (?<>'' AND topic=?))),
			(same_key AND requester<>? AND ?<>'' AND subject_ref=?),0,'','' FROM hidden`
	args := []any{requester, batchID, batchID, subject, batchID, batchID, requester, key, key, requester, subject, subject, topic, topic, requester, subject, subject}
	if exact != nil {
		// The exact repeat window retains its existing subject, recipient and
		// state filters independently of the normalized candidate windows.
		query += ` UNION ALL SELECT ask_id,title,'','',state,'',0,0,1,response_id,outcome FROM (` + exactAskPeerSQL + `)`
		args = append(args, requester, exact.recipient, subject, askDuplicateScan)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var peers []askLintPeer
	for rows.Next() {
		var p askLintPeer
		if err := rows.Scan(&p.ID, &p.Title, &p.Topic, &p.Subject, &p.State, &p.Requester, &p.HiddenDuplicate, &p.HiddenOther, &p.Exact, &p.Response, &p.Outcome); err != nil {
			return nil, err
		}
		peers = append(peers, p)
	}
	return peers, rows.Err()
}

func askLintPeerFacts(peers []askLintPeer, p AskPolicyVersion, a asklint.Ask, requester, subject string, exclude ...string) asklint.Facts {
	var f asklint.Facts
	key := asklint.AskKeyNoNum(a.Title)
	titleKey := AskTitleKey(a.Title)
	for _, peer := range peers {
		if peer.Exact {
			continue
		}
		f.HiddenDuplicate = f.HiddenDuplicate || peer.HiddenDuplicate
		f.HiddenOther = f.HiddenOther || peer.HiddenOther
		if peer.State != "open" || slices.Contains(exclude, peer.ID) {
			continue
		}
		peerKey := asklint.AskKeyNoNum(peer.Title)
		ref := "event:" + peer.ID
		sameSubject := subject != "" && subject == peer.Subject
		sameTopic := a.Topic != "" && a.Topic == peer.Topic
		if peer.Requester == requester {
			if key != "" && key == peerKey && (sameSubject || sameTopic) {
				f.DuplicateRefs = append(f.DuplicateRefs, ref)
			}
			group := len(p.Rules.Ask.Batching.GroupBy) > 0
			for _, field := range p.Rules.Ask.Batching.GroupBy {
				switch field {
				case "title_key":
					group = group && titleKey != "" && titleKey == AskTitleKey(peer.Title)
				case "topic":
					group = group && sameTopic
				case "subject":
					group = group && sameSubject
				}
			}
			if group {
				f.BatchRefs = append(f.BatchRefs, ref)
			}
		} else if key != "" && key == peerKey && sameSubject {
			f.OtherRefs = append(f.OtherRefs, ref)
		}
	}
	return f
}

type askPolicyQuery interface {
	queryRower
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Store) DryRunAsk(ctx context.Context, actor auth.Principal, event map[string]any, rulingID string, now time.Time) (map[string]any, error) {
	payload, ok := event["payload"].(map[string]any)
	if !ok {
		payload = event
	}
	payload = cloneMap(payload)
	delete(payload, "batch_id")
	delete(payload, "batch_context")
	if rulingID != "" {
		return s.testAskMatcher(ctx, actor, payload, rulingID, now)
	}
	if strings.TrimSpace(anyStringValue(payload["title"])) == "" {
		return nil, workInvalid("title is required")
	}
	if err := deriveAskReviewLinks(payload); err != nil {
		return nil, err
	}
	a, err := readAskLintPayload(payload, now)
	if err != nil {
		return nil, err
	}
	subject := anyStringValue(payload["subject_ref"])
	if subject == "" {
		err = s.db.QueryRowContext(ctx, `SELECT 'card:'||c.handle FROM ask_subject_cards a JOIN cards c ON c.id=a.card_id WHERE a.actor_id=?`, actor.ActorID).Scan(&subject)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	if subject != "" {
		kind, _, err := schema.SplitTypedRef(subject)
		if err != nil {
			return nil, workInvalid("subject_ref must be a typed reference")
		}
		resolved, err := resolveResourceRef(ctx, s.db, ResourceRefInput{Type: kind, Ref: subject})
		if err != nil {
			return nil, err
		}
		subject = resolved.CanonicalRef
	}
	p, signals, err := s.readAskPolicySnapshot(ctx, s.db, newAskFilingLookup(actor.ActorID, subject, a, now))
	if err != nil {
		return nil, err
	}
	var facts asklint.Facts
	if eligible, _ := askLintEligible(ctx, p, actor.ActorID, anyStringValue(payload["kind"])); eligible {
		if p.Version > 0 && askLintEnvCap() != askpolicy.Off {
			peers, err := lintPeers(ctx, s.db, actor.ActorID, subject, a.Topic, asklint.AskKeyNoNum(a.Title), "", nil)
			if err != nil {
				return nil, err
			}
			supersedes := strings.TrimPrefix(strings.TrimSpace(anyStringValue(payload["supersedes"])), "event:")
			facts = askLintPeerFacts(peers, p, a, actor.ActorID, subject, supersedes)
		}
		facts.RecentlySkipped = signals.skipped
		addMatchedRulingFacts(&facts, matchFilingAsk(signals.matchers, p, payload, a, actor.ActorID, subject, now))
	}
	return map[string]any{"ask_lint": applyLintPolicy(ctx, p, a, payload, actor.ActorID, facts, now)}, nil
}

func addMatchedRulingFacts(facts *asklint.Facts, hits []matchedAskRuling) {
	for _, hit := range hits {
		if hit.effect == "surface" {
			facts.Rulings = append(facts.Rulings, asklint.Ruling{Ref: "ruling:" + hit.ruling.RulingID, Title: hit.ruling.Title})
		}
	}
}

func newAskFilingLookup(requester, subject string, a asklint.Ask, now time.Time) *askFilingLookup {
	return &askFilingLookup{requester: requester, titleKey: asklint.AskKeyNoNum(a.Title), topic: a.Topic, subject: subject,
		cutoff: now.UTC().AddDate(0, 0, -14).Format(time.RFC3339Nano)}
}

func storeAskLintTx(ctx context.Context, tx *accessTx, id string, result asklint.Result, now time.Time) error {
	if len(result.Findings) == 0 {
		return nil
	}
	summary := result
	summary.Policy, summary.Members = nil, nil
	var codes []string
	for i := range summary.Findings {
		codes = append(codes, summary.Findings[i].Code)
	}
	summary.Findings = slices.Clone(summary.Findings)
	for i := range summary.Findings {
		// Peer visibility can change after filing. Persist useful rule advice
		// without retaining another resource's identity or content.
		f := &summary.Findings[i]
		f.Fix = nil
		if f.Ruling != "" {
			f.Ruling = ""
			f.Message = "A standing ruling matched this ask."
		}
	}
	for {
		raw, err := json.Marshal(summary)
		if err != nil {
			return err
		}
		if len(raw) <= 2048 {
			_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO ask_lint_findings(ask_id,policy_version,mode,codes,findings_json,created_at) VALUES(?,?,?,?,?,?)`,
				id, result.PolicyVersion, result.Mode, strings.Join(codes, ","), string(raw), now.UTC().Format(time.RFC3339Nano))
			return err
		}
		summary.Findings = summary.Findings[:len(summary.Findings)-1]
	}
}

func combinedAskLint(members []asklint.Result) asklint.Result {
	out := asklint.Result{Findings: []asklint.Finding{}, Members: members}
	if len(members) > 0 {
		out.PolicyVersion, out.PolicyRef, out.Mode = members[0].PolicyVersion, members[0].PolicyRef, members[0].Mode
	}
	for _, member := range members {
		if member.PolicyVersion > out.PolicyVersion {
			out.PolicyVersion, out.PolicyRef, out.Mode = member.PolicyVersion, member.PolicyRef, member.Mode
		}
		out.Blocked = out.Blocked || member.Blocked
	}
	return out
}

func lintError(err error) (asklint.Result, bool) {
	var lint *AskLintError
	if errors.As(err, &lint) {
		return lint.Result, true
	}
	return asklint.Result{}, false
}

func explicitReviewRule(r askpolicy.Rules) bool {
	_, ok := r.Lint.Rules[reviewlinks.RequiredCode]
	return ok
}

func mergeHookFindings(ctx context.Context, hook askpolicy.Hook, a asklint.Ask, result asklint.Result) asklint.Result {
	extra := asklint.CallHook(ctx, hook, a)
	if len(extra) == 0 {
		return result
	}
	for _, f := range extra {
		if f.Level == askpolicy.Off {
			continue
		}
		result.Blocked = result.Blocked || f.Severity == "error" && f.Level == askpolicy.Enforce
		result.Findings = append(result.Findings, f)
	}
	return result
}

func emptyAskLint() asklint.Result {
	return asklint.Result{Mode: askpolicy.Off, PolicyRef: fmt.Sprintf("ask-policy:v%d", 0), Findings: []asklint.Finding{}}
}
