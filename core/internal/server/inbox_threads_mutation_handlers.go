package server

import (
	contractenums "agent-nexus-contracts-go-client/enums"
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

type inboxReplyMessage struct {
	Body       string   `json:"body"`
	ToActorID  string   `json:"to_actor_id"`
	Mentions   []string `json:"mention_actor_ids"`
	NotifyMode string   `json:"notify_mode"`
}

type inboxReplyRequest struct {
	inboxReplyMessage
	Disposition string `json:"disposition"`
	RequestKey  string `json:"request_key"`
}

type inboxDecideRequest struct {
	Action         string `json:"action"`
	HandoffActorID string `json:"handoff_actor_id"`
	NotifyActorID  string `json:"notify_actor_id"`
	InboxItemID    string `json:"inbox_item_id"`
	ProposalIndex  *int   `json:"proposal_index"`
	ResponseText   string `json:"response_text"`
	Outcome        string `json:"outcome"`
	Note           string `json:"note"`
	ToActorID      string `json:"to_actor_id"`
	NotifyMode     string `json:"notify_mode"`
	RequestKey     string `json:"request_key"`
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
	// Human replies may be retried from the durable browser outbox across
	// upgrades. Preserve their stored fingerprint, including field order.
	// The resolve bit belongs only to this fingerprint, never to the API.
	if reply, ok := body.(inboxReplyRequest); ok && human {
		body = struct {
			inboxReplyMessage
			Resolve    bool   `json:"resolve"`
			RequestKey string `json:"request_key"`
		}{inboxReplyMessage: reply.inboxReplyMessage, RequestKey: reply.RequestKey}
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
		if isInboxRulingThread(in.SubjectRef) {
			writeError(w, http.StatusBadRequest, "invalid_request", "ruling:* subject_ref is reserved; reply on /inbox/threads/ruling:<id>/reply instead")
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
	if isInboxRulingThread(threadID) {
		handleInboxRulingAction(w, r, opts, threadID, action)
		return
	}
	if action == "decide" {
		handleDecideInboxThread(w, r, opts, store, threadID)
		return
	}
	// The caller must see the thread before any write names it. Replies permit
	// the owning/requesting agent on recipient-addressed threads; other
	// management transitions stay restricted to the addressed recipient.
	end := primitives.InboxPhase(r.Context(), "visibility")
	var (
		st  primitives.InboxThreadState
		err error
	)
	if action == "reply" {
		st, err = store.GetInboxThreadReadable(r.Context(), threadID, inboxReader(r))
	} else {
		st, err = store.GetInboxThread(r.Context(), threadID, inboxReader(r))
	}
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
	reply, ok := decodeInboxReply(w, r, opts, "reply", st.ThreadID, st.OwnerAgentActorID)
	if !ok {
		return
	}
	threadID, _, err := store.ReplyInboxThread(r.Context(), reply.m, st.ThreadID, primitives.InboxReplyInput{Body: reply.body, ToActorID: reply.to, Disposition: reply.req.Disposition})
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to reply on inbox thread")
		return
	}
	writeInboxThreadResult(w, r, opts, store, http.StatusOK, threadID)
}

// inboxReply is a validated reply body with its mutation and wake targets.
type inboxReply struct {
	req  inboxReplyRequest
	m    primitives.InboxMutation
	body string
	to   string
}

// decodeInboxReply decodes and validates a reply body for op on threadID.
// A human reply wakes to_actor_id, else owner, plus any mentions.
func decodeInboxReply(w http.ResponseWriter, r *http.Request, opts handlerOptions, op, threadID, owner string) (inboxReply, bool) {
	var out inboxReply
	if !decodeJSONBody(w, r, &out.req) {
		return out, false
	}
	req := out.req
	var ok bool
	if out.m, ok = inboxMutationFor(w, r, opts, op, threadID, req.RequestKey, req); !ok {
		return out, false
	}
	m := out.m
	if out.body, ok = validInboxText(w, "body", req.Body, true, inboxBodyMax); !ok {
		return out, false
	}
	switch req.NotifyMode {
	case "", "original", "replacement", "none":
	default:
		writeError(w, http.StatusBadRequest, "invalid_request", "notify_mode must be original, replacement or none")
		return out, false
	}
	if len(req.Mentions) > 10 {
		writeError(w, http.StatusBadRequest, "invalid_request", "at most 10 mention_actor_ids")
		return out, false
	}
	if req.Disposition != "" && m.ActorIsHuman {
		writeError(w, http.StatusBadRequest, "invalid_request", "human replies must omit disposition; to close the thread use POST /inbox/threads/{thread_id}/resolve")
		return out, false
	}
	targets := []string{}
	if req.NotifyMode != "none" {
		if m.ActorIsHuman {
			targets = append(targets, firstNonEmptyString(req.ToActorID, owner))
		}
		targets = append(targets, req.Mentions...)
	}
	if m.ActorIsHuman && req.NotifyMode != "none" && strings.TrimSpace(targets[0]) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "to_actor_id is required: the thread has no owner agent")
		return out, false
	}
	if out.m.Wake, ok = resolveInboxWakeTargets(w, r, opts, targets); !ok {
		return out, false
	}
	if len(out.m.Wake) > 0 {
		out.to = out.m.Wake[0].ActorID
	}
	return out, true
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
	if threadID, ok := applyInboxTransition(w, r, opts, store, st, action, req); ok {
		writeInboxThreadResult(w, r, opts, store, http.StatusOK, threadID)
	}
}

// applyInboxTransition validates and records resolve, reopen, snooze or
// reroute on st; it writes any error response itself.
func applyInboxTransition(w http.ResponseWriter, r *http.Request, opts handlerOptions, store inboxThreadStore, st primitives.InboxThreadState, action string, req inboxTransitionRequest) (string, bool) {
	m, ok := inboxMutationFor(w, r, opts, action, st.ThreadID, req.RequestKey, req)
	if !ok {
		return "", false
	}
	in := primitives.InboxTransitionInput{Op: action}
	if in.Reason, ok = validInboxText(w, "reason", req.Reason, false, 500); !ok {
		return "", false
	}
	if in.Note, ok = validInboxText(w, "note", req.Note, false, 2000); !ok {
		return "", false
	}
	switch action {
	case "snooze":
		if req.Until != nil && strings.TrimSpace(*req.Until) != "" {
			at, err := time.Parse(time.RFC3339, strings.TrimSpace(*req.Until))
			if err != nil || !at.After(time.Now()) {
				writeError(w, http.StatusBadRequest, "invalid_request", "until must be a future RFC 3339 time or null")
				return "", false
			}
			in.Until = at.UTC().Format(time.RFC3339)
		}
	case "reroute":
		target, found := resolveInboxAgent(r.Context(), opts, req.ToActorID)
		if !found {
			writeError(w, http.StatusBadRequest, "invalid_request", "to_actor_id must be a registered agent")
			return "", false
		}
		in.ToActorID, m.Wake = target.ActorID, []primitives.InboxWakeTarget{target}
	}
	threadID, _, err := store.TransitionInboxThread(r.Context(), m, st.ThreadID, in)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to update inbox thread")
		return "", false
	}
	return threadID, true
}

// handleDecideInboxThread answers the thread's open proposal through POST
// /inbox/{inbox_id}/respond, so authorization, idempotency, ask batches and
// action selection share a single mutation path.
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
	// Resolve retries against their original item even if a newer proposal is open.
	bound := false
	if reqKey != "" {
		previous, found, err := store.LookupInboxDecideItem(r.Context(), st.ThreadID, reader, reqKey)
		if err != nil {
			writeInboxThreadError(w, r, err, "failed to look up decide replay")
			return
		}
		if found {
			if item != "" && item != previous {
				writeError(w, 409, "idempotency_conflict", "request_key belongs to another proposal")
				return
			}
			item, bound = previous, true
		}
	}
	if !bound {
		if st.OpenInboxItemID == "" || (item != "" && item != st.OpenInboxItemID) {
			writeError(w, 409, "conflict", "the thread has no matching open proposal")
			return
		}
		item = st.OpenInboxItemID
	}
	if req.ProposalIndex == nil && req.Action == "" && req.Outcome == "" && req.ResponseText != "" {
		req.Outcome = "answered"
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
		IdempotencyKey: reqKey, InboxItemID: item, ResponseText: req.ResponseText, Outcome: req.Outcome, Note: req.Note, ProposalIndex: req.ProposalIndex, Action: req.Action, HandoffActorID: req.HandoffActorID, NotifyActorID: req.NotifyActorID,
		NotifyMode: notify, NotifyTargetActorID: strings.TrimPrefix(strings.TrimSpace(req.ToActorID), "actor:"),
	})
	if status < 200 || status >= 300 {
		writeJSON(w, status, body)
		return
	}
	writeInboxThreadResult(w, r, opts, store, http.StatusOK, st.ThreadID)
}
