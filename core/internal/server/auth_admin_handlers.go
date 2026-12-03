package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"agent-nexus-core/internal/auth"
)

func mountAuthAccessRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/auth/admins", authAdminRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleAuthAdminRoutes(w, r, opts) })
	registerRoute("/auth/access-requests", accessRequestRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleAccessRequestRoutes(w, r, opts) })
	registerRoute("/auth/access-requests/", accessRequestRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleAccessRequestRoutes(w, r, opts) })
	registerRoute("/auth/access/index", exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) { handlePrivateAccessIndex(w, r, opts) })
	registerRoute("/auth/access/summary", accessRequestRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleAccessRequestRoutes(w, r, opts) })
	registerRoute("/auth/admins/", authAdminRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleAuthAdminRoutes(w, r, opts) })
}

func authAdminRouteAccess(r *http.Request) routeAccessRequirement {
	if r.URL.Path == "/auth/admins" {
		return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationNone, http.MethodGet)(r)
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/auth/admins/"), "/")
	if len(parts) == 2 && parts[0] != "" && (parts[1] == "grant" || parts[1] == "revoke") {
		return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationBusiness, http.MethodPost)(r)
	}
	return routeAccessRequirement{}
}

func handleAuthAdminRoutes(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	if r.URL.Path == "/auth/admins" && r.Method == http.MethodGet {
		if _, ok := requireAuthAdminPrincipal(w, r, opts); !ok {
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			var err error
			limit, err = strconv.Atoi(raw)
			if err != nil {
				writeError(w, 400, "invalid_request", "limit must be 1..200")
				return
			}
		}
		items, err := opts.authStore.AuthAdminPage(r.Context(), limit, r.URL.Query().Get("cursor"))
		if errors.Is(err, auth.ErrInvalidRequest) {
			writeError(w, 400, "invalid_request", "invalid admin pagination")
			return
		}
		if err != nil {
			writeInternalError(w, r, err, "failed to list auth admins")
			return
		}
		writeJSON(w, 200, map[string]any{"admins": items.Admins, "next_cursor": items.NextCursor, "has_more": items.HasMore})
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/auth/admins/"), "/")
	if len(parts) != 2 || parts[0] == "" || (parts[1] != "grant" && parts[1] != "revoke") || r.Method != http.MethodPost {
		writeError(w, 404, "not_found", "endpoint not found")
		return
	}
	actor, ok := requireHumanPrincipal(w, r, opts)
	if !ok {
		return
	}
	item, err := opts.authStore.SetAuthAdmin(r.Context(), parts[0], parts[1] == "grant", *actor)
	if err != nil {
		if writeGrantPolicyError(w, err) {
			return
		}
		switch {
		case errors.Is(err, auth.ErrHumanRequired):
			writeError(w, 403, "human_required", "only humans can change auth-admin grants")
		case errors.Is(err, auth.ErrAgentNotFound):
			writeError(w, 404, "not_found", "agent principal not found")
		case errors.Is(err, auth.ErrInvalidRequest):
			writeError(w, 400, "invalid_request", "auth-admin grants require an active agent principal")
		default:
			writeInternalError(w, r, err, "failed to change auth-admin grant")
		}
		return
	}
	writeJSON(w, 200, map[string]any{"admin": item})
}

func handleSetPrincipalGrants(w http.ResponseWriter, r *http.Request, opts handlerOptions, target string) {
	actor, ok := requireHumanPrincipal(w, r, opts)
	if !ok {
		return
	}
	var request struct {
		Key      string   `json:"request_key"`
		Grants   []string `json:"grants"`
		Expected []string `json:"expected_grants,omitempty"`
	}
	if !decodeJSONBody(w, r, &request) {
		return
	}
	hash, err := hashJSONPayload(map[string]any{"principal_id": target, "request": request})
	if err != nil {
		writeError(w, 400, "invalid_request", "invalid grants")
		return
	}
	result, err := opts.authStore.SetGrants(r.Context(), target, request.Grants, request.Expected, request.Key, hash, *actor)
	if writeGrantPolicyError(w, err) {
		return
	}
	switch {
	case errors.Is(err, auth.ErrHumanRequired):
		writeError(w, 403, "human_required", "only humans can change grants")
	case errors.Is(err, auth.ErrInvalidRequest):
		writeError(w, 400, "invalid_request", "provide unique grants for an active agent and a request key")
	case errors.Is(err, auth.ErrAgentNotFound):
		writeError(w, 404, "not_found", "agent principal not found")
	case errors.Is(err, auth.ErrGrantReplayConflict):
		writeError(w, 409, "conflict", "request key was used for a different grant update")
	case err != nil:
		writeInternalError(w, r, err, "failed to change grants")
	default:
		writeJSON(w, 200, map[string]any{"principal_id": result.PrincipalID, "grants": result.Grants, "previous_grants": result.PreviousGrants})
	}
}
