package server

import (
	"net/http"
	"strings"
)

func registerSessionWorkRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/sessions", sessionsRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleSessions(w, r, opts) })
	registerRoute("/sessions/", sessionsRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleSessions(w, r, opts) })

	registerRoute("/work", workRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleWork(w, r, opts) })
	registerRoute("/work/", workRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleWork(w, r, opts) })
}

func registerWorkSurfaceRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/attention/visits", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) { handleAttentionVisit(w, r, opts) })
	registerRoute("/attention/changes", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) { handleAttentionChanges(w, r, opts) })
	registerBriefRoutes(registerRoute, opts)
	registerRoute("/watch/trends", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) { handleGetWatchTrends(w, r, opts) })
	registerRoute("/overview", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) { handleGetOverview(w, r, opts) })
	registerRoute("/overview/changes", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) { handleOverviewChanges(w, r, opts) })
	registerRoute("/workspace/dashboard/pins", func(r *http.Request) routeAccessRequirement {
		if r.Method == http.MethodGet {
			return exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet)(r)
		}
		return exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPut)(r)
	}, func(w http.ResponseWriter, r *http.Request) { handleDashboardPins(w, r, opts) })
	registerRoute("/workspace/dashboard/reports", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) { handleListWorkspaceDashboardReports(w, r, opts) })
	registerRoute("/workspace/dashboard", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPut), func(w http.ResponseWriter, r *http.Request) { handleSetWorkspaceDashboard(w, r, opts) })

	registerRoute("/home/unread", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleGetHomeUnread(w, r, opts)
	})

	registerRoute("/home/read", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		handleMarkHomeRead(w, r, opts)
	})

	registerRoute("/refs/resolve", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, 405, "method_not_allowed", "only POST is supported")
			return
		}
		handleResolveRefs(w, r, opts)
	})

	registerRoute("/ref-edges", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleListRefEdges(w, r, opts)
	})

	registerRoute("/cards", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet, http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListCards(w, r, opts)
		case http.MethodPost:
			handleCreateCardGlobal(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
		}
	})

	registerRoute("/cards/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/cards/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		switch {
		case strings.HasSuffix(remainder, "/revisions"):
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: r.Method == http.MethodGet || r.Method == http.MethodPost}
		case strings.Contains(remainder, "/revisions/"):
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: r.Method == http.MethodGet}
		case strings.HasSuffix(remainder, "/plan"):
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: r.Method == http.MethodGet || r.Method == http.MethodPut}
		case strings.HasSuffix(remainder, "/timeline"):
			if r.Method == http.MethodGet {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/archive"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/trash"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/restore"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/purge"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/move"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/lease"):
			if r.Method == http.MethodGet {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.HasSuffix(remainder, "/lease/acquire"), strings.HasSuffix(remainder, "/lease/renew"), strings.HasSuffix(remainder, "/lease/release"):
			if r.Method == http.MethodPost {
				return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
			}
			return routeAccessRequirement{}
		case strings.Contains(remainder, "/"):
			return routeAccessRequirement{}
		case r.Method == http.MethodGet || r.Method == http.MethodPatch:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		remainder := strings.TrimPrefix(r.URL.Path, "/cards/")
		if strings.HasSuffix(remainder, "/plan") {
			id := strings.TrimSuffix(remainder, "/plan")
			if id == "" || strings.Contains(id, "/") {
				writeError(w, 404, "not_found", "endpoint not found")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodPut {
				writeError(w, 405, "method_not_allowed", "only GET and PUT are supported")
				return
			}
			handleCardPlan(w, r, opts, id)
			return
		}
		if remainder == "" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		if strings.HasSuffix(remainder, "/timeline") {
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			cardID := strings.TrimSuffix(remainder, "/timeline")
			cardID = strings.TrimSuffix(cardID, "/")
			if cardID == "" || strings.Contains(cardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleGetCardTimeline(w, r, opts, cardID)
			return
		}
		if strings.HasSuffix(remainder, "/revisions") {
			cardID := strings.TrimSuffix(remainder, "/revisions")
			cardID = strings.TrimSuffix(cardID, "/")
			if cardID == "" || strings.Contains(cardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			switch r.Method {
			case http.MethodGet:
				handleListCardRevisions(w, r, opts, cardID)
			case http.MethodPost:
				handleCreateCardRevision(w, r, opts, cardID)
			default:
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
			}
			return
		}
		if strings.Contains(remainder, "/revisions/") {
			parts := strings.Split(remainder, "/revisions/")
			if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" || strings.Contains(strings.TrimSuffix(parts[1], "/diff"), "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			if r.Method != http.MethodGet {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
				return
			}
			handleCardRevisionRead(w, r, opts, parts[0], parts[1])
			return
		}
		if strings.HasSuffix(remainder, "/archive") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			cardID := strings.TrimSuffix(remainder, "/archive")
			cardID = strings.TrimSuffix(cardID, "/")
			if cardID == "" || strings.Contains(cardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleArchiveCard(w, r, opts, cardID)
			return
		}
		if strings.HasSuffix(remainder, "/trash") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			cardID := strings.TrimSuffix(remainder, "/trash")
			cardID = strings.TrimSuffix(cardID, "/")
			if cardID == "" || strings.Contains(cardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleTrashCard(w, r, opts, cardID)
			return
		}
		if strings.HasSuffix(remainder, "/restore") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			cardID := strings.TrimSuffix(remainder, "/restore")
			cardID = strings.TrimSuffix(cardID, "/")
			if cardID == "" || strings.Contains(cardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleRestoreArchivedCard(w, r, opts, cardID)
			return
		}
		if strings.HasSuffix(remainder, "/purge") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			cardID := strings.TrimSuffix(remainder, "/purge")
			cardID = strings.TrimSuffix(cardID, "/")
			if cardID == "" || strings.Contains(cardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handlePurgeArchivedCard(w, r, opts, cardID)
			return
		}
		if strings.HasSuffix(remainder, "/move") {
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			cardID := strings.TrimSuffix(remainder, "/move")
			cardID = strings.TrimSuffix(cardID, "/")
			if cardID == "" || strings.Contains(cardID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			handleMoveCard(w, r, opts, cardID)
			return
		}
		if cardID, action, ok := cardLeaseAction(remainder); ok {
			handleCardLease(w, r, opts, cardID, action)
			return
		}
		if strings.Contains(remainder, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		switch r.Method {
		case http.MethodGet:
			handleGetCard(w, r, opts, remainder)
		case http.MethodPatch:
			handlePatchCard(w, r, opts, remainder)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and PATCH are supported")
		}
	})
}
