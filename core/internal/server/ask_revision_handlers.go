package server

import (
	"errors"
	"net/http"
	"strings"

	"agent-nexus-core/internal/askpresentation"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
)

func handleAskPresentation(w http.ResponseWriter, r *http.Request, opts handlerOptions, ref string, revise bool) {
	store, ok := opts.primitiveStore.(*primitives.Store)
	if !ok {
		writeError(w, 503, "primitives_unavailable", "ask presentations unavailable")
		return
	}
	principal, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	if !revise {
		result, err := store.GetAskPresentation(r.Context(), ref)
		if err != nil {
			askRevisionError(w, r, err)
			return
		}
		writeJSON(w, 200, result)
		return
	}
	var body map[string]any
	if !decodeJSONBody(w, r, &body) {
		return
	}
	for k := range body {
		if k != "if_revision" && k != "request_key" && k != "presentation" && k != "undo" {
			writeError(w, 400, "invalid_request", "immutable or unknown request field: "+k)
			return
		}
	}
	rev, ok := body["if_revision"].(float64)
	if !ok || rev < 0 || rev > 2147483646 || rev != float64(int(rev)) {
		writeError(w, 400, "invalid_request", "if_revision must be a non-negative presentation revision")
		return
	}
	key, ok := body["request_key"].(string)
	if !ok || key == "" || len(key) > 128 || strings.TrimSpace(key) != key {
		writeError(w, 400, "invalid_request", "request_key must contain 1 to 128 characters without surrounding whitespace")
		return
	}
	undo := false
	if v, present := body["undo"]; present {
		undo, ok = v.(bool)
		if !ok {
			writeError(w, 400, "invalid_request", "undo must be a boolean")
			return
		}
	}
	patch, patchOK := body["presentation"].(map[string]any)
	if _, present := body["presentation"]; present && (!patchOK || undo) {
		writeError(w, 400, "invalid_request", "presentation must be an object and cannot accompany undo")
		return
	}
	hash, err := hashJSONPayload(map[string]any{"ask_ref": ref, "body": body})
	if err != nil {
		askRevisionError(w, r, err)
		return
	}
	result, err := store.ReviseAskPresentation(r.Context(), *principal, ref, int(rev), key, hash, patch, undo)
	if err != nil {
		askRevisionError(w, r, err)
		return
	}
	writeJSON(w, 200, result)
}
func askRevisionError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, primitives.ErrNotFound), errors.Is(err, primitives.ErrForbidden):
		writeError(w, 404, "not_found", "ask not found")
	case errors.Is(err, auth.ErrAuthAdminRequired):
		writeError(w, 403, "forbidden", "only the requester, a human member or an agent with asks.triage or access.admin may revise an ask")
	case errors.Is(err, primitives.ErrInvalidWorkRequest):
		writeError(w, 400, "invalid_request", err.Error())
	case errors.Is(err, primitives.ErrConflict), errors.Is(err, primitives.ErrHumanAttentionAlreadyResponded):
		writeError(w, 409, "conflict", "ask is closed, presentation changed, or request_key was reused; refresh before revising")
	default:
		if !writePrimitiveQuotaViolationError(w, err) {
			writeReadInternalError(w, r, err, "cannot revise ask presentation")
		}
	}
}

// Apply only to admitted inbox rows, in one bounded batch. The immutable source
// event, option set and routing metadata remain untouched.
func enrichAskPresentations(r *http.Request, opts handlerOptions, items []map[string]any, requests ...map[string]map[string]any) error {
	store, canonical := opts.primitiveStore.(*primitives.Store)
	asks := []map[string]any{}
	targets := map[string][]map[string]any{}
	var add func(map[string]any)
	add = func(item map[string]any) {
		if item == nil {
			return
		}
		ref := anyString(item["request_event_ref"])
		if ref != "" {
			askpresentation.ProjectReviewLinks(item)
		}
		id := strings.TrimPrefix(ref, "event:")
		// Completed responses carry public handles. Reuse their already-loaded
		// canonical requests instead of performing per-row alias lookups.
		if len(requests) > 0 {
			if request := requests[0][ref]; request != nil {
				id = anyString(request["id"])
			}
		}
		if id != "" {
			asks = append(asks, map[string]any{"id": id, "payload": item})
			targets[id] = append(targets[id], item)
		}
		if batch, ok := item["batch"].(map[string]any); ok {
			batch = cloneWorkspaceMap(batch)
			item["batch"] = batch
			if context, ok := batch["context"].(map[string]any); ok {
				context = cloneWorkspaceMap(context)
				askpresentation.ProjectReviewLinks(context)
				batch["context"] = context
			}
			switch members := batch["asks"].(type) {
			case []map[string]any:
				for _, member := range members {
					add(member)
				}
			case []any:
				for _, member := range members {
					if m, ok := member.(map[string]any); ok {
						add(m)
					}
				}
			}
		}
	}
	for _, item := range items {
		add(item)
	}
	if !canonical {
		return nil
	}
	states, err := store.AskPresentationStates(r.Context(), asks)
	if err != nil {
		return err
	}
	// The original event supplies immutable option definitions and refs, including for
	// legacy materialized items. Reuse the completed page's existing event lookup.
	sources := map[string]map[string]any{}
	var missing []string
	for id, items := range targets {
		if len(requests) > 0 {
			sources[id] = requests[0][anyString(items[0]["request_event_ref"])]
		} else if items[0]["options"] == nil || states[id]["presentation_rewrite"] != nil || items[0]["kind"] == "review" {
			missing = append(missing, "event:"+id)
		}
	}
	for start := 0; start < len(missing); start += 200 {
		page, err := store.GetEventsByRefs(r.Context(), missing[start:min(start+200, len(missing))])
		if err != nil {
			return err
		}
		for _, event := range page {
			sources[anyString(event["id"])] = event
		}
	}
	var reviews []string
	for id, event := range sources {
		p, _ := event["payload"].(map[string]any)
		if p["kind"] == "review" {
			reviews = append(reviews, id)
		}
	}
	access, err := store.AccessRequestsForEvents(r.Context(), reviews)
	if err != nil {
		return err
	}
	for id, state := range states {
		for _, item := range targets[id] {
			primitives.ApplyAskPresentationState(item, state)
			if event := sources[id]; event != nil {
				p, _ := event["payload"].(map[string]any)
				p = cloneWorkspaceMap(p)
				primitives.ApplyAskPresentationState(p, state)
				req, isAccess := access["event:"+id]
				askpresentation.ProjectAskPresentation(item, p, event["refs"], askpresentation.IsWatcher(anyString(event["actor_id"]), p), isAccess)
				if isAccess {
					item["decide_by"] = req.ExpiresAt
				}
			}
		}
	}
	return nil
}
