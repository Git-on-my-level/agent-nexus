package server

import (
	"context"
	"errors"
	"fmt"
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
	WithdrawOperatingRulingsAudited(context.Context, string, bool, []string, string, string, time.Time) ([]primitives.OperatingRuling, error)
	GetEvent(context.Context, string) (map[string]any, error)
	HumanAttentionAnswer(context.Context, string) (string, string, bool, error)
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
// ask: see answeredRulingDecision for the exact rules. Core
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
		RequestKey     string `json:"idempotency_key"`
		DecisionRef    string `json:"decision_ref"`
		Mode           string `json:"mode"`
		ExpectedDigest string `json:"expected_content_digest"`
		ExpectedStatus string `json:"expected_status"`
	}
	if !decodeJSONBody(w, r, &body) || !requireRulingRequestKey(w, body.RequestKey) {
		return
	}
	if !primitives.ValidOperatingRulingID(id) {
		writeError(w, http.StatusBadRequest, "invalid_request", "confirmation requires a ruling date ID")
		return
	}
	if len(body.ExpectedDigest) > 64 || (body.ExpectedStatus != "" && body.ExpectedStatus != "proposed" && body.ExpectedStatus != "active") {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid ruling confirmation precondition")
		return
	}
	human := isHumanPrincipal(principal)
	if !human && strings.TrimSpace(body.DecisionRef) == "" {
		writeError(w, http.StatusForbidden, "human_required", "a human confirms in Decide; an agent cites with decision_ref an ask a human answered with Confirm")
		return
	}
	// Keep the pre-decision request shape for human confirmations so their
	// earlier receipts still replay. The ask is checked inside the mutation,
	// after a replay would have returned the saved receipt.
	ref := strings.TrimSpace(body.DecisionRef)
	request := map[string]string{"ruling_id": id}
	if ref != "" {
		request["decision_ref"] = ref
	}
	if body.Mode != "" {
		request["mode"] = body.Mode
	}
	if body.ExpectedDigest != "" {
		request["expected_content_digest"] = body.ExpectedDigest
	}
	if body.ExpectedStatus != "" {
		request["expected_status"] = body.ExpectedStatus
	}
	status, payload, err := executeAtomicMutation(r.Context(), opts.primitiveStore, "rulings.confirm", principal.ActorID, body.RequestKey, request, http.StatusOK, func(ctx context.Context) (map[string]any, error) {
		var decision primitives.OperatingRulingDecision
		if ref != "" {
			var problem string
			decision, problem = answeredRulingDecision(ctx, opts, store, id, ref)
			if problem != "" {
				return nil, fmt.Errorf("%w: %s", primitives.ErrInvalidWorkRequest, problem)
			}
		}
		decision.Mode, decision.Principal = body.Mode, *principal
		decision.ExpectedDigest, decision.ExpectedStatus = body.ExpectedDigest, body.ExpectedStatus
		ruling, err := store.ConfirmOperatingRuling(ctx, principal.ActorID, id, decision, time.Now())
		if err != nil {
			return nil, err
		}
		return map[string]any{"ruling": ruling.JSON()}, nil
	})
	writeOperatingRulingResult(w, r, status, payload, err)
}

// answeredRulingDecision verifies the human decision an agent cites: a plain,
// never-revised ask the caller can read whose title or details list this
// ruling's content digest, answered by a human principal with exactly
// "Confirm all" or "Confirm <id>". Review asks never confirm a ruling. The
// store checks the digest against the ruling's current content.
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
	responseID, responder, revised, err := store.HumanAttentionAnswer(ctx, askID)
	if err != nil || responseID == "" {
		return primitives.OperatingRulingDecision{}, "the ask has no answer yet"
	}
	if revised {
		return primitives.OperatingRulingDecision{}, "a revised ask cannot confirm a ruling; ask again"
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
	if outcome != "answered" || (!strings.EqualFold(reply, "Confirm all") && !strings.EqualFold(reply, "Confirm "+id)) {
		return primitives.OperatingRulingDecision{}, `the human's answer must be exactly "Confirm all" or "Confirm ` + id + `"`
	}
	shown := anyString(askPayload["title"]) + "\n" + anyString(askPayload["details"])
	return primitives.OperatingRulingDecision{Ref: "event:" + askID, HumanActor: responder, DecidedFor: firstNonEmptyBriefString(answerer.Username, responder), Shown: shown}, ""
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
		RulingIDs    []string `json:"ruling_ids"`
		RequestKey   string   `json:"idempotency_key"`
		SupersededBy string   `json:"superseded_by"`
		Reason       string   `json:"reason"`
	}
	if !decodeJSONBody(w, r, &body) || !requireRulingRequestKey(w, body.RequestKey) {
		return
	}
	human := isHumanPrincipal(principal)
	// Audit fields join the replay fingerprint only when present, so plain
	// withdrawals keep replaying their earlier receipts.
	var fingerprint any = body.RulingIDs
	if body.SupersededBy != "" || body.Reason != "" {
		fingerprint = map[string]any{"ruling_ids": body.RulingIDs, "superseded_by": body.SupersededBy, "reason": body.Reason}
	}
	status, payload, err := executeAtomicMutation(r.Context(), opts.primitiveStore, "rulings.withdraw", principal.ActorID, body.RequestKey, fingerprint, http.StatusOK, func(ctx context.Context) (map[string]any, error) {
		rulings, err := store.WithdrawOperatingRulingsAudited(ctx, principal.ActorID, human, body.RulingIDs, body.SupersededBy, body.Reason, time.Now())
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
	case errors.Is(err, auth.ErrHumanRequired):
		writeError(w, 403, "human_required", "a human must confirm this matcher directly")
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
	case errors.Is(err, primitives.ErrRulingChanged):
		writeError(w, http.StatusConflict, "ruling_changed", "proposal content changed")
	case errors.Is(err, primitives.ErrRulingAlreadyDecided):
		writeError(w, http.StatusConflict, "ruling_already_decided", "ruling is no longer in the expected state")
	case errors.Is(err, primitives.ErrRulingRelationChanged):
		writeError(w, http.StatusConflict, "ruling_relation_changed", "a ruling this proposal replaces is no longer eligible")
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
