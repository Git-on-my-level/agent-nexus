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
