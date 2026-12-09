package server

import (
	contractenums "agent-nexus-contracts-go-client/enums"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/router"
	"agent-nexus-core/internal/schema"
)

const inboxBodyMax = 20000

type inboxComposeRequest struct {
	Subject    string `json:"subject"`
	Body       string `json:"body"`
	ToActorID  string `json:"to_actor_id"`
	SubjectRef string `json:"subject_ref"`
	Priority   string `json:"priority"`
	DecideBy   string `json:"decide_by"`
	RequestKey string `json:"request_key"`
	// Fork only.
	CarryContext *bool `json:"carry_context,omitempty"`
}

type inboxReplyRequest struct {
	Body       string   `json:"body"`
	ToActorID  string   `json:"to_actor_id"`
	Mentions   []string `json:"mention_actor_ids"`
	NotifyMode string   `json:"notify_mode"`
	Resolve    bool     `json:"resolve"`
	RequestKey string   `json:"request_key"`
}

type inboxDecideRequest struct {
	InboxItemID   string `json:"inbox_item_id"`
	ProposalIndex *int   `json:"proposal_index"`
	ResponseText  string `json:"response_text"`
	Outcome       string `json:"outcome"`
	Note          string `json:"note"`
	ToActorID     string `json:"to_actor_id"`
	NotifyMode    string `json:"notify_mode"`
	RequestKey    string `json:"request_key"`
}

type inboxTransitionRequest struct {
	Reason     string  `json:"reason"`
	Note       string  `json:"note"`
	Until      *string `json:"until"`
	ToActorID  string  `json:"to_actor_id"`
	Unread     bool    `json:"unread"`
	RequestKey string  `json:"request_key"`
}

// inboxMutationFor binds the caller, replay scope and hash. The hash covers
// the operation, the path thread and the decoded body.
func inboxMutationFor(w http.ResponseWriter, r *http.Request, opts handlerOptions, op, threadID, key string, body any) (primitives.InboxMutation, bool) {
	actorID, ok := resolveWriteActorID(w, r, opts, "")
	if !ok {
		return primitives.InboxMutation{}, false
	}
	key = strings.TrimSpace(key)
	if len(key) > 128 {
		writeError(w, http.StatusBadRequest, "invalid_request", "request_key must be at most 128 characters")
		return primitives.InboxMutation{}, false
	}
	principal, _ := cachedAuthenticatedPrincipal(r)
	human := principal == nil || isHumanPrincipal(principal)
	display := strings.TrimPrefix(actorID, "actor:")
	if principal != nil && principal.Username != "" {
		display = principal.Username
	}
	raw, _ := json.Marshal(map[string]any{"op": op, "thread_id": threadID, "body": body})
	sum := sha256.Sum256(raw)
	workspaceID := strings.TrimSpace(opts.workspaceID)
	if workspaceID == "" {
		workspaceID = "ws_main"
	}
	return primitives.InboxMutation{
		ActorID: actorID, ActorDisplay: display, ActorIsHuman: human, RequestScope: "inbox.threads." + op,
		RequestKey: key, RequestHash: hex.EncodeToString(sum[:]), WorkspaceID: workspaceID, WakeupID: router.WakeupArtifactID,
	}, true
}

func validInboxText(w http.ResponseWriter, field, value string, required bool, max int) (string, bool) {
	value = strings.TrimSpace(value)
	if required && value == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", field+" is required")
		return "", false
	}
	if len([]rune(value)) > max {
		writeError(w, http.StatusBadRequest, "invalid_request", field+" is too long")
		return "", false
	}
	return value, true
}

// writeInboxThreadResult re-reads current detail for the thread a mutation
// (or its replay) produced.
func writeInboxThreadResult(w http.ResponseWriter, r *http.Request, opts handlerOptions, store inboxThreadStore, status int, threadID string) {
	end := primitives.InboxPhase(r.Context(), "hydrate")
	detail, err := loadInboxThreadDetail(r.Context(), opts, store, inboxReader(r), threadID)
	end()
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read inbox thread")
		return
	}
	defer primitives.InboxPhase(r.Context(), "encode")()
	writeJSON(w, status, detail)
}

func handleComposeInboxThread(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	store, ok := requireInboxThreadStore(w, opts)
	if !ok {
		return
	}
	var req inboxComposeRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	m, ok := inboxMutationFor(w, r, opts, "create", "", req.RequestKey, req)
	if !ok {
		return
	}
	in, ok := inboxComposeInput(w, r, opts, store, m, req, "")
	if !ok {
		return
	}
	if m.ActorIsHuman && in.ToActorID != "" {
		m.Wake = []primitives.InboxWakeTarget{{ActorID: in.ToActorID}}
		if target, found := resolveInboxAgent(r.Context(), opts, in.ToActorID); found {
			m.Wake[0] = target
		}
	}
	threadID, _, err := store.ComposeInboxThread(r.Context(), m, in)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to compose inbox thread")
		return
	}
	writeInboxThreadResult(w, r, opts, store, http.StatusCreated, threadID)
}

// inboxComposeInput validates compose and fork bodies and resolves the agent
// to wake. defaultTo is the parent owner for a fork.
func inboxComposeInput(w http.ResponseWriter, r *http.Request, opts handlerOptions, store inboxThreadStore, m primitives.InboxMutation, req inboxComposeRequest, defaultTo string) (primitives.InboxComposeInput, bool) {
	var in primitives.InboxComposeInput
	var ok bool
	if in.Subject, ok = validInboxText(w, "subject", req.Subject, true, 200); !ok {
		return in, false
	}
	if in.Body, ok = validInboxText(w, "body", req.Body, defaultTo == "" && req.CarryContext == nil, inboxBodyMax); !ok {
		return in, false
	}
	in.SubjectRef = strings.TrimSpace(req.SubjectRef)
	if in.SubjectRef != "" {
		if _, _, err := schema.SplitTypedRef(in.SubjectRef); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "subject_ref must be a typed reference")
			return in, false
		}
	}
	if in.Priority = strings.ToLower(strings.TrimSpace(req.Priority)); in.Priority != "" && !contractenums.IsPriority(in.Priority) {
		writeError(w, http.StatusBadRequest, "invalid_request", "priority must be one of "+strings.Join(contractenums.PriorityValues, ", ")+" or empty")
		return in, false
	}
	if in.DecideBy = strings.TrimSpace(req.DecideBy); in.DecideBy != "" {
		at, err := time.Parse(time.RFC3339, in.DecideBy)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "decide_by must be an RFC 3339 time")
			return in, false
		}
		in.DecideBy = at.UTC().Format(time.RFC3339)
	}
	to := firstNonEmptyString(req.ToActorID, defaultTo)
	if to == "" && m.ActorIsHuman {
		settings, err := store.GetInboxSettings(r.Context())
		if err != nil {
			writeInboxThreadError(w, r, err, "failed to read inbox settings")
			return in, false
		}
		to = settings.DefaultRecipientActorID
	}
	if m.ActorIsHuman {
		if to == "" {
			writeError(w, http.StatusBadRequest, "invalid_request", "to_actor_id is required (no default recipient is set)")
			return in, false
		}
		target, found := resolveInboxAgent(r.Context(), opts, to)
		if !found {
			writeError(w, http.StatusBadRequest, "invalid_request", "to_actor_id must be a registered agent")
			return in, false
		}
		in.ToActorID = target.ActorID
	} else {
		in.ToActorID = strings.TrimPrefix(strings.TrimSpace(to), "actor:")
	}
	return in, true
}

func handleInboxThreadAction(w http.ResponseWriter, r *http.Request, opts handlerOptions, threadID, action string) {
	store, ok := requireInboxThreadStore(w, opts)
	if !ok {
		return
	}
	if action == "decide" {
		handleDecideInboxThread(w, r, opts, store, threadID)
		return
	}
	// The caller must see the thread before any write names it.
	end := primitives.InboxPhase(r.Context(), "visibility")
	st, err := store.GetInboxThread(r.Context(), threadID, inboxReader(r))
	end()
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read inbox thread")
		return
	}
	switch action {
	case "reply":
		handleReplyInboxThread(w, r, opts, store, st)
	case "fork":
		handleForkInboxThread(w, r, opts, store, st)
	default:
		handleTransitionInboxThread(w, r, opts, store, st, action)
	}
}

func handleReplyInboxThread(w http.ResponseWriter, r *http.Request, opts handlerOptions, store inboxThreadStore, st primitives.InboxThreadState) {
	var req inboxReplyRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	m, ok := inboxMutationFor(w, r, opts, "reply", st.ThreadID, req.RequestKey, req)
	if !ok {
		return
	}
	body, ok := validInboxText(w, "body", req.Body, true, inboxBodyMax)
	if !ok {
		return
	}
	switch req.NotifyMode {
	case "", "original", "replacement", "none":
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "notify_mode must be original, replacement or none")
		return
	}
	if len(req.Mentions) > 10 {
		writeError(w, http.StatusBadRequest, "invalid_request", "at most 10 mention_actor_ids")
		return
	}
	if req.Resolve && m.ActorIsHuman {
		writeError(w, http.StatusBadRequest, "invalid_request", "a human reply never resolves; use POST /inbox/threads/{thread_id}/resolve")
		return
	}
	targets := []string{}
	if req.NotifyMode != "none" {
		if m.ActorIsHuman {
			targets = append(targets, firstNonEmptyString(req.ToActorID, st.OwnerAgentActorID))
		}
		targets = append(targets, req.Mentions...)
	}
	if m.ActorIsHuman && req.NotifyMode != "none" && strings.TrimSpace(targets[0]) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "to_actor_id is required: the thread has no owner agent")
		return
	}
	if m.Wake, ok = resolveInboxWakeTargets(w, r, opts, targets); !ok {
		return
	}
	to := ""
	if len(m.Wake) > 0 {
		to = m.Wake[0].ActorID
	}
	threadID, _, err := store.ReplyInboxThread(r.Context(), m, st.ThreadID, primitives.InboxReplyInput{Body: body, ToActorID: to, Resolve: req.Resolve})
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to reply on inbox thread")
		return
	}
	writeInboxThreadResult(w, r, opts, store, http.StatusOK, threadID)
}

func resolveInboxWakeTargets(w http.ResponseWriter, r *http.Request, opts handlerOptions, ids []string) ([]primitives.InboxWakeTarget, bool) {
	out := []primitives.InboxWakeTarget{}
	for _, id := range uniqueServerStrings(ids) {
		if strings.TrimSpace(id) == "" {
			continue
		}
		target, found := resolveInboxAgent(r.Context(), opts, id)
		if !found {
			writeError(w, http.StatusBadRequest, "invalid_request", "unknown agent: "+strings.TrimSpace(id))
			return nil, false
		}
		out = append(out, target)
	}
	return out, true
}

func handleForkInboxThread(w http.ResponseWriter, r *http.Request, opts handlerOptions, store inboxThreadStore, parent primitives.InboxThreadState) {
	var req inboxComposeRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	m, ok := inboxMutationFor(w, r, opts, "fork", parent.ThreadID, req.RequestKey, req)
	if !ok {
		return
	}
	if req.CarryContext == nil || *req.CarryContext {
		req.SubjectRef = firstNonEmptyString(req.SubjectRef, parent.SubjectRef)
	}
	if req.CarryContext == nil {
		carry := true
		req.CarryContext = &carry
	}
	in, ok := inboxComposeInput(w, r, opts, store, m, req, parent.OwnerAgentActorID)
	if !ok {
		return
	}
	if m.ActorIsHuman && in.ToActorID != "" {
		m.Wake = []primitives.InboxWakeTarget{{ActorID: in.ToActorID}}
		if target, found := resolveInboxAgent(r.Context(), opts, in.ToActorID); found {
			m.Wake[0] = target
		}
	}
	childID, _, err := store.ForkInboxThread(r.Context(), m, parent.ThreadID, in)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to fork inbox thread")
		return
	}
	writeInboxThreadResult(w, r, opts, store, http.StatusCreated, childID)
}

func handleTransitionInboxThread(w http.ResponseWriter, r *http.Request, opts handlerOptions, store inboxThreadStore, st primitives.InboxThreadState, action string) {
	var req inboxTransitionRequest
	if !decodeJSONBodyAllowEmpty(w, r, &req) {
		return
	}
	if action == "read" {
		if err := store.MarkInboxThreadRead(r.Context(), st.ThreadID, req.Unread); err != nil {
			writeInboxThreadError(w, r, err, "failed to mark inbox thread")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"thread_id": st.ThreadID, "unread": req.Unread})
		return
	}
	m, ok := inboxMutationFor(w, r, opts, action, st.ThreadID, req.RequestKey, req)
	if !ok {
		return
	}
	in := primitives.InboxTransitionInput{Op: action}
	if in.Reason, ok = validInboxText(w, "reason", req.Reason, false, 500); !ok {
		return
	}
	if in.Note, ok = validInboxText(w, "note", req.Note, false, 2000); !ok {
		return
	}
	switch action {
	case "snooze":
		if req.Until != nil && strings.TrimSpace(*req.Until) != "" {
			at, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.Until))
			if err != nil || !at.After(time.Now()) {
				writeError(w, http.StatusBadRequest, "invalid_request", "until must be a future RFC 3339 time or null")
				return
			}
			in.Until = at.UTC().Format(time.RFC3339)
		}
	case "reroute":
		target, found := resolveInboxAgent(r.Context(), opts, req.ToActorID)
		if !found {
			writeError(w, http.StatusBadRequest, "invalid_request", "to_actor_id must be a registered agent")
			return
		}
		in.ToActorID, m.Wake = target.ActorID, []primitives.InboxWakeTarget{target}
	}
	threadID, _, err := store.TransitionInboxThread(r.Context(), m, st.ThreadID, in)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to update inbox thread")
		return
	}
	writeInboxThreadResult(w, r, opts, store, http.StatusOK, threadID)
}

// handleDecideInboxThread answers the thread's open proposal through POST
// /inbox/{inbox_id}/respond, so authorization, idempotency, ask batches and
// the requester wake are exactly the legacy rules. The resolution trigger
// moves the thread to waiting; it is never resolved here.
func handleDecideInboxThread(w http.ResponseWriter, r *http.Request, opts handlerOptions, store inboxThreadStore, threadID string) {
	if _, ok := requireHumanPrincipal(w, r, opts); !ok {
		return
	}
	var req inboxDecideRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	reader := inboxReader(r)
	st, err := store.GetInboxThread(r.Context(), threadID, reader)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read inbox thread")
		return
	}
	item := strings.TrimSpace(req.InboxItemID)
	reqKey := strings.TrimSpace(req.RequestKey)
	if st.OpenInboxItemID == "" || (item != "" && item != st.OpenInboxItemID) {
		// A replay after the proposal closed still reaches respond, which
		// returns the original result for the same request_key. When the
		// caller omitted optional inbox_item_id, recover the recorded item.
		if item == "" && reqKey != "" {
			if prev, ok, lerr := store.LookupInboxDecideItem(r.Context(), st.ThreadID, reader, reqKey); lerr == nil && ok {
				item = prev
			}
		}
		if item == "" || reqKey == "" {
			writeError(w, http.StatusConflict, "conflict", "the thread has no open proposal with that inbox_item_id")
			return
		}
	} else {
		item = st.OpenInboxItemID
	}
	text := strings.TrimSpace(req.ResponseText)
	outcome := strings.TrimSpace(req.Outcome)
	if req.ProposalIndex != nil {
		proposals, err := inboxProposalOptions(r.Context(), opts, firstNonEmptyString(st.OpenProposalEventID, st.LatestProposalEventID))
		if err != nil || *req.ProposalIndex < 0 || *req.ProposalIndex >= len(proposals) {
			writeError(w, http.StatusBadRequest, "invalid_request", "proposal_index does not name a response option of the open proposal")
			return
		}
		text = proposals[*req.ProposalIndex]
		if outcome == "" {
			outcome = "approved"
		}
	}
	if outcome == "" {
		outcome = "answered"
	}
	if note := strings.TrimSpace(req.Note); note != "" {
		text = strings.TrimSpace(text + "\n\n" + note)
	}
	notify := req.NotifyMode
	if notify == "" && strings.TrimSpace(req.ToActorID) != "" {
		notify = "replacement"
	}
	if reqKey != "" {
		if err := store.RecordInboxDecideItem(r.Context(), st.ThreadID, reader, reqKey, item); err != nil {
			writeInboxThreadError(w, r, err, "failed to record decide replay key")
			return
		}
	}
	status, body := callRespondInboxItem(r, opts, item, inboxRespondRequest{
		IdempotencyKey: reqKey, InboxItemID: item, ResponseText: text, Outcome: outcome,
		NotifyMode: notify, NotifyTargetActorID: strings.TrimPrefix(strings.TrimSpace(req.ToActorID), "actor:"),
	})
	if status < 200 || status >= 300 {
		writeJSON(w, status, body)
		return
	}
	writeInboxThreadResult(w, r, opts, store, http.StatusOK, st.ThreadID)
}

func inboxProposalOptions(ctx context.Context, opts handlerOptions, eventID string) ([]string, error) {
	if eventID == "" {
		return nil, primitives.ErrNotFound
	}
	event, err := opts.primitiveStore.GetEvent(ctx, eventID)
	if err != nil {
		return nil, err
	}
	payload, _ := event["payload"].(map[string]any)
	list, _ := extractStringSlice(payload["response_proposals"])
	return list, nil
}
