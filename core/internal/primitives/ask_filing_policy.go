package primitives

import (
	"context"
	"slices"
	"strings"
	"time"

	"agent-nexus-core/internal/asklint"
	"agent-nexus-core/internal/askpolicy"
)

func (s *Store) prepareAskFilingTx(ctx context.Context, tx *accessTx, actor, subject, id string, body, payload map[string]any, a asklint.Ask, now time.Time) (*asklint.Result, []matchedAskRuling, error) {
	requester := firstNonEmpty(strings.TrimSpace(anyStringValue(payload["requester_actor_id"])), actor)
	kind := strings.TrimSpace(anyStringValue(payload["kind"]))
	excluded := []string{strings.TrimPrefix(strings.TrimSpace(anyStringValue(payload["supersedes"])), "event:"), id}
	batchID := strings.TrimSpace(anyStringValue(payload["batch_id"]))
	legacy := (kind == "" || kind == "ask") && !a.Again && batchID == ""
	policy, signals, err := s.readAskPolicySnapshot(ctx, tx, newAskFilingLookup(requester, subject, a, now))
	if err != nil {
		return nil, nil, err
	}
	eligible, _ := askLintEligible(ctx, policy, requester, kind)
	var facts asklint.Facts
	var duplicate *DuplicateAskError
	recipient := strings.TrimSpace(anyStringValue(payload["recipient_actor_id"]))
	if eligible && policy.Version > 0 && askLintEnvCap() != askpolicy.Off {
		var exact *askExactPeerLookup
		if legacy {
			exact = &askExactPeerLookup{recipient: recipient}
		}
		peers, err := lintPeers(ctx, tx, requester, subject, a.Topic, asklint.AskKeyNoNum(a.Title), batchID, exact)
		if err != nil {
			return nil, nil, err
		}
		if legacy {
			duplicate = exactDuplicatePeer(peers, a.Title, excluded)
		}
		facts = askLintPeerFacts(peers, policy, a, requester, subject, excluded...)
	} else if legacy {
		duplicate, err = existingDuplicateAskTx(ctx, tx, requester, recipient, subject, a.Title, excluded...)
		if err != nil {
			return nil, nil, err
		}
	}
	if duplicate != nil {
		return nil, nil, duplicate
	}
	if legacy {
		ruling, err := standingRulingForAskTx(ctx, tx, requester, a.Title)
		if err != nil {
			return nil, nil, err
		}
		if ruling != nil {
			if ruling.Kind != RulingKindNotADecision {
				return nil, nil, &RulingAppliedError{Ruling: *ruling}
			}
			if err = recordStandingRulingUseTx(ctx, tx, ruling.ID, now); err != nil {
				return nil, nil, err
			}
			askToTell(body, payload, subject, "ruling:"+ruling.ID)
			return nil, nil, nil
		}
	}
	routeOpsHygiene(policy.Rules, payload, requester)
	if err := deriveAskReviewLinks(payload); err != nil {
		return nil, nil, err
	}
	a.Links = effectiveAskReviewLinks(payload)
	var hits []matchedAskRuling
	if eligible {
		facts.RecentlySkipped = signals.skipped
		hits = matchFilingAsk(signals.matchers, policy, payload, a, requester, subject, now)
		addMatchedRulingFacts(&facts, hits)
	}
	linted := applyLintPolicy(ctx, policy, a, payload, requester, facts, now)
	if linted.Blocked {
		return nil, nil, &AskLintError{Result: linted}
	}
	applyLiveFilingMatcher(body, payload, subject, requester, hits)
	return &linted, hits, nil
}

func exactDuplicatePeer(peers []askLintPeer, title string, exclude []string) *DuplicateAskError {
	key := AskTitleKey(title)
	if key == "" {
		return nil
	}
	for _, peer := range peers {
		if peer.Exact && peer.Outcome != "skipped" && !slices.Contains(exclude, peer.ID) && AskTitleKey(peer.Title) == key {
			return &DuplicateAskError{AskID: peer.ID, State: peer.State, ResponseEventID: peer.Response}
		}
	}
	return nil
}

func applyLiveFilingMatcher(body, payload map[string]any, subject, requester string, hits []matchedAskRuling) {
	for _, hit := range hits {
		if hit.effect != "tell" && hit.effect != "answer" {
			continue
		}
		askToTell(body, payload, subject, "ruling:"+hit.ruling.RulingID)
		if hit.effect == "answer" {
			fyi := asMapValue(body["payload"])
			fyi["ruling_answer"] = hit.ruling.Matcher.Answer
			fyi["ruling_requester"] = requester
			fyi["ruling_recipient"] = stripActor(anyStringValue(payload["recipient_actor_id"]))
		}
		return
	}
}
