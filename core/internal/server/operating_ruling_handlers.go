package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
)

type operatingRulingStore interface {
	OperatingRulingPage(context.Context, string) ([]primitives.OperatingRuling, string, string, error)
	OperatingRulingDecisions(context.Context, time.Time) ([]map[string]any, bool, error)
	ProposeOperatingRuling(context.Context, string, primitives.OperatingRulingProposal, time.Time) (primitives.OperatingRuling, error)
	ConfirmOperatingRuling(context.Context, string, string, primitives.OperatingRulingDecision, time.Time) (primitives.OperatingRuling, error)
	RevokeOperatingRuling(context.Context, string, string, time.Time) (primitives.OperatingRuling, error)
	WithdrawOperatingRulings(context.Context, string, bool, []string, time.Time) ([]primitives.OperatingRuling, error)
	GetEvent(context.Context, string) (map[string]any, error)
	HumanAttentionAnswer(context.Context, string) (string, string, error)
}

func operatingRulingStoreFrom(w http.ResponseWriter, opts handlerOptions) (operatingRulingStore, bool) {
	store, ok := opts.primitiveStore.(operatingRulingStore)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "primitives_unavailable", "standing rulings store is not configured")
	}
	return store, ok
}

func handleOperatingRulingPage(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	if _, ok := requireAuthenticatedPrincipal(w, r, opts); !ok {
		return
	}
	store, ok := operatingRulingStoreFrom(w, opts)
	if !ok {
		return
	}
	after := r.URL.Query().Get("after")
	rulings, revision, next, err := store.OperatingRulingPage(r.Context(), after)
	if errors.Is(err, primitives.ErrInvalidWorkRequest) {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err != nil {
		writeReadInternalError(w, r, err, "cannot read ruling projection")
		return
	}
	items := make([]map[string]any, 0, len(rulings))
	for _, ruling := range rulings {
		items = append(items, ruling.JSON())
	}
	body := map[string]any{"rulings": items, "source_revision": revision}
	if next != "" {
		body["next_cursor"] = next
	}
	writeJSON(w, http.StatusOK, body)
}

func handleProposeOperatingRuling(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	principal, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	store, ok := operatingRulingStoreFrom(w, opts)
	if !ok {
		return
	}
	var body primitives.OperatingRulingProposal
	if !decodeJSONBody(w, r, &body) || !requireRulingRequestKey(w, body.RequestKey) {
		return
	}
	status, payload, err := executeAtomicMutation(r.Context(), opts.primitiveStore, "rulings.propose", principal.ActorID, body.RequestKey, body, http.StatusCreated, func(ctx context.Context) (map[string]any, error) {
		ruling, err := store.ProposeOperatingRuling(ctx, principal.ActorID, body, time.Now())
		if err != nil {
			return nil, err
		}
		return map[string]any{"ruling": ruling.JSON()}, nil
	})
	var missing *primitives.RulingRelationsRequired
	if errors.As(err, &missing) {
		writeJSON(w, http.StatusOK, map[string]any{"redirected": "needs_relation", "missing_relations": missing.Missing})
		return
	}
	writeOperatingRulingResult(w, r, status, payload, err)
}

// handleConfirmOperatingRuling makes a proposal authoritative. A human
// confirms in Decide. Any member may instead confirm on a human's answered
// ask: decision_ref names a plain ask whose title or details, as the human
// saw them, name this ruling ID, and a human answered it with a reply that
// begins with "Confirm". Core
// verifies the answer, so the decision is the human's own. The ruling keeps
// the ask reference and who answered.
func handleConfirmOperatingRuling(w http.ResponseWriter, r *http.Request, opts handlerOptions, id string) {
	principal, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	store, ok := operatingRulingStoreFrom(w, opts)
	if !ok {
		return
	}
	var body struct {
		RequestKey  string `json:"idempotency_key"`
		DecisionRef string `json:"decision_ref"`
	}
	if !decodeJSONBody(w, r, &body) || !requireRulingRequestKey(w, body.RequestKey) {
		return
	}
	if !primitives.ValidOperatingRulingID(id) {
		writeError(w, http.StatusBadRequest, "invalid_request", "confirmation requires a ruling date ID")
		return
	}
	human := isHumanPrincipal(principal)
	if !human && strings.TrimSpace(body.DecisionRef) == "" {
		writeError(w, http.StatusForbidden, "human_required", "a human confirms in Decide; an agent cites with decision_ref an ask a human answered with Confirm")
		return
	}
	var decision primitives.OperatingRulingDecision
	if strings.TrimSpace(body.DecisionRef) != "" {
		var problem string
		decision, problem = answeredRulingDecision(r.Context(), opts, store, id, body.DecisionRef)
		if problem != "" {
			writeError(w, http.StatusBadRequest, "invalid_request", problem)
			return
		}
	}
	// Keep the pre-decision request shape for human confirmations so their
	// earlier receipts still replay.
	request := map[string]string{"ruling_id": id}
	if decision.Ref != "" {
		request["decision_ref"] = decision.Ref
	}
	status, payload, err := executeAtomicMutation(r.Context(), opts.primitiveStore, "rulings.confirm", principal.ActorID, body.RequestKey, request, http.StatusOK, func(ctx context.Context) (map[string]any, error) {
		ruling, err := store.ConfirmOperatingRuling(ctx, principal.ActorID, id, decision, time.Now())
		if err != nil {
			return nil, err
		}
		return map[string]any{"ruling": ruling.JSON()}, nil
	})
	writeOperatingRulingResult(w, r, status, payload, err)
}

// answeredRulingDecision verifies the human decision an agent cites: a plain
// ask the caller can read whose visible title or details name the ruling ID,
// answered by a human principal with a reply that begins with "Confirm" and
// either names that ID or confirms all ("Confirm all ...").
// Review asks (access requests, approvals) never confirm a ruling.
func answeredRulingDecision(ctx context.Context, opts handlerOptions, store operatingRulingStore, id, ref string) (primitives.OperatingRulingDecision, string) {
	ref = strings.TrimSpace(ref)
	askID, found := strings.CutPrefix(ref, "event:")
	if !found || strings.TrimSpace(askID) == "" || len(ref) > 256 {
		return primitives.OperatingRulingDecision{}, "decision_ref must be event:<ask-id> of an ask a human answered"
	}
	ask, err := store.GetEvent(ctx, askID)
	if err != nil || ask == nil || anyString(ask["type"]) != humanAttentionRequestedEventType || anyString(ask["trashed_at"]) != "" || anyString(ask["archived_at"]) != "" {
		return primitives.OperatingRulingDecision{}, "decision_ref does not name an ask you can read"
	}
	askPayload, _ := ask["payload"].(map[string]any)
	if kind := anyString(askPayload["kind"]); kind != "ask" {
		return primitives.OperatingRulingDecision{}, "decision_ref must be a plain ask, not a " + kind
	}
	// Use the presentation the human saw: a revised ask shows its revision.
	shown := askPayload
	if revised, ok := askPayload["presentation"].(map[string]any); ok && (anyString(revised["title"]) != "" || anyString(revised["details"]) != "") {
		shown = revised
	}
	if !strings.Contains(anyString(shown["title"])+"\n"+anyString(shown["details"]), id) {
		return primitives.OperatingRulingDecision{}, "the ask's title or details do not name " + id
	}
	responseID, responder, err := store.HumanAttentionAnswer(ctx, askID)
	if err != nil || responseID == "" {
		return primitives.OperatingRulingDecision{}, "the ask has no answer yet"
	}
	if opts.authStore == nil {
		return primitives.OperatingRulingDecision{}, "cannot verify who answered the ask"
	}
	answerer, err := opts.authStore.PrincipalForActor(ctx, responder)
	if err != nil || answerer.PrincipalKind != string(auth.PrincipalKindHuman) {
		return primitives.OperatingRulingDecision{}, "a human must answer the ask"
	}
	response, err := store.GetEvent(ctx, responseID)
	if err != nil || response == nil {
		return primitives.OperatingRulingDecision{}, "cannot read the answer to the ask"
	}
	payload, _ := response["payload"].(map[string]any)
	outcome, reply := anyString(payload["outcome"]), strings.TrimSpace(anyString(payload["response_text"]))
	// The answer must select this ruling: it names the ID, or it confirms
	// all of the rulings the ask names ("Confirm all ...").
	lower := strings.ToLower(reply)
	confirmed := outcome == "answered" && strings.HasPrefix(lower, "confirm") && (strings.Contains(reply, id) || strings.HasPrefix(lower, "confirm all"))
	if !confirmed {
		return primitives.OperatingRulingDecision{}, "the human's answer does not confirm the ruling"
	}
	return primitives.OperatingRulingDecision{Ref: "event:" + askID, DecidedFor: firstNonEmptyBriefString(answerer.Username, responder)}, ""
}

// handleWithdrawOperatingRulings removes unconfirmed proposals and releases
// their names. An agent withdraws its own; a human may withdraw any.
func handleWithdrawOperatingRulings(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	principal, ok := requireAuthenticatedPrincipal(w, r, opts)
	if !ok {
		return
	}
	store, ok := operatingRulingStoreFrom(w, opts)
	if !ok {
		return
	}
	var body struct {
		RulingIDs  []string `json:"ruling_ids"`
		RequestKey string   `json:"idempotency_key"`
	}
	if !decodeJSONBody(w, r, &body) || !requireRulingRequestKey(w, body.RequestKey) {
		return
	}
	human := isHumanPrincipal(principal)
	status, payload, err := executeAtomicMutation(r.Context(), opts.primitiveStore, "rulings.withdraw", principal.ActorID, body.RequestKey, body.RulingIDs, http.StatusOK, func(ctx context.Context) (map[string]any, error) {
		rulings, err := store.WithdrawOperatingRulings(ctx, principal.ActorID, human, body.RulingIDs, time.Now())
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(rulings))
		for _, ruling := range rulings {
			ids = append(ids, ruling.RulingID)
		}
		return map[string]any{"withdrawn": ids}, nil
	})
	switch {
	case errors.Is(err, primitives.ErrRulingNotYours):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, primitives.ErrRulingStillReferenced):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, primitives.ErrConflict) && !errors.Is(err, primitives.ErrMutationReplayConflict):
		// The store names only rows visible through the caller's scope.
		writeError(w, http.StatusConflict, "conflict", err.Error())
	default:
		writeOperatingRulingResult(w, r, status, payload, err)
	}
}

func requireRulingRequestKey(w http.ResponseWriter, key string) bool {
	if strings.TrimSpace(key) == "" || len(key) > 256 || strings.ContainsRune(key, 0) {
		writeError(w, http.StatusBadRequest, "invalid_request", "a valid idempotency_key is required")
		return false
	}
	return true
}

func writeOperatingRulingResult(w http.ResponseWriter, r *http.Request, status int, payload map[string]any, err error) {
	var missing *primitives.RulingRelationsRequired
	switch {
	case err == nil:
		writeJSON(w, status, payload)
	case writePrimitiveQuotaViolationError(w, err):
	case errors.Is(err, primitives.ErrRulingPeerNotVisible):
		writeError(w, http.StatusConflict, "needs_relation", primitives.ErrRulingPeerNotVisible.Error())
	case errors.As(err, &missing):
		writeError(w, http.StatusConflict, "needs_relation", missing.Error())
	case errors.Is(err, primitives.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "ruling or relation target not found")
	case errors.Is(err, primitives.ErrInvalidWorkRequest):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, primitives.ErrMutationReplayConflict):
		writeError(w, http.StatusConflict, "idempotency_conflict", "request key conflicts with an existing receipt")
	case errors.Is(err, primitives.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "the ruling, alias, relation state or request key conflicts")
	default:
		writeReadInternalError(w, r, err, "cannot update operating ruling")
	}
}

func appendOperatingRulingDecisions(ctx context.Context, store PrimitiveStore, brief map[string]any) error {
	rulings, ok := store.(operatingRulingStore)
	if !ok {
		return nil
	}
	pending, partial, err := rulings.OperatingRulingDecisions(ctx, time.Now().UTC())
	if err != nil {
		return err
	}
	items, _ := brief["decisions"].([]map[string]any)
	items = append(items, pending...)
	primitives.SortBriefDecisions(items)
	if len(items) > primitives.BriefSectionLimit {
		items = items[:primitives.BriefSectionLimit]
		partial = true
	}
	if truncated, _ := brief["truncated"].(map[string]bool); partial && truncated != nil {
		truncated["decisions"] = true
	}
	brief["decisions"] = items
	return nil
}
