package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
)

type askPolicyStore interface {
	AskPolicy(context.Context, auth.Principal, time.Time) (map[string]any, error)
	AskPolicyHistory(context.Context, auth.Principal, int64, int) (map[string]any, error)
	PutAskPolicy(context.Context, auth.Principal, primitives.AskPolicyEdit, time.Time) (primitives.AskPolicyVersion, error)
	ProposeAskPolicy(context.Context, auth.Principal, primitives.AskPolicyProposal, time.Time) (primitives.AskPolicyVersion, error)
	DecideAskPolicy(context.Context, auth.Principal, int64, bool, string, time.Time) (primitives.AskPolicyVersion, error)
}

func registerAskPolicyRoutes(register func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	register("/ask-policy", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet)(r)
		case http.MethodPut:
			return exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPut)(r)
		default:
			return routeAccessRequirement{}
		}
	}, func(w http.ResponseWriter, r *http.Request) { handleAskPolicy(w, r, opts) })
	register("/ask-policy/versions", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodGet),
		func(w http.ResponseWriter, r *http.Request) { handleAskPolicy(w, r, opts) })
	register("/ask-policy/propose", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost),
		func(w http.ResponseWriter, r *http.Request) { handleAskPolicy(w, r, opts) })
	register("/ask-policy/", func(r *http.Request) routeAccessRequirement {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/ask-policy/"), "/")
		if len(parts) == 2 && parts[0] != "" && (parts[1] == "confirm" || parts[1] == "reject") {
			return exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationBusiness, http.MethodPost)(r)
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) { handleAskPolicy(w, r, opts) })
	register("/ask-lint", exactRouteAccess(routeAccessWorkspaceBusiness, routeMutationNone, http.MethodPost),
		func(w http.ResponseWriter, r *http.Request) { handleAskLint(w, r, opts, "") })
}

func handleAskPolicy(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	actor, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	store, ok := opts.primitiveStore.(askPolicyStore)
	if !ok {
		writeError(w, 503, "primitives_unavailable", "ask policy store is not configured")
		return
	}
	ctx, now := r.Context(), time.Now()
	switch {
	case r.URL.Path == "/ask-policy" && r.Method == http.MethodGet:
		out, err := store.AskPolicy(ctx, *actor, now)
		writeAskPolicyResult(w, r, 200, out, err)
	case r.URL.Path == "/ask-policy" && r.Method == http.MethodPut:
		var p primitives.AskPolicyEdit
		if !decodeJSONBody(w, r, &p) {
			return
		}
		out, err := store.PutAskPolicy(ctx, *actor, p, now)
		writeAskPolicyResult(w, r, 200, askPolicyJSON(out), err)
	case r.URL.Path == "/ask-policy":
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and PUT are supported")
	case r.URL.Path == "/ask-policy/versions" && r.Method == http.MethodGet:
		before, err := strconv.ParseInt(firstNonEmptyBriefString(r.URL.Query().Get("before"), "0"), 10, 64)
		limit, limitErr := strconv.Atoi(firstNonEmptyBriefString(r.URL.Query().Get("limit"), "20"))
		if err != nil || limitErr != nil || before < 0 || limit < 1 || limit > 50 {
			writeError(w, 400, "invalid_request", "use a positive before version and a limit between 1 and 50")
			return
		}
		out, err := store.AskPolicyHistory(ctx, *actor, before, limit)
		writeAskPolicyResult(w, r, 200, out, err)
	case r.URL.Path == "/ask-policy/versions":
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
	case r.URL.Path == "/ask-policy/propose" && r.Method == http.MethodPost:
		var p primitives.AskPolicyProposal
		if !decodeJSONBody(w, r, &p) || !requireRulingRequestKey(w, p.RequestKey) {
			return
		}
		status, out, err := executeAtomicMutation(ctx, opts.primitiveStore, "asks.policy.propose", actor.ActorID, p.RequestKey, p, 201, func(ctx context.Context) (map[string]any, error) {
			proposed, err := store.ProposeAskPolicy(ctx, *actor, p, now)
			return askPolicyJSON(proposed), err
		})
		writeAskPolicyResult(w, r, status, out, err)
	case r.URL.Path == "/ask-policy/propose":
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
	default:
		versionText, action, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/ask-policy/"), "/")
		version, err := strconv.ParseInt(versionText, 10, 64)
		if !ok || err != nil || version < 1 || (action != "confirm" && action != "reject") {
			writeError(w, http.StatusNotFound, "not_found", "unknown request")
			return
		}
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
			return
		}
		var p struct {
			Decision string `json:"decision_ref"`
		}
		if !decodeJSONBodyAllowEmpty(w, r, &p) {
			return
		}
		out, err := store.DecideAskPolicy(ctx, *actor, version, action == "confirm", strings.TrimSpace(p.Decision), now)
		writeAskPolicyResult(w, r, 200, askPolicyJSON(out), err)
	}
}

func writeAskPolicyResult(w http.ResponseWriter, r *http.Request, status int, out map[string]any, err error) {
	switch {
	case err == nil:
		writeJSON(w, status, out)
	case writeStoreContentionError(w, r, err), writePrimitiveQuotaViolationError(w, err):
		return
	case errors.Is(err, auth.ErrHumanRequired), errors.Is(err, auth.ErrAgentNotFound):
		writeError(w, 403, "human_required", "a human must make this policy decision directly")
	case errors.Is(err, primitives.ErrNotFound):
		writeError(w, 404, "not_found", "the policy version or evidence is unavailable")
	case errors.Is(err, primitives.ErrInvalidWorkRequest):
		writeError(w, 400, "invalid_request", err.Error())
	case errors.Is(err, primitives.ErrMutationReplayConflict):
		writeError(w, 409, "idempotency_conflict", "request key conflicts with an existing receipt")
	case errors.Is(err, primitives.ErrConflict):
		writeError(w, 409, "conflict", "the active policy version or proposal status changed")
	case errors.Is(err, primitives.ErrAskPolicyLimit):
		writeError(w, 409, "quota_exceeded", err.Error())
	default:
		writeReadInternalError(w, r, err, "cannot read or update ask policy")
	}
}

func askPolicyJSON(p primitives.AskPolicyVersion) map[string]any {
	raw, _ := json.Marshal(p)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func handleAskLint(w http.ResponseWriter, r *http.Request, opts handlerOptions, rulingID string) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is supported")
		return
	}
	actor, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	var input map[string]any
	if !decodeJSONBody(w, r, &input) {
		return
	}
	event := input
	if nested, ok := input["event"].(map[string]any); ok {
		event = nested
	}
	store, ok := opts.primitiveStore.(interface {
		DryRunAsk(context.Context, auth.Principal, map[string]any, string, time.Time) (map[string]any, error)
	})
	if !ok {
		writeError(w, 503, "primitives_unavailable", "ask lint store is not configured")
		return
	}
	out, err := store.DryRunAsk(withAskRequester(r).Context(), *actor, event, rulingID, time.Now())
	writeAskPolicyResult(w, r, 200, out, err)
}
