package server

import (
	"errors"
	"net/http"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
)

func handleAskGrant(w http.ResponseWriter, r *http.Request, opts handlerOptions, ref, verb string) {
	actor, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	store, ok := opts.primitiveStore.(*primitives.Store)
	if !ok {
		writeError(w, 503, "primitives_unavailable", "ask store is not configured")
		return
	}
	var out map[string]any
	var err error
	if verb == "triage" {
		var payload primitives.AskTriage
		if !decodeJSONBody(w, r, &payload) {
			return
		}
		out, err = store.TriageAsk(r.Context(), *actor, ref, payload)
	} else {
		var payload struct {
			Under  string `json:"under"`
			Answer string `json:"answer"`
		}
		if !decodeJSONBody(w, r, &payload) {
			return
		}
		out, err = store.ResolveAskUnderRuling(r.Context(), *actor, ref, payload.Under, payload.Answer)
	}
	if writeEventAppendContentionError(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, auth.ErrAuthAdminRequired), errors.Is(err, auth.ErrAgentNotFound):
		writeError(w, 403, "grant_required", "the agent needs a live permission for this action")
	case errors.Is(err, auth.ErrInvalidRequest):
		writeError(w, 400, "invalid_request", "the ask must have one live human addressee")
	case errors.Is(err, primitives.ErrNotFound):
		writeError(w, 404, "not_found", "open ask or active ruling not found")
	case errors.Is(err, primitives.ErrInvalidWorkRequest):
		writeError(w, 400, "invalid_request", err.Error())
	case errors.Is(err, primitives.ErrHumanAttentionAlreadyResponded):
		writeError(w, 409, "conflict", "ask is no longer open")
	case err != nil:
		writeInternalError(w, r, err, "could not update ask")
	default:
		notifyProjectionMaintainer(opts)
		writeJSON(w, 200, out)
	}
}
