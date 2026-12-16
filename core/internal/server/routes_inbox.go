package server

import (
	"net/http"
	"strings"
)

func registerInboxRoutes(registerRoute, registerStreamRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/inbox", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleGetInbox(w, r, opts)
	})

	registerStandingSubscriptionRoutes(registerRoute, opts)
	registerRoute("/asks/", func(r *http.Request) routeAccessRequirement {
		rest := strings.TrimPrefix(r.URL.Path, "/asks/")
		parts := strings.Split(rest, "/")
		if len(parts) == 2 && parts[0] != "" && ((parts[1] == "presentation" && r.Method == http.MethodGet) || ((parts[1] == "revise" || parts[1] == "retire" || parts[1] == "triage" || parts[1] == "resolve") && r.Method == http.MethodPost)) {
			mutation := routeMutationNone
			if r.Method == http.MethodPost {
				mutation = routeMutationBusiness
			}
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: mutation, supported: true}
		}
		if len(parts) == 1 && parts[0] == "batch" && r.Method == http.MethodPost {
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		}
		if len(parts) == 1 && parts[0] == "retire" && r.Method == http.MethodPost {
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
		}
		if len(parts) == 1 && parts[0] != "" && r.Method == http.MethodGet {
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		}
		if len(parts) == 2 && parts[0] != "" && r.Method == http.MethodPost && (parts[1] == "subscriptions" || parts[1] == "delivery") {
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/asks/")
		parts := strings.Split(rest, "/")
		if len(parts) == 1 && parts[0] == "batch" && r.Method == http.MethodPost {
			handleCreateAskBatch(w, r, opts)
			return
		}
		if len(parts) == 1 && parts[0] == "retire" && r.Method == http.MethodPost {
			handleRetireAsksBySubjectKey(w, r, opts)
			return
		}
		if len(parts) == 2 && r.Method == http.MethodPost {
			switch parts[1] {
			case "triage", "resolve":
				handleAskGrant(w, r, opts, parts[0], parts[1])
				return
			case "retire":
				handleAskRetirement(w, r, opts, parts[0])
				return
			case "revise":
				handleAskPresentation(w, r, opts, parts[0], true)
				return
			case "subscriptions":
				handleAskSubscription(w, r, opts, parts[0])
				return
			case "delivery":
				handleAskDeliveryReceipt(w, r, opts, parts[0])
				return
			}
		}
		if len(parts) == 2 && parts[1] == "presentation" && r.Method == http.MethodGet {
			handleAskPresentation(w, r, opts, parts[0], false)
			return
		}
		handleAskOutcome(w, r, opts, false)
	})
	registerAgentWakeRoutes(registerRoute, registerStreamRoute, opts)
	registerStreamRoute("asks/{ask_id}", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleAskOutcome(w, r, opts, true)
	})

	registerRulingRoutes(registerRoute, opts)

	registerRoute("/inbox/summary", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, 405, "method_not_allowed", "only GET is supported")
			return
		}
		handleGetInboxSummary(w, r, opts)
	})

	registerRoute("/inbox/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/inbox/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(remainder, "/respond") {
			prefix := strings.TrimSuffix(remainder, "/respond")
			prefix = strings.TrimSuffix(prefix, "/")
			if prefix == "" || strings.Contains(prefix, "/") {
				return routeAccessRequirement{}
			}
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		}
		if r.Method == http.MethodGet && !strings.Contains(remainder, "/") {
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) {
		remainder := strings.TrimPrefix(r.URL.Path, "/inbox/")
		if remainder == "" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		if r.Method == http.MethodPost && strings.HasSuffix(remainder, "/respond") {
			inboxID := strings.TrimSuffix(remainder, "/respond")
			inboxID = strings.TrimSuffix(inboxID, "/")
			if inboxID == "" || strings.Contains(inboxID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleRespondInboxItem(w, r, opts, inboxID)
			return
		}
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		inboxItemID := remainder
		if strings.Contains(inboxItemID, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		handleGetInboxItem(w, r, opts, inboxItemID)
	})

	registerStreamRoute("inbox", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleInboxStream(w, r, opts)
	})

	registerStreamRoute("agent-notification-receipts", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleAgentNotificationReceiptsStream(w, r, opts)
	})

	registerRoute("/agent-notifications", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleListAgentNotifications(w, r, opts)
	})

	registerRoute("/agent-inbox/asks", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleListAgentInboxAsks(w, r, opts)
	})

	registerRoute("/agent-inbox/answers/read", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleReadAgentInboxAnswer(w, r, opts)
	})

	registerRoute("/agent-notifications/read", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleReadAgentNotification(w, r, opts)
	})

	registerRoute("/agent-notifications/dismiss", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleDismissAgentNotification(w, r, opts)
	})

	registerRoute("/agent-wakeups/claim", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationInternalMaintenance, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleClaimAgentWakeup(w, r, opts)
	})

	registerRoute("/agent-wakeups/complete", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationInternalMaintenance, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleCompleteAgentWakeup(w, r, opts)
	})

	registerRoute("/agent-wakeups/fail", exactRouteAccess(routeAccessPublicAuthCeremony, routeMutationInternalMaintenance, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleFailAgentWakeup(w, r, opts)
	})

	registerRoute("/derived/rebuild", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationInternalMaintenance, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleRebuildDerived(w, r, opts)
	})
}
