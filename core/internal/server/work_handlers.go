package server

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"agent-nexus-core/internal/primitives"

	"github.com/google/uuid"
)

// WorkStore is an optional capability of the canonical primitive store; keeping
// it separate avoids widening legacy test doubles and independently hosted stores.
type WorkStore interface {
	CreateWork(context.Context, string, string, map[string]any) (map[string]any, error)
	GetWork(context.Context, string) (map[string]any, error)
	ListWork(context.Context, primitives.WorkListFilter) (primitives.WorkPage, error)
	PatchWork(context.Context, string, string, int64, map[string]any) (map[string]any, error)
	SubmitWorkObservation(context.Context, string, string, map[string]any) (map[string]any, error)
	ListWorkObservations(context.Context, string, int, string) ([]map[string]any, string, error)
	RequestWorkRefresh(context.Context, string, string) (map[string]any, error)
}

func workRouteAccess(r *http.Request) routeAccessRequirement {
	path := strings.TrimPrefix(r.URL.Path, "/work")
	valid := false
	switch {
	case path == "":
		valid = r.Method == http.MethodGet || r.Method == http.MethodPost
	case path == "/capabilities" || path == "/ungrouped" || path == "/tree" || path == "/resolve" || path == "/where":
		valid = r.Method == http.MethodGet
	default:
		parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
		if len(parts) == 1 && parts[0] != "" {
			valid = r.Method == http.MethodGet || r.Method == http.MethodPatch
		}
		if len(parts) == 2 && parts[0] != "" && (parts[1] == "observations" || parts[1] == "refresh" || parts[1] == "participants" || parts[1] == "fold" || parts[1] == "unfold" || parts[1] == "move") {
			valid = r.Method == http.MethodGet || r.Method == http.MethodPost
		}
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 2 && parts[0] != "" {
		if parts[1] == "briefing" {
			valid = r.Method == http.MethodGet
		}
		if parts[1] == "checkpoint" {
			valid = r.Method == http.MethodPut
		}
	}
	if strings.HasSuffix(path, "/participants") {
		return routeAccessRequirement{bucket: routeAccessAuthenticatedPrincipal, supported: valid}
	}
	return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, supported: valid}
}
func workStoreError(w http.ResponseWriter, r *http.Request, err error) {
	if writeMutationOutcomeUnknownError(w, r, err) {
		return
	}
	if writePrimitiveQuotaViolationError(w, err) {
		return
	}
	var grouping *primitives.InitiativeGroupingError
	if errors.As(err, &grouping) {
		payload := errorPayload("invalid_request", grouping.Error())
		payload["details"] = map[string]any{"initiative_ref": grouping.Ref}
		payload["next_actions"] = []map[string]any{{"command_id": "work.move", "argv": []string{"anx", "work", "move", grouping.Ref, "--unsorted", "--reason", "Consolidate initiative scope"}, "mutates": true, "side_effect_class": "remote_coordination_write"}}
		writeJSON(w, 400, map[string]any{"error": payload})
		return
	}

	switch {
	case writeStoreContentionError(w, r, err):
		// Pre-write contention and outcome-unknown classify above; the
		// remaining typed rejections fall through unchanged.
	case errors.Is(err, primitives.ErrNotFound):
		writeError(w, 404, "not_found", "work not found")
	case errors.Is(err, primitives.ErrCardHandleConflict):
		writeError(w, 409, "conflict", "card handle is already reserved; choose another handle")
	case errors.Is(err, primitives.ErrConflict):
		writeError(w, 409, "conflict", "work changed or idempotency key conflicts; reload before retry")
	case errors.Is(err, primitives.ErrInvalidWorkRequest), errors.Is(err, primitives.ErrInvalidBoardRequest), errors.Is(err, primitives.ErrInvalidCursor), errors.Is(err, primitives.ErrInvalidResourceRef):
		writeError(w, 400, "invalid_request", err.Error())
	default:
		logUnmappedWorkError(w, r, err)
		writeError(w, 500, "internal_error", "work operation failed")
	}
}

// Raw store errors can contain submitted values, URLs or credentials. Log
// diagnostic identity and database codes, never arbitrary error text or request
// bodies/headers/paths. The generated ID connects the response to the log entry.
func logUnmappedWorkError(w http.ResponseWriter, r *http.Request, err error) {
	// This line is the one diagnostic for the failure. Error text stays out
	// because it can contain submitted values; writeError must not add another.
	noteServerFaultLogged(w)
	if requestCanceledByClient(r, err) {
		emitClientCanceled(w, r, "work operation")
		return
	}
	requestID := uuid.NewString()
	w.Header().Set("X-Request-ID", requestID)
	types := []string{}
	for cause, depth := err, 0; cause != nil && depth < 10; cause, depth = errors.Unwrap(cause), depth+1 {
		types = append(types, fmt.Sprintf("%T", cause))
	}
	code := 0
	var coded interface{ Code() int }
	if errors.As(err, &coded) {
		code = coded.Code()
	}
	diagnostic := "unmapped_store_error"
	switch {
	case errors.Is(err, primitives.ErrHandleAllocation):
		diagnostic = "handle_allocation_exhausted"
	case errors.Is(err, context.Canceled):
		diagnostic = "request_canceled"
	case errors.Is(err, context.DeadlineExceeded):
		diagnostic = "deadline_exceeded"
	}
	fingerprint := sha256.Sum256([]byte(err.Error()))
	log.Printf("anx-core: work operation failed request_id=%s method=%s diagnostic=%s error_types=%s store_code=%d error_fingerprint=%x", requestID, r.Method, diagnostic, strings.Join(types, ","), code, fingerprint[:16])
}
func publicWork(w map[string]any) map[string]any {
	out := publicCardView(w)
	out["decision_revision"] = primitives.WorkDecisionRevision(w)
	delete(out, "id")
	delete(out, "thread_id")
	for _, key := range []string{"top_level", "cadence", "goal", "measure", "source", "project_ref", "owner", "phase", "priority", "next_actor", "next_action", "blockers", "wake_condition", "start_at", "due_at", "relations", "executions", "workspace_move", "version", "freshness", "latest_observation", "possibly_moot", "checkpoint"} {
		if value, ok := w[key]; ok {
			out[key] = value
		}
	}
	if refresh, ok := w["refresh"].(map[string]any); ok {
		out["refresh"] = publicWorkRefresh(refresh)
	}
	return out
}

func workLimit(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return 50, true
	}
	n, e := strconv.Atoi(raw)
	if e != nil || n < 1 || n > 200 {
		writeError(w, 400, "invalid_request", "limit must be 1..200")
		return 0, false
	}
	return n, true
}
func handleWork(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	if r.Method == http.MethodPatch && len(strings.Split(strings.TrimPrefix(r.URL.Path, "/work/"), "/")) == 1 {
		var finish func()
		w, r, finish = timeResourceRequest(w, r, "resource write request")
		defer finish()
	}
	viewer, human := workRequestViewer(r)
	r = r.WithContext(primitives.WithWorkHierarchyViewer(r.Context(), viewer, human))
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/work/"), "/")
	if len(parts) >= 2 && parts[1] == "participants" {
		// The participant handler rejects extra/trailing subpaths explicitly.
		handleWorkParticipants(w, r, opts, parts[0])
		return
	}
	store, ok := opts.primitiveStore.(WorkStore)
	if !ok {
		writeError(w, 503, "work_unavailable", "work store is not configured")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/work")
	if handleWorkGrouping(w, r, opts, path) {
		return
	}
	if path == "/capabilities" {
		_, checkpoints := store.(WorkCheckpointStore)
		writeJSON(w, 200, map[string]any{"capabilities": map[string]any{"version": "1", "canonical_entity": "card", "projects": "topics", "observations": true, "briefing": true, "checkpoint": checkpoints, "remote_reports": "attributed_claims", "external_status_write": false, "refresh": "durable_queue", "refresh_executor_configured": opts.observationRuntime != nil, "phases": []string{"backlog", "ready", "in_progress", "blocked", "review", "done", "cancelled", "unknown"}}})
		return
	}
	if path == "" && r.Method == http.MethodGet {
		q := r.URL.Query()
		limit, ok := workLimit(w, r)
		if !ok {
			return
		}
		cursor := q.Get("cursor")
		collected := make([]map[string]any, 0, limit)
		nextCursor := ""
		archivedRefs := []string{}
		for pass := 0; pass < 20; pass++ {
			remaining := limit - len(collected)
			page, err := store.ListWork(r.Context(), primitives.WorkListFilter{ProjectRef: q.Get("project_ref"), Source: q.Get("source"), Owner: q.Get("owner"), Phase: q.Get("phase"), Freshness: q.Get("freshness"), Query: q.Get("q"), Limit: remaining, Cursor: cursor, Visible: planVisibility(r, opts)})
			if err != nil {
				workStoreError(w, r, err)
				return
			}
			filtered, ok := filterPlanCards(w, r, opts, page.Work)
			if !ok {
				return
			}
			collected = append(collected, filtered...)
			archivedRefs = append(archivedRefs, page.ArchivedRefs...)
			nextCursor = page.NextCursor
			if len(collected) >= limit || nextCursor == "" || page.LifecyclePage {
				break
			}
			cursor = nextCursor
		}
		if !enrichPlans(w, r, opts, collected) {
			return
		}
		items := make([]map[string]any, 0, len(collected))
		for _, item := range collected {
			items = append(items, publicWork(item))
		}

		writeJSON(w, 200, map[string]any{"work": items, "next_cursor": nextCursor, "archived_refs": archivedRefs})
		return
	}
	var raw map[string]any
	actor := ""
	if r.Method != http.MethodGet {
		if !decodeJSONBody(w, r, &raw) {
			return
		}
		actor, ok = resolveWriteActorID(w, r, opts, anyString(raw["actor_id"]))
		if !ok {
			return
		}
	}
	if path == "" {
		boardID := ""
		if workCreateSpecifiesBoard(raw) {
			var ok bool
			boardID, ok = resolveBoardIDForGlobalCardCreate(w, r, raw, opts)
			if !ok {
				return
			}
		}
		redirected, promoteReason := redirectAgentInitiativeCreate(r, raw)
		status, response, err := executeAtomicMutation(r.Context(), opts.primitiveStore, "work.create", actor, anyString(raw["request_key"]), raw, 201, func(ctx context.Context) (map[string]any, error) {
			item, err := store.CreateWork(ctx, actor, boardID, raw)
			if err != nil {
				return nil, err
			}
			if promoteReason != "" {
				mover, ok := store.(interface {
					MoveWork(context.Context, string, string, primitives.MoveWorkInput) (map[string]any, error)
				})
				if !ok {
					return nil, primitives.ErrNotFound
				}
				moved, err := mover.MoveWork(ctx, actor, anyString(item["id"]), primitives.MoveWorkInput{Root: true, Reason: promoteReason})
				// Already top level (recurring work) is the requested outcome.
				if err != nil && !errors.Is(err, primitives.ErrConflict) {
					return nil, err
				}
				if work, ok := moved["work"].(map[string]any); ok {
					item = work
				}
			}
			out := groupingWorkResponse(item)
			if redirected {
				out["redirected"] = "unsorted"
			}
			return out, nil
		})
		if err != nil {
			workStoreError(w, r, err)
			return
		}
		writeJSON(w, status, response)
		return
	}
	parts = strings.Split(strings.TrimPrefix(path, "/"), "/")
	id, ok := resolveHTTPResourceID(w, r, opts, "card", parts[0], "card")
	if !ok {
		return
	}
	card, err := opts.primitiveStore.GetBoardCard(r.Context(), "", id)
	if err != nil {
		workStoreError(w, r, err)
		return
	}
	if !requirePlanCardAccess(w, r, opts, card) {
		return
	}
	if len(parts) == 1 {
		if r.Method == http.MethodGet {
			item, err := store.GetWork(r.Context(), id)
			if err != nil {
				workStoreError(w, r, err)
				return
			}
			if !enrichPlans(w, r, opts, []map[string]any{item}) {
				return
			}
			if tree, ok := opts.primitiveStore.(workGroupingStore); ok {
				withWorkPath(r.Context(), tree, item)
			}
			writeJSON(w, 200, map[string]any{"work": publicWork(item)})
			return
		}
		version, ok := raw["if_version"].(float64)
		if !ok || version < 0 || version != float64(int64(version)) {
			writeError(w, 400, "invalid_request", "if_version must be a nonnegative integer")
			return
		}
		patch, ok := raw["patch"].(map[string]any)
		if !ok {
			writeError(w, 400, "invalid_request", "patch is required")
			return
		}
		item, err := store.PatchWork(r.Context(), actor, id, int64(version), patch)
		if err != nil {
			workStoreError(w, r, err)
			return
		}
		writeJSON(w, 200, map[string]any{"work": publicWork(item)})
		return
	}
	switch parts[1] {
	case "briefing", "checkpoint":
		handleWorkContext(w, r, store, id, actor, parts[1], raw)
	case "observations":
		if r.Method == http.MethodGet {
			limit, ok := workLimit(w, r)
			if !ok {
				return
			}
			observations, next, err := store.ListWorkObservations(r.Context(), id, limit, r.URL.Query().Get("cursor"))
			if err != nil {
				workStoreError(w, r, err)
				return
			}
			writeJSON(w, 200, map[string]any{"observations": observations, "next_cursor": next})
			return
		}
		observation, ok := raw["observation"].(map[string]any)
		if !ok {
			writeError(w, 400, "invalid_request", "observation is required")
			return
		}
		result, err := store.SubmitWorkObservation(r.Context(), actor, id, observation)
		if err != nil {
			workStoreError(w, r, err)
			return
		}
		if item, ok := result["work"].(map[string]any); ok {
			result["work"] = publicWork(item)
		}
		writeJSON(w, 200, result)
	case "refresh":
		if r.Method == http.MethodGet {
			item, err := store.GetWork(r.Context(), id)
			if err != nil {
				workStoreError(w, r, err)
				return
			}
			writeJSON(w, 200, map[string]any{"refresh": publicWorkRefresh(item["refresh"].(map[string]any))})
			return
		}
		refresh, err := store.RequestWorkRefresh(r.Context(), actor, id)
		if err != nil {
			workStoreError(w, r, err)
			return
		}
		writeJSON(w, 202, map[string]any{"refresh": publicWorkRefresh(refresh)})
	default:
		writeError(w, 404, "not_found", "endpoint not found")
	}
}

func publicWorkRefresh(refresh map[string]any) map[string]any {
	out := copyStringAnyMap(refresh)
	delete(out, "lease_token")
	delete(out, "lease_owner")
	return out
}
