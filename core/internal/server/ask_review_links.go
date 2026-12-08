package server

import (
	"errors"
	"net/http"

	"agent-nexus-core/internal/primitives"
	"agent-nexus-reviewlinks"
)

func withAskRequester(r *http.Request) *http.Request {
	if p, ok := cachedAuthenticatedPrincipal(r); ok && isHumanPrincipal(p) {
		return r.WithContext(primitives.WithHumanAskRequester(r.Context()))
	}
	return r
}

func writeAskReviewLinkError(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, primitives.ErrReviewLinkRequired) {
		return false
	}
	writeError(w, http.StatusUnprocessableEntity, reviewlinks.RequiredCode, err.Error())
	return true
}

func writeAskLintError(w http.ResponseWriter, err error) bool {
	var lint *primitives.AskLintError
	if !errors.As(err, &lint) {
		return false
	}
	code, message := lint.Result.BlockingMessage()
	out := errorPayload(code, message)
	out["ask_lint"] = lint.Result
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": out})
	return true
}
