// HTTP handler construction. NewHandler wires middleware and delegates the
// route table to the routes_*.go registrars. Individual route handlers live
// in the neighbouring *_handlers.go files.

package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"agent-nexus-core/internal/buildinfo"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/requesttiming"
	"agent-nexus-core/internal/server/stream"
)

func NewHandler(schemaVersion string, options ...HandlerOption) http.Handler {
	opts := handlerOptions{
		reportPanels:                  &reportPanelCache{},
		coreVersion:                   strings.TrimSpace(schemaVersion),
		apiVersion:                    "v0",
		minCLIVersion:                 buildinfo.MinCompatibleCLI,
		recommendedCLIVersion:         buildinfo.MinCompatibleCLI,
		coreInstanceID:                "core-local",
		streamPollInterval:            time.Second,
		answerWakeFlushWhenNoOpenAsks: true,
		answerWakeQuietWindow:         DefaultAnswerWakeQuietWindow,
		allowUnauthenticatedWrites:    false,
	}
	for _, option := range options {
		option(&opts)
	}
	if opts.coreVersion == "" {
		opts.coreVersion = strings.TrimSpace(schemaVersion)
	}
	if opts.apiVersion == "" {
		opts.apiVersion = "v0"
	}
	if opts.minCLIVersion == "" {
		opts.minCLIVersion = buildinfo.MinCompatibleCLI
	}
	if opts.recommendedCLIVersion == "" {
		opts.recommendedCLIVersion = opts.minCLIVersion
	}
	if opts.coreInstanceID == "" {
		opts.coreInstanceID = "core-local"
	}
	if opts.streamPollInterval <= 0 {
		opts.streamPollInterval = time.Second
	}
	if strings.TrimSpace(opts.workspaceAccessMode) == "" {
		opts.workspaceAccessMode = WorkspaceAccessModeReadWrite
	}
	opts.requestBodyLimits = opts.requestBodyLimits.normalize()
	opts.routeRateLimits = opts.routeRateLimits.normalize()
	opts.rateLimiter = newRouteRateLimiter(opts.routeRateLimits)
	opts.agentChanges = newAgentChangeHub()
	opts.streamReads = &streamReadHub{}
	if (opts.workspaceHumanGrantVerifier != nil || opts.workspaceManagedGrantVerifier != nil) && opts.workspaceHumanGrantRateLimiter == nil {
		opts.workspaceHumanGrantRateLimiter = newRouteRateLimiter(RouteRateLimits{
			AuthRequestsPerMinute:  10,
			AuthBurst:              10,
			WriteRequestsPerMinute: 1,
			WriteBurst:             1,
		})
	}
	if (opts.workspaceHumanGrantVerifier != nil || opts.workspaceManagedGrantVerifier != nil) && opts.workspaceGrantSubjectRateLimiter == nil {
		opts.workspaceGrantSubjectRateLimiter = newWorkspaceGrantPrincipalRateLimiter(RouteRateLimits{
			AuthRequestsPerMinute:  defaultWorkspaceGrantSubjectRequestsPerMinute,
			AuthBurst:              defaultWorkspaceGrantSubjectBurst,
			WriteRequestsPerMinute: 1,
			WriteBurst:             1,
		})
	}

	mux := http.NewServeMux()
	admission := newReadAdmission()
	opts.readAdmission = admission
	registerRoute := func(pattern string, classify routeAccessClassifier, handler http.HandlerFunc) {
		if opts.routeObserver != nil {
			opts.routeObserver(pattern, classify)
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(requesttiming.WithOp(r.Context(), routeOp(r.Method, pattern)))
			started := time.Now()
			w = &faultResponseWriter{ResponseWriter: w, r: r, started: started}
			timed := r.Method == http.MethodGet && (r.URL.Path == "/overview" || r.URL.Path == "/inbox" || r.URL.Path == "/inbox/summary" || r.URL.Path == "/cards") ||
				r.Method == http.MethodPost && r.URL.Path == "/events"
			if timed {
				w = &serverTimingWriter{ResponseWriter: w, started: started}
			}
			requirement := enrichRouteMutationPolicy(r, classify(r))
			if !enforceRouteAccess(w, r, opts, requirement) {
				return
			}
			_, authenticated := cachedAuthenticatedPrincipal(r)
			if requirement.supported && requirement.bucket != routeAccessAlwaysPublic && (requirement.bucket != routeAccessPublicAuthCeremony || authenticated) {
				attachResourceAccessScope(r, opts)
				if !authorizeResourceSelectors(w, r) {
					return
				}
			}
			if !enforceWorkspaceWriteAccess(w, opts, requirement) {
				return
			}
			if bucket, scope := routeRateLimitForRequest(r, requirement); bucket != "" {
				if ok, retryAfter := opts.rateLimiter.allow(bucket, scope, time.Now().UTC()); !ok {
					writeRateLimitedError(w, bucket, retryAfter)
					return
				}
			}
			if limit := requestBodyLimitForRequest(r.URL.Path, r.Method, requirement, opts.requestBodyLimits); limit > 0 {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			// Unsupported routes are rejected by their handlers. Do not create a
			// provisional run before that rejection (or bypass read-only policy).
			attributed := requirement.supported
			if p, ok := cachedAuthenticatedPrincipal(r); ok && p.SeriesAdapter != "" {
				attributed = false
			}
			if attributed && !attachRunAttribution(w, r, opts) {
				return
			}
			if timed {
				addServerTiming(w, "auth", started)
			}
			path := r.URL.Path
			if hotProjectionRead(r) {
				release, err := admission.read(r.Context())
				if err != nil {
					writeError(w, 503, "unavailable", "request was cancelled while waiting for resource data")
					return
				}
				defer release()
			}

			// Unpaged card lists still take one bulk denial batch. Limited card
			// pages and board lists use the ordinary bounded snapshot.
			cardListWithView := path == "/cards" && r.URL.Query().Get("view") != ""
			unpagedCards := !cardListWithView && r.URL.Query().Get("summary") != "1" && r.URL.Query().Get("limit") == "" && (path == "/cards" || strings.HasPrefix(path, "/boards/") && strings.HasSuffix(path, "/cards"))
			if r.Method == http.MethodGet && unpagedCards {
				r = r.WithContext(primitives.WithInventoryAdmission(r.Context()))
			}
			readProjection := r.Method == http.MethodGet && (path == "/events" || path == "/home/unread" || strings.HasPrefix(path, "/topics/") && strings.HasSuffix(path, "/workspace"))
			cardSummaryPage := r.URL.Query().Get("summary") == "1" && (path == "/cards" || strings.HasPrefix(path, "/boards/") && strings.HasSuffix(path, "/cards"))
			readProjection = readProjection || r.Method == http.MethodGet && (path == "/work" || cardSummaryPage || path == "/cards" || path == "/boards" || strings.HasPrefix(path, "/boards/") && strings.HasSuffix(path, "/cards"))
			if canonical, ok := opts.primitiveStore.(*primitives.Store); ok && readProjection {
				stage := time.Now()
				ctx, closeRead, err := canonical.BeginResourceRead(r.Context())
				if path == "/cards" {
					addServerTiming(w, "card_snapshot", stage)
				}
				if err != nil {
					writeError(w, http.StatusServiceUnavailable, "unavailable", "resource data is unavailable")
					return
				}
				defer closeRead()
				r = r.WithContext(ctx)
			}
			if fault := faultFrom(w); fault != nil {
				fault.r = r
			}
			handler(w, r)
		})
	}
	registerStreamRoute := func(sub string, classify routeAccessClassifier, handler http.HandlerFunc) {
		if opts.routeObserver != nil {
			opts.routeObserver(stream.Prefix+sub, classify)
		}
		stream.Mount(mux, sub, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r = r.WithContext(requesttiming.WithOp(r.Context(), routeOp(r.Method, stream.Prefix+sub)))
			if opts.streamShutdown != nil {
				ctx, cancel := context.WithCancel(r.Context())
				stop := context.AfterFunc(opts.streamShutdown, cancel)
				defer func() { stop(); cancel() }()
				r = r.WithContext(ctx)
			}
			w = &faultResponseWriter{ResponseWriter: w, r: r, started: time.Now()}
			requirement := enrichRouteMutationPolicy(r, classify(r))
			if !enforceRouteAccess(w, r, opts, requirement) {
				return
			}
			attachResourceAccessScope(r, opts)
			if !authorizeResourceSelectors(w, r) {
				return
			}
			if !enforceWorkspaceWriteAccess(w, opts, requirement) {
				return
			}
			if bucket, scope := routeRateLimitForRequest(r, requirement); bucket != "" {
				if ok, retryAfter := opts.rateLimiter.allow(bucket, scope, time.Now().UTC()); !ok {
					writeRateLimitedError(w, bucket, retryAfter)
					return
				}
			}
			if limit := requestBodyLimitForRequest(r.URL.Path, r.Method, requirement, opts.requestBodyLimits); limit > 0 {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			if fault := faultFrom(w); fault != nil {
				fault.r = r
			}
			handler(w, r)
		}))
	}

	mux.HandleFunc(stream.Prefix, func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "stream_not_found", "stream endpoint not found")
	})

	registerSessionWorkRoutes(registerRoute, opts)
	registerOpsAndMetaRoutes(registerRoute, opts, schemaVersion)
	registerAuthRoutes(registerRoute, opts)
	registerSecretRoutes(registerRoute, opts)
	registerFleetRoutes(registerRoute, registerStreamRoute, opts)
	registerTopicRoutes(registerRoute, opts)
	registerThreadRoutes(registerRoute, opts)
	registerDocRoutes(registerRoute, opts)
	registerBoardRoutes(registerRoute, opts)
	registerEventListRoutes(registerRoute, opts)
	registerWorkSurfaceRoutes(registerRoute, opts)
	registerEventDetailRoutes(registerRoute, registerStreamRoute, opts)
	registerInboxRoutes(registerRoute, registerStreamRoute, opts)
	registerFallbackRoute(registerRoute, opts)

	corsOriginSet := make(map[string]bool, len(opts.corsAllowedOrigins))
	for _, o := range opts.corsAllowedOrigins {
		corsOriginSet[o] = true
	}

	seriesAdmission := newSeriesIngress()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		release, allowed := beginScopedSeriesRequest(w, r, opts, seriesAdmission)
		if !allowed {
			return
		}
		if release != nil {
			defer release()
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-XSS-Protection", "0")

		if len(corsOriginSet) > 0 {
			origin := r.Header.Get("Origin")
			if corsOriginSet["*"] {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if origin != "" && corsOriginSet[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-ANX-CLI-Version")
			w.Header().Set("Access-Control-Expose-Headers", "X-ANX-Core-Version, X-ANX-API-Version, X-ANX-Schema-Version, X-ANX-Min-CLI-Version, X-ANX-Recommended-CLI-Version, X-Request-ID")
			w.Header().Set("Access-Control-Max-Age", "3600")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}

		setVersionHeaders(w, opts, schemaVersion)
		if enforceCLIVersion(w, r, opts) {
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func routeOp(method, pattern string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete, http.MethodHead, http.MethodOptions:
		return method + "." + pattern
	default:
		return "other." + pattern
	}
}
