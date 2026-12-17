package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
)

type retireAsksBySubjectKeyRequest struct {
	SubjectKey string   `json:"subject_key"`
	Reason     string   `json:"reason"`
	Evidence   []string `json:"evidence"`
	RequestKey string   `json:"request_key"`
}

// handleRetireAsksBySubjectKey closes every open ask about one subject_key
// as withdrawn_as_stale, with the same reason, evidence and audit as
// POST /asks/{ask_id}/retire. An external system that settled the thing
// being decided (a merged pull request, a closed issue) closes its asks in
// one call without knowing their ids. Nothing open is a success with an
// empty list, so a retry or a second adapter is idempotent.
func handleRetireAsksBySubjectKey(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	store, ok := opts.primitiveStore.(*primitives.Store)
	if !ok {
		writeError(w, 503, "primitives_unavailable", "asks unavailable")
		return
	}
	principal, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	var req retireAsksBySubjectKeyRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	key, valid := primitives.NormalizeAskSubjectKey(req.SubjectKey)
	if !valid || key == "" {
		writeError(w, 400, "invalid_request", "subject_key must be namespace:value without spaces, such as github:pr:owner/repo#119")
		return
	}
	requestKey := strings.TrimSpace(req.RequestKey)
	if requestKey == "" || len(requestKey) > 128 || requestKey != req.RequestKey {
		writeError(w, 400, "invalid_request", "request_key is required: at most 128 characters without surrounding whitespace")
		return
	}
	if strings.TrimSpace(req.Reason) == "" || len(req.Evidence) == 0 {
		// Validated before the read so an empty result never hides a bad request.
		writeError(w, 400, "invalid_request", "retire requires reason and at least one evidence ref")
		return
	}
	ids, err := store.OpenAsksBySubjectKey(r.Context(), key)
	if err != nil {
		if errors.Is(err, primitives.ErrInvalidWorkRequest) {
			writeError(w, 400, "invalid_request", err.Error())
			return
		}
		writeReadInternalError(w, r, err, "cannot read asks")
		return
	}
	retired, skipped := []map[string]any{}, []map[string]any{}
	body := map[string]any{"subject_key": key, "reason": req.Reason, "evidence": req.Evidence}
	for _, id := range ids {
		ref := "event:" + id
		hash, err := hashJSONPayload(map[string]any{"ask_ref": ref, "body": body})
		if err != nil {
			writeReadInternalError(w, r, err, "cannot retire ask")
			return
		}
		result, err := store.RetireAsk(r.Context(), *principal, ref, subjectKeyRetireKey(requestKey, id), hash, req.Reason, req.Evidence, false, "")
		switch {
		case err == nil:
			retired = append(retired, result)
		case errors.Is(err, primitives.ErrHumanAttentionAlreadyResponded), errors.Is(err, primitives.ErrNotFound):
			// Closed between the read and the write: nothing left to retire.
			skipped = append(skipped, map[string]any{"ask_id": ref, "reason": "no_longer_open"})
		case errors.Is(err, primitives.ErrForbidden):
			skipped = append(skipped, map[string]any{"ask_id": ref, "reason": "not_retirable"})
		case errors.Is(err, auth.ErrAuthAdminRequired):
			writeError(w, 403, "forbidden", "only a workspace member may retire an ask")
			return
		case errors.Is(err, primitives.ErrInvalidWorkRequest), errors.Is(err, primitives.ErrInvalidBoardRequest):
			writeError(w, 400, "invalid_request", err.Error())
			return
		case errors.Is(err, primitives.ErrConflict):
			writeError(w, 409, "conflict", "request_key was reused for a different retirement; use a fresh key")
			return
		default:
			if !writePrimitiveQuotaViolationError(w, err) {
				writeReadInternalError(w, r, err, "cannot retire ask")
			}
			return
		}
	}
	if len(retired) > 0 {
		notifyProjectionMaintainer(opts)
	}
	writeJSON(w, 200, map[string]any{"subject_key": key, "retired": retired, "skipped": skipped, "retired_count": len(retired)})
}

// subjectKeyRetireKey derives each ask's retirement replay key from the
// caller's one request key, so a retry replays every retirement it made.
func subjectKeyRetireKey(requestKey, askID string) string {
	sum := sha256.Sum256([]byte(requestKey + "\x00" + askID))
	return "subject-key:" + hex.EncodeToString(sum[:24])
}
