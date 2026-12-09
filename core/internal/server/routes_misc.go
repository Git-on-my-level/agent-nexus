package server

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

func registerOpsAndMetaRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions, schemaVersion string) {
	registerRoute("/health", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		writeLivenessOK(w)
	})

	registerRoute("/livez", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		writeLivenessOK(w)
	})

	registerRoute("/readyz", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		if !checkReadiness(w, r, opts) {
			return
		}
		writeLivenessOK(w)
	})

	registerRoute("/ops/health", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}

		payload := map[string]any{"ok": true}
		if opts.projectionMaintainer != nil {
			payload["projection_maintenance"] = opts.projectionMaintainer.Snapshot(r.Context(), time.Now().UTC())
		}
		if len(opts.opsHealthSections) > 0 {
			keys := make([]string, 0, len(opts.opsHealthSections))
			for key := range opts.opsHealthSections {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				payload[key] = opts.opsHealthSections[key](r.Context())
			}
		}
		if readinessPayload := readinessErrorPayload(r, opts, true); readinessPayload != nil {
			for key, value := range readinessPayload {
				payload[key] = value
			}
			writeJSON(w, http.StatusServiceUnavailable, payload)
			return
		}
		writeJSON(w, http.StatusOK, payload)
	})

	registerRoute("/ops/usage-summary", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleGetUsageSummary(w, r, opts)
	})

	registerRoute("/v1/usage/summary", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleGetUsageV1Summary(w, r, opts)
	})

	registerRoute("/ops/blob-usage/rebuild", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationInternalMaintenance, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleRebuildBlobUsageLedger(w, r, opts)
	})

	registerRoute("/version", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		payload, err := versionPayload(opts, schemaVersion)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "meta_unavailable", "generated command metadata is not available")
			return
		}
		writeJSON(w, http.StatusOK, payload)
	})

	registerRoute("/meta/handshake", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleMetaHandshake(w, r, opts, schemaVersion)
	})

	registerRoute("/meta/commands", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleMetaCommands(w, r, opts)
	})

	registerRoute("/meta/commands/", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		commandID := strings.TrimPrefix(r.URL.Path, "/meta/commands/")
		commandID = strings.TrimSpace(commandID)
		if commandID == "" || strings.Contains(commandID, "/") {
			writeError(w, http.StatusNotFound, "not_found", "command metadata not found")
			return
		}
		handleMetaCommandByID(w, r, opts, commandID)
	})

	registerRoute("/meta/concepts", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		handleMetaConcepts(w, r, opts)
	})

	registerRoute("/meta/concepts/", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
			return
		}
		conceptName := strings.TrimPrefix(r.URL.Path, "/meta/concepts/")
		conceptName = strings.TrimSpace(conceptName)
		if conceptName == "" || strings.Contains(conceptName, "/") {
			writeError(w, http.StatusNotFound, "not_found", "concept metadata not found")
			return
		}
		handleMetaConceptByName(w, r, opts, conceptName)
	})
}

func registerSecretRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/secrets", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessAuthenticatedPrincipal, mutation: routeMutationNone, supported: true}
		case http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessAuthenticatedPrincipal, mutation: routeMutationBusiness, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListSecrets(w, r, opts)
		case http.MethodPost:
			handleCreateSecret(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
		}
	})

	registerRoute("/secrets/reveal-batch", exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationBusiness, http.MethodPost), func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		handleRevealSecretsBatch(w, r, opts)
	})

	registerRoute("/secrets/", func(r *http.Request) routeAccessRequirement {
		remainder := strings.TrimPrefix(r.URL.Path, "/secrets/")
		if remainder == "" {
			return routeAccessRequirement{}
		}
		if strings.HasSuffix(remainder, "/reveal") {
			secretID := strings.TrimSuffix(remainder, "/reveal")
			if strings.TrimSpace(secretID) == "" || strings.Contains(secretID, "/") {
				return routeAccessRequirement{}
			}
			return routeAccessRequirement{bucket: routeAccessAuthenticatedPrincipal, mutation: routeMutationBusiness, supported: true}
		}
		if strings.Contains(remainder, "/") {
			return routeAccessRequirement{}
		}
		return exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationBusiness, http.MethodPut, http.MethodDelete)(r)
	}, func(w http.ResponseWriter, r *http.Request) {
		remainder := strings.TrimPrefix(r.URL.Path, "/secrets/")
		if remainder == "" {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		if strings.HasSuffix(remainder, "/reveal") {
			secretID := strings.TrimSuffix(remainder, "/reveal")
			secretID = strings.TrimRight(secretID, "/")
			if secretID == "" || strings.Contains(secretID, "/") {
				writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
				return
			}
			if r.Method != http.MethodPost {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
				return
			}
			handleRevealSecret(w, r, opts, secretID)
			return
		}
		if strings.Contains(remainder, "/") {
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		secretID := remainder
		switch r.Method {
		case http.MethodPut:
			handleUpdateSecret(w, r, opts, secretID)
		case http.MethodDelete:
			handleDeleteSecret(w, r, opts, secretID)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only PUT and DELETE are supported")
		}
	})
}

func registerFleetRoutes(registerRoute, registerStreamRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/agents/me", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessAuthenticatedPrincipal, mutation: routeMutationNone, supported: true}
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleGetCurrentAgent(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
		}
	})
	registerRoute("/agents", commandCenterRunRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleAgents(w, r, opts) })
	registerRoute("/agents/", commandCenterRunRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleAgents(w, r, opts) })
	registerStreamRoute("agents", exactRouteAccess(routeAccessAuthenticatedPrincipal, routeMutationNone, http.MethodGet), func(w http.ResponseWriter, r *http.Request) {
		handleAgentChangesStream(w, r, opts)
	})
	registerRoute("/hosts", hostRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleHostRoutes(w, r, opts) })
	registerRoute("/hosts/", hostRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleHostRoutes(w, r, opts) })
	registerRoute("/runs", commandCenterRunRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleRuns(w, r, opts) })
	registerRoute("/runs/", commandCenterRunRouteAccess, func(w http.ResponseWriter, r *http.Request) { handleRuns(w, r, opts) })
}

func registerFallbackRoute(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	registerRoute("/", exactRouteAccess(routeAccessAlwaysPublic, routeMutationNone), func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
	})
}
