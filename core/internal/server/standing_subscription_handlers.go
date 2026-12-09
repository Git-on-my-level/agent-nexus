package server

import (
	"agent-nexus-core/internal/primitives"
	"context"
	"errors"
	"net/http"
	"strings"
)

// Standing (ask-independent) webhook subscriptions are an agent's own wake
// transport. Every response is actor-scoped, uncached and secret-free; the
// signing secret is returned exactly once, by POST.
const standingSubscriptionsPath = "/agent-inbox/subscriptions"

type standingSubscriptionStore interface {
	ListStandingSubscriptions(context.Context, string) ([]primitives.StandingSubscription, error)
	DisableStandingSubscription(context.Context, string, string) error
}

func registerStandingSubscriptionRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute(standingSubscriptionsPath, standingSubscriptionsRouteAccess, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			handleAskSubscription(w, r, opts, "")
		case http.MethodGet:
			handleListStandingSubscriptions(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
		}
	})
	registerRoute(standingSubscriptionsPath+"/", standingSubscriptionRouteAccess, func(w http.ResponseWriter, r *http.Request) {
		id, ok := standingSubscriptionID(r)
		if !ok || r.Method != http.MethodDelete {
			writeError(w, http.StatusNotFound, "not_found", "subscription not found")
			return
		}
		handleDisableStandingSubscription(w, r, opts, id)
	})
}

func standingSubscriptionsRouteAccess(r *http.Request) routeAccessRequirement {
	switch r.Method {
	case http.MethodGet:
		return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationNone, supported: true}
	case http.MethodPost:
		return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
	}
	return routeAccessRequirement{}
}

func standingSubscriptionRouteAccess(r *http.Request) routeAccessRequirement {
	if _, ok := standingSubscriptionID(r); ok && r.Method == http.MethodDelete {
		return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
	}
	return routeAccessRequirement{}
}

func standingSubscriptionID(r *http.Request) (string, bool) {
	id := strings.TrimPrefix(r.URL.Path, standingSubscriptionsPath+"/")
	if id == "" || len(id) > 128 || strings.Contains(id, "/") {
		return "", false
	}
	return id, true
}

func standingSubscriptionPrincipal(w http.ResponseWriter, r *http.Request, opts handlerOptions) (string, standingSubscriptionStore, bool) {
	p, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return "", nil, false
	}
	if !isAgentPrincipal(p) {
		writeError(w, http.StatusForbidden, "agent_required", "only an agent can manage its standing subscriptions")
		return "", nil, false
	}
	store, ok := opts.primitiveStore.(standingSubscriptionStore)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "primitives_unavailable", "subscriptions unavailable")
		return "", nil, false
	}
	return p.ActorID, store, true
}

func handleListStandingSubscriptions(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	actor, store, ok := standingSubscriptionPrincipal(w, r, opts)
	if !ok {
		return
	}
	items, err := store.ListStandingSubscriptions(r.Context(), actor)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "cannot list subscriptions")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": items})
}

func handleDisableStandingSubscription(w http.ResponseWriter, r *http.Request, opts handlerOptions, id string) {
	actor, store, ok := standingSubscriptionPrincipal(w, r, opts)
	if !ok {
		return
	}
	if err := store.DisableStandingSubscription(r.Context(), actor, id); err != nil {
		if errors.Is(err, primitives.ErrNotFound) || errors.Is(err, primitives.ErrForbidden) {
			writeError(w, http.StatusNotFound, "not_found", "subscription not found")
		} else {
			writeError(w, http.StatusInternalServerError, "internal_error", "cannot remove subscription")
		}
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "enabled": false})
}
