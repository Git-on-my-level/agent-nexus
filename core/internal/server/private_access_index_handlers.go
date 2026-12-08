package server

import (
	"errors"
	"net/http"

	"agent-nexus-core/internal/auth"
)

func handlePrivateAccessIndex(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET is supported")
		return
	}
	actor, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	status, err := opts.authStore.PrivateAccessIndexStatus(r.Context(), *actor)
	switch {
	case errors.Is(err, auth.ErrHumanRequired):
		writeError(w, http.StatusForbidden, "human_required", "a human session with access.admin is required")
	case err != nil:
		writeInternalError(w, r, err, "failed to read private access index status")
	default:
		writeJSON(w, http.StatusOK, map[string]any{
			"mode": status.Mode, "ready": status.Ready, "pending_generation": status.PendingGeneration,
			"scan": status.Scan, "compare": status.Compare,
		})
	}
}
