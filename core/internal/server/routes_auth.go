package server

import (
	"net/http"
	"strings"
)

func registerAuthRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/actors", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationNone, supported: true}
		case http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessDevOnlyLegacyActor, mutation: routeMutationBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			handleRegisterActor(w, r, opts)
		case http.MethodGet:
			handleListActors(w, r, opts.actorRegistry)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST and GET are supported")
		}
	})

	registerRoute("/auth/hosts/", hostRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleHostAuthRoutes(w, r, opts) })
	registerRoute("/auth/hosts/enrollments", hostRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleHostAuthRoutes(w, r, opts) })
	registerRoute("/auth/hosts/enrollment-tokens", hostRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleHostAuthRoutes(w, r, opts) })

	registerRoute("/auth/bootstrap/status", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationAuthCeremony, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleBootstrapStatus(w, r, opts)
	})

	registerRoute("/auth/invites", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessAuthenticatedPrincipal, mutation: routeMutationNone, supported: true}
		case http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessAuthenticatedPrincipal, mutation: routeMutationPrincipalGrowth, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListInvites(w, r, opts)
		case http.MethodPost:
			handleCreateInvite(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
		}
	})

	mountAuthAccessRoutes(registerRoute, opts)

	registerRoute("/auth/principals", exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleListAuthPrincipals(w, r, opts)
	})

	registerRoute("/auth/principals/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/auth/principals/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		if target, ok := strings.CutSuffix(remainder, "/grants"); ok && target != "" && !strings.Contains(target, "/") {
			return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationBusiness, http.MethodPut)(r)
		}
		if strings.Count(remainder, "/") != 1 || !strings.HasSuffix(remainder, "/revoke") {
			return routeAccessRequirement{}
		}
		agentID := strings.TrimSuffix(remainder, "/revoke")
		agentID = strings.TrimSuffix(agentID, "/")
		if strings.TrimSpace(agentID) == "" || strings.Contains(agentID, "/") {
			return routeAccessRequirement{}
		}
		return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationAuthCeremony, http.MethodPost)(r)
	}, func(w http.ResponseWriter, r *http.Request) {
		remainder := strings.TrimPrefix(r.URL.Path, "/auth/principals/")
		if target, ok := strings.CutSuffix(remainder, "/grants"); ok && r.Method == http.MethodPut {
			handleSetPrincipalGrants(w, r, opts, target)
			return
		}
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		agentID := strings.TrimSuffix(strings.TrimSuffix(remainder, "/revoke"), "/")
		if agentID == "" || strings.Contains(agentID, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		handleRevokePrincipal(w, r, opts, agentID)
	})

	registerRoute("/auth/audit", exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleListAuthAudit(w, r, opts)
	})

	registerRoute("/auth/invites/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/auth/invites/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		if strings.Count(remainder, "/") != 1 || !strings.HasSuffix(remainder, "/revoke") {
			return routeAccessRequirement{}
		}
		inviteID := strings.TrimSuffix(remainder, "/revoke")
		inviteID = strings.TrimSuffix(inviteID, "/")
		if strings.TrimSpace(inviteID) == "" || strings.Contains(inviteID, "/") {
			return routeAccessRequirement{}
		}
		return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationAuthCeremony, http.MethodPost)(r)
	}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		remainder := strings.TrimPrefix(r.URL.Path, "/auth/invites/")
		inviteID := strings.TrimSuffix(strings.TrimSuffix(remainder, "/revoke"), "/")
		if inviteID == "" || strings.Contains(inviteID, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		handleRevokeInvite(w, r, opts, inviteID)
	})

	for _, path := range []string{"/deliveries", "/deliveries/", "/notification-settings"} {
		registerRoute(path, deliveryRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleDeliveryRoutes(w, r, opts) })
	}
	for _, path := range []string{"/adapters", "/adapters/", "/series", "/series/"} {
		registerRoute(path, seriesRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleSeriesRoutes(w, r, opts) })
	}
	registerRoute("/auth/token", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationAuthAccessCeremony, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleIssueAuthToken(w, r, opts)
	})

	registerRoute("/auth/passkey/register/options", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationPrincipalGrowth, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handlePasskeyRegisterOptions(w, r, opts)
	})

	registerRoute("/auth/passkey/register/verify", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationPrincipalGrowth, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handlePasskeyRegisterVerify(w, r, opts)
	})

	registerRoute("/auth/passkey/login/options", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationAuthAccessCeremony, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handlePasskeyLoginOptions(w, r, opts)
	})

	registerRoute("/auth/passkey/login/verify", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationAuthAccessCeremony, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handlePasskeyLoginVerify(w, r, opts)
	})

	registerRoute("/auth/passkey/dev/register", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationPrincipalGrowth, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handlePasskeyDevRegister(w, r, opts)
	})

	registerRoute("/auth/passkey/dev/login", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationAuthAccessCeremony, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handlePasskeyDevLogin(w, r, opts)
	})
}
