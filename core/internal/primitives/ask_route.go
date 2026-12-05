package primitives

import (
	"context"
	"regexp"
	"strings"

	"agent-nexus-core/internal/askpolicy"
)

func (s *Store) opsHygieneAgent(ctx context.Context) string {
	policy, err := s.activeAskPolicy(ctx, s.db)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(policy.Rules.Routing.OpsAgent)
}

// mechanicalAsk matches system and agent prompts that are operational triage,
// not a product or risk decision. Explicit category ops_hygiene also matches.
var mechanicalAsk = regexp.MustCompile(`(?i)\b(?:restore reliable loop runs|retire or resume this loop|stuck work items?)\b`)

var reservedTopics = map[string]bool{
	"access-grant": true, "customer-message": true, "iam": true, "spend": true, "ui-approval": true,
}

// routeOpsHygiene sends mechanical asks to the workspace ops agent. A human
// still receives the ask when it is reserved, when the ops agent is the
// requester, or when that agent escalates with a reason and what it tried.
func routeOpsHygiene(rules askpolicy.Rules, payload map[string]any, requester string) {
	agent := strings.TrimSpace(rules.Routing.OpsAgent)
	if agent == "" {
		return
	}
	requester = stripActor(requester)
	if requester == stripActor(agent) {
		return
	}
	if reservedAsk(payload) {
		payload["category"] = "human_decision"
		return
	}
	if escalatedAsk(payload) {
		payload["category"] = "human_decision"
		return
	}
	category := strings.TrimSpace(anyStringValue(payload["category"]))
	if category == "human_decision" {
		return
	}
	if category != "ops_hygiene" && !mechanicalAsk.MatchString(anyStringValue(payload["title"])) &&
		strings.TrimSpace(anyStringValue(payload["watcher_health_kind"])) == "" {
		return
	}
	payload["category"] = "ops_hygiene"
	payload["recipient_actor_id"] = agent
	payload["routed_to"] = "ops_agent"
}

func reservedAsk(payload map[string]any) bool {
	if payload["human_reserved"] == true {
		return true
	}
	stakes := asMapValue(payload["stakes"])
	if stakes["irreversible"] == true || strings.TrimSpace(anyStringValue(stakes["cost"])) != "" {
		return true
	}
	return reservedTopics[strings.TrimSpace(anyStringValue(payload["topic"]))]
}

func escalatedAsk(payload map[string]any) bool {
	esc := asMapValue(payload["escalation"])
	reason := strings.TrimSpace(anyStringValue(esc["reason"]))
	tried := strings.TrimSpace(anyStringValue(esc["attempted"]))
	return len([]rune(reason)) >= 20 && len([]rune(tried)) >= 20
}
