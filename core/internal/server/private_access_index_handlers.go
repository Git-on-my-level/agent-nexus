package server

import (
	"errors"
	"net/http"

	"agent-nexus-core/internal/auth"
)

func privateAccessIndexRouteAccess(r *http.Request) routeAccessRequirement {
	switch r.Method {
	case http.MethodGet:
		return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationNone, http.MethodGet)(r)
	case http.MethodPut:
		return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationBusiness, http.MethodPut)(r)
	default:
		return routeAccessRequirement{}
	}
}

func handlePrivateAccessIndex(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and PUT are supported")
		return
	}
	actor, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	if !actor.CanAdministerPrivateAccessIndex() {
		writeError(w, http.StatusForbidden, "human_required", "a human session with access.admin is required")
		return
	}
	var status auth.PrivateAccessIndexStatus
	var err error
	if r.Method == http.MethodGet {
		status, err = opts.authStore.PrivateAccessIndexStatus(r.Context(), *actor)
	} else {
		var request struct {
			Mode string `json:"mode"`
		}
		if !decodeJSONBodySyntax(w, r, &request) {
			return
		}
		status, err = opts.authStore.SetPrivateAccessIndexMode(r.Context(), *actor, request.Mode)
	}
	switch {
	case errors.Is(err, auth.ErrHumanRequired):
		writeError(w, http.StatusForbidden, "human_required", "a human session with access.admin is required")
	case errors.Is(err, auth.ErrInvalidRequest):
		writeError(w, http.StatusBadRequest, "invalid_request", "mode must be off, compare, or on")
	case err != nil:
		writeInternalError(w, r, err, "private access index operation failed")
	default:
		writeJSON(w, http.StatusOK, map[string]any{
			"mode": status.Mode, "ready": status.Ready, "pending_generation": status.PendingGeneration,
			"scan": status.Scan, "compare": status.Compare,
		})
	}
}
