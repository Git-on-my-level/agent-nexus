package server

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"agent-nexus-core/internal/primitives"
)

type briefStore interface {
	Brief(ctx context.Context, reader primitives.BriefReader, now time.Time) (map[string]any, error)
}

// handleGetBriefV1 serves brief.v1: the caller's decisions, initiatives
// against their promises, own asks and answers, for this workspace only.
func handleGetBriefV1(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	store, ok := opts.primitiveStore.(briefStore)
	if !ok {
		writeError(w, 503, "brief_unavailable", "brief store is not configured")
		return
	}
	reader := primitives.BriefReader{Kind: "human", Visible: planVisibility(r, opts)}
	if values, ok := r.URL.Query()["rollup"]; ok {
		summary, valid := parseBriefRollup(values)
		if !valid {
			writeError(w, 400, "invalid_request", "rollup must be full or summary")
			return
		}
		reader.RollupSummary = summary
	}
	if p, ok := cachedAuthenticatedPrincipal(r); ok && p != nil {
		reader.ActorID = strings.TrimPrefix(p.ActorID, "actor:")
		reader.Display = firstNonEmptyBriefString(p.Username, p.AgentID, p.ActorID)
		if p.PrincipalKind != "" {
			reader.Kind = p.PrincipalKind
		}
	}
	ctx := r.Context()
	if canonical, ok := opts.primitiveStore.(*primitives.Store); ok {
		readCtx, closeRead, err := canonical.BeginResourceRead(ctx)
		if err != nil {
			writeError(w, 500, "internal_error", "brief could not be loaded")
			return
		}
		defer closeRead()
		ctx = readCtx
	}
	brief, err := store.Brief(ctx, reader, time.Now().UTC())
	if err != nil {
		writeError(w, 500, "internal_error", "brief could not be loaded")
		return
	}
	if policy, ok := brief["ask_policy"].(map[string]any); ok {
		if known := r.URL.Query().Get("ask_policy_digest"); known != "" {
			policy["changed_since_last_orient"] = known != policy["digest"]
		}
	}
	if p, ok := cachedAuthenticatedPrincipal(r); ok && p != nil && reader.Kind == "agent" {
		brief["grants"] = append([]string{}, p.Grants...)
	}
	if decisions, ok := brief["decisions"].([]map[string]any); ok {
		if canonical, ok := opts.primitiveStore.(*primitives.Store); ok {
			if err := canonical.AnnotateDecisionMoot(ctx, decisions); err != nil {
				log.Printf("anx-core: decision moot annotation unavailable: %s", serverFaultClass(err))
			}
		}
	}
	if reader.Kind == "human" {
		if lapsed, ok := brief["lapsed_asks"].([]map[string]any); ok && len(lapsed) > 0 && opts.authStore != nil {
			if granted, err := opts.authStore.HasAgentGrants(r.Context()); err == nil {
				brief["has_agent_grants"] = granted
			}
		}
		if reader.ActorID != "" {
			if err := appendOperatingRulingDecisions(ctx, opts.primitiveStore, brief); err != nil {
				log.Printf("anx-core: pending ruling proposals unavailable: %s", serverFaultClass(err))
				brief["warnings"] = []map[string]string{{
					"code": "ruling_proposals_unavailable", "message": "Pending ruling proposals are temporarily unavailable.",
				}}
			}
		}
	}
	writeJSON(w, http.StatusOK, brief)
}

func parseBriefRollup(values []string) (summary bool, valid bool) {
	if len(values) != 1 {
		return false, false
	}
	switch values[0] {
	case "full":
		return false, true
	case "summary":
		return true, true
	default:
		return false, false
	}
}

func firstNonEmptyBriefString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
