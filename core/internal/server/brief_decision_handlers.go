package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"agent-nexus-core/internal/primitives"
)

func registerBriefRoutes(register func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	register("/brief", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleGetBriefV1(w, r, opts)
	})
	register("/brief/decisions", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleListBriefDecisions(w, r, opts)
	})
	register("/brief/decisions/{ask_id}", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleGetBriefDecision(w, r, opts)
	})
}

func handleGetBriefDecision(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
		return
	}
	store, reader, ctx, closeRead, ok := beginBriefDecisionRead(w, r, opts)
	if !ok {
		return
	}
	defer closeRead()
	decision, err := store.BriefDecision(ctx, reader, time.Now().UTC(), strings.TrimSpace(r.PathValue("ask_id")))
	if err != nil {
		writeBriefDecisionError(w, err)
		return
	}
	if err := store.AnnotateDecisionMoot(ctx, []map[string]any{decision}); err != nil {
		writeBriefDecisionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decision": decision})
}

func handleListBriefDecisions(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
		return
	}
	limit := primitives.BriefSectionLimit
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > primitives.BriefSectionLimit {
			writeError(w, http.StatusBadRequest, "invalid_request", "limit must be from 0 to 50")
			return
		}
		limit = n
	}
	store, reader, ctx, closeRead, ok := beginBriefDecisionRead(w, r, opts)
	if !ok {
		return
	}
	defer closeRead()
	items, next, total, err := store.BriefDecisionPage(ctx, reader, time.Now().UTC(), limit, strings.TrimSpace(r.URL.Query().Get("cursor")))
	if err != nil {
		writeBriefDecisionError(w, err)
		return
	}
	if items == nil {
		items = []map[string]any{}
	}
	if err := store.AnnotateDecisionMoot(ctx, items); err != nil {
		writeBriefDecisionError(w, err)
		return
	}
	body := map[string]any{"decisions": items, "total": total}
	if next != "" {
		body["next_cursor"] = next
	}
	writeJSON(w, http.StatusOK, body)
}

func beginBriefDecisionRead(w http.ResponseWriter, r *http.Request, opts handlerOptions) (*primitives.Store, primitives.BriefReader, context.Context, func(), bool) {
	store, ok := opts.primitiveStore.(*primitives.Store)
	if !ok || store == nil {
		writeError(w, http.StatusServiceUnavailable, "brief_unavailable", "brief store is not configured")
		return nil, primitives.BriefReader{}, nil, nil, false
	}
	reader := primitives.BriefReader{Kind: "human", Visible: planVisibility(r, opts)}
	if p, ok := cachedAuthenticatedPrincipal(r); ok && p != nil {
		reader.ActorID = strings.TrimPrefix(p.ActorID, "actor:")
		reader.Display = firstNonEmptyBriefString(p.Username, p.AgentID, p.ActorID)
		if p.PrincipalKind != "" {
			reader.Kind = p.PrincipalKind
		}
	}
	ctx, closeRead, err := store.BeginResourceRead(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "decision could not be loaded")
		return nil, primitives.BriefReader{}, nil, nil, false
	}
	return store, reader, ctx, closeRead, true
}

func writeBriefDecisionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, primitives.ErrBriefDecisionNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Ask not found")
	case errors.Is(err, primitives.ErrBriefDecisionNotOpen):
		writeError(w, http.StatusConflict, "not_open", "This ask is no longer open.")
	case errors.Is(err, primitives.ErrBriefDecisionCursor):
		writeError(w, http.StatusBadRequest, "invalid_request", "That page cursor is not valid.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "decision could not be loaded")
	}
}
