package server

import (
	"net/http"
	"strings"
)

// Reading standing rulings is open to
// every member, because an agent checks them before it asks; making or
// revoking one is a human act, enforced in the handlers.
func registerRulingRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerAskPolicyRoutes(registerRoute, opts)
	registerRoute("/inbox/responses", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) { handleRespondInboxItems(w, r, opts) })
	registerLifecycleBatchRoutes(registerRoute, opts)
	registerInboxThreadRoutes(registerRoute, opts)

	registerRoute("/rulings", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationNone, supported: true}
		case http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			handleOperatingRulingPage(w, r, opts)
			return
		}
		handleCreateRuling(w, r, opts)
	})
	registerRoute("/rulings/projection", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleOperatingRulingPage(w, r, opts)
	})
	registerRoute("/rulings/propose", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		handleProposeOperatingRuling(w, r, opts)
	})
	registerRoute("/rulings/withdraw", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		handleWithdrawOperatingRulings(w, r, opts)
	})
	registerRoute("/rulings/", func(r *http.Request) routeAccessRequirement {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/rulings/"), "/")
		if len(parts) == 3 && parts[0] != "" && parts[1] == "matcher" && parts[2] == "test" {
			return exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodPost)(r)
		}
		if len(parts) == 2 && parts[0] != "" && (parts[1] == "revoke" || parts[1] == "confirm") && r.Method == http.MethodPost {
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/rulings/"), "/")
		switch {
		case len(parts) == 3 && parts[0] != "" && parts[1] == "matcher" && parts[2] == "test" && r.Method == http.MethodPost:
			handleAskLint(w, r, opts, parts[0])
		case len(parts) == 3 && parts[0] != "" && parts[1] == "matcher" && parts[2] == "test":
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
		case len(parts) == 2 && parts[0] != "" && parts[1] == "confirm" && r.Method == http.MethodPost:
			handleConfirmOperatingRuling(w, r, opts, parts[0])
		case len(parts) == 2 && parts[0] != "" && parts[1] == "revoke" && r.Method == http.MethodPost:
			handleRevokeRuling(w, r, opts, parts[0])
		case len(parts) == 2 && parts[0] != "" && (parts[1] == "confirm" || parts[1] == "revoke"):
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
		default:
			writeError(w, http.StatusNotFound, "not_found", "unknown request")
		}
	})
}
