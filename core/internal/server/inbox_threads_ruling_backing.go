// Conversations on proposed operating rulings. A human may ask the proposing
// agent a clarifying question before confirming or withdrawing: POST
// /inbox/threads/ruling:<id>/reply lazily composes an ordinary inbox thread
// with subject_ref ruling:<id> (the backing thread) or replies on it. While
// the ruling is proposed and its backing thread is not done, ruling:<id> is
// listed once, in the backing thread's mailbox, with the backing thread's
// turn, delivery and activity; its detail merges the backing timeline after
// the proposal. Deciding the ruling resolves the backing thread. No schema
// change: the backing thread is found through idx_inbox_thread_state_subject.
// Per-request cost: one batched visible lookup of at most InboxThreadCountCap
// subject refs per list page, one indexed seek per detail or action.

package server

import (
	"context"
	"errors"
	"net/http"

	"agent-nexus-core/internal/primitives"
)

type inboxRulingBackingStore interface {
	ReplyInboxRulingThread(context.Context, primitives.InboxMutation, primitives.InboxComposeInput) (string, bool, error)
	InboxRulingBackingThreads(context.Context, string, []string) (map[string]primitives.InboxRulingThread, error)
}

// inboxRulingLinks returns, per ruling thread id, the reader-visible backing
// thread of each proposal that is still open (not done).
func inboxRulingLinks(ctx context.Context, store any, reader string, rulings []primitives.OperatingRuling) (map[string]primitives.InboxRulingThread, error) {
	bs, ok := store.(inboxRulingBackingStore)
	if !ok || len(rulings) == 0 {
		return map[string]primitives.InboxRulingThread{}, nil
	}
	refs := make([]string, 0, len(rulings))
	for _, r := range rulings {
		refs = append(refs, inboxRulingPrefix+r.RulingID)
	}
	links, err := bs.InboxRulingBackingThreads(ctx, reader, refs)
	if err != nil {
		return nil, err
	}
	for ref, l := range links {
		if l.Mailbox == "done" {
			delete(links, ref)
		}
	}
	return links, nil
}

// inboxRulingBacking reads the newest reader-visible backing thread of a
// ruling, in any mailbox.
func inboxRulingBacking(ctx context.Context, opts handlerOptions, reader, rulingID string) (primitives.InboxThreadState, bool, error) {
	store, ok := opts.primitiveStore.(inboxThreadStore)
	bs, ok2 := opts.primitiveStore.(inboxRulingBackingStore)
	if !ok || !ok2 || opts.primitiveStore == nil {
		return primitives.InboxThreadState{}, false, nil
	}
	ref := inboxRulingPrefix + rulingID
	links, err := bs.InboxRulingBackingThreads(ctx, reader, []string{ref})
	if err != nil {
		return primitives.InboxThreadState{}, false, err
	}
	link, found := links[ref]
	if !found {
		return primitives.InboxThreadState{}, false, nil
	}
	st, err := store.GetInboxThread(ctx, link.ThreadID, reader)
	if errors.Is(err, primitives.ErrNotFound) {
		return st, false, nil
	}
	return st, err == nil, err
}

// inboxRulingOverlay presents a summary as the ruling thread ruling:<id>.
func inboxRulingOverlay(out map[string]any, r primitives.OperatingRuling) map[string]any {
	id := inboxRulingPrefix + r.RulingID
	out["thread_id"], out["ref"], out["subject"], out["subject_ref"] = id, id, inboxRulingTitle(r), id
	out["subject_item"] = map[string]any{"ref": id, "title": inboxRulingTitle(r), "state": r.Status, "owner": ""}
	delete(out, "possibly_moot")
	if r.Status == "proposed" {
		out["has_open_proposal"], out["open_inbox_item_id"] = true, id
		out["open_proposal"] = map[string]any{
			"inbox_item_id": id, "kind": "ruling_proposal", "title": inboxRulingTitle(r), "execution_mode": "core_action",
			"proposals": []string{"Confirm ruling", "Withdraw proposal"},
		}
	}
	return out
}

// inboxRulingBackedSummary is the ruling row while its backing thread is
// open: the backing thread's mailbox, turn, delivery and activity under the
// ruling's id, subject and proposal. sc must have been built over backing.
func inboxRulingBackedSummary(sc inboxSummaryContext, r primitives.OperatingRuling, backing primitives.InboxThreadState) map[string]any {
	return inboxRulingOverlay(sc.summary(backing), r)
}

// requireProposedInboxRuling reads a proposal the reader can see and refuses
// a ruling already decided.
func requireProposedInboxRuling(w http.ResponseWriter, r *http.Request, rs inboxRulingStore, rulingID string) (primitives.OperatingRuling, bool) {
	ruling, err := findInboxRuling(r.Context(), rs, inboxReader(r), rulingID)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling thread")
		return ruling, false
	}
	if ruling.Status != "proposed" {
		writeError(w, http.StatusConflict, "conflict", "the ruling proposal is already decided")
		return ruling, false
	}
	return ruling, true
}

func requireHumanInboxReader(w http.ResponseWriter, r *http.Request) bool {
	if principal, found := cachedAuthenticatedPrincipal(r); found && principal != nil && !isHumanPrincipal(principal) {
		writeError(w, http.StatusForbidden, "human_required", "a human discusses a ruling proposal; agents reply on its backing thread")
		return false
	}
	return true
}

// handleReplyInboxRuling asks the proposing agent (or to_actor_id) about a
// proposed ruling. The first reply composes the backing thread; later
// replies append to it. Both run under one replay scope.
func handleReplyInboxRuling(w http.ResponseWriter, r *http.Request, opts handlerOptions, rs inboxRulingStore, rulingID string) {
	store, ok := requireInboxThreadStore(w, opts)
	if !ok {
		return
	}
	bs, ok := opts.primitiveStore.(inboxRulingBackingStore)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "a ruling proposal is decided with Confirm ruling or Withdraw proposal")
		return
	}
	if !requireHumanInboxReader(w, r) {
		return
	}
	ruling, ok := requireProposedInboxRuling(w, r, rs, rulingID)
	if !ok {
		return
	}
	ctx, reader := r.Context(), inboxReader(r)
	backing, found, err := inboxRulingBacking(ctx, opts, reader, rulingID)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling conversation")
		return
	}
	owner := ""
	if found {
		owner = backing.OwnerAgentActorID
	}
	if owner == "" {
		if creator, ok := resolveInboxAgent(ctx, opts, ruling.CreatedBy); ok {
			owner = creator.ActorID
		}
	}
	if owner == "" {
		settings, err := store.GetInboxSettings(ctx)
		if err != nil {
			writeInboxThreadError(w, r, err, "failed to read inbox settings")
			return
		}
		owner = settings.DefaultRecipientActorID
	}
	id := inboxRulingPrefix + rulingID
	reply, ok := decodeInboxReply(w, r, opts, "ruling_reply", id, owner)
	if !ok {
		return
	}
	in := primitives.InboxComposeInput{
		Subject: truncateInboxRulingText(inboxRulingTitle(ruling), 200), Body: reply.body, SubjectRef: id,
		ToActorID: firstNonEmptyString(reply.to, stripActorID(owner)), SubjectContext: map[string]any{"ruling_proposal": ruling.JSON()},
	}
	if _, _, err := bs.ReplyInboxRulingThread(ctx, reply.m, in); err != nil {
		writeInboxThreadError(w, r, err, "failed to reply on ruling thread")
		return
	}
	writeInboxRulingDetail(w, r, opts, rs, rulingID)
}

// handleSnoozeInboxRuling snoozes the conversation on a proposed ruling. A
// ruling with no open conversation stays in the inbox until decided.
func handleSnoozeInboxRuling(w http.ResponseWriter, r *http.Request, opts handlerOptions, rs inboxRulingStore, rulingID string) {
	store, ok := requireInboxThreadStore(w, opts)
	if !ok || !requireHumanInboxReader(w, r) {
		return
	}
	var req inboxTransitionRequest
	if !decodeJSONBodyAllowEmpty(w, r, &req) {
		return
	}
	if _, ok := requireProposedInboxRuling(w, r, rs, rulingID); !ok {
		return
	}
	backing, found, err := inboxRulingBacking(r.Context(), opts, inboxReader(r), rulingID)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling conversation")
		return
	}
	if !found || backing.Mailbox == "done" {
		writeError(w, http.StatusBadRequest, "invalid_request", "a ruling proposal can be snoozed once a reply starts its conversation; otherwise confirm or withdraw it")
		return
	}
	if _, ok := applyInboxTransition(w, r, opts, store, backing, "snooze", req); !ok {
		return
	}
	writeInboxRulingDetail(w, r, opts, rs, rulingID)
}

// markInboxRulingRead marks the backing conversation read or unread; a
// ruling without one stays unread until decided.
func markInboxRulingRead(ctx context.Context, opts handlerOptions, reader, rulingID string, unread bool) error {
	store, ok := opts.primitiveStore.(inboxThreadStore)
	if !ok {
		return nil
	}
	backing, found, err := inboxRulingBacking(ctx, opts, reader, rulingID)
	if err != nil || !found {
		return err
	}
	return store.MarkInboxThreadRead(ctx, backing.ThreadID, unread)
}

// resolveInboxRulingBacking closes the open conversation of a ruling the
// reader just decided, so no orphan thread stays in inbox or waiting. It is
// safe to repeat: a done backing thread is left alone.
func resolveInboxRulingBacking(w http.ResponseWriter, r *http.Request, opts handlerOptions, rulingID, reason string) bool {
	store, ok := opts.primitiveStore.(inboxThreadStore)
	if !ok {
		return true
	}
	backing, found, err := inboxRulingBacking(r.Context(), opts, inboxReader(r), rulingID)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling conversation")
		return false
	}
	if !found || backing.Mailbox == "done" {
		return true
	}
	m, ok := inboxMutationFor(w, r, opts, "resolve", backing.ThreadID, "", map[string]any{"reason": reason})
	if !ok {
		return false
	}
	if _, _, err := store.TransitionInboxThread(r.Context(), m, backing.ThreadID, primitives.InboxTransitionInput{Op: "resolve", Reason: reason}); err != nil {
		writeInboxThreadError(w, r, err, "failed to resolve ruling conversation")
		return false
	}
	return true
}

func writeInboxRulingDetail(w http.ResponseWriter, r *http.Request, opts handlerOptions, rs inboxRulingStore, rulingID string) {
	detail, err := loadInboxRulingDetail(r.Context(), opts, rs, inboxReader(r), rulingID)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read ruling thread")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// inboxRulingConversation is the backing thread and its timeline entries for
// a ruling detail, or nothing when the reader sees no backing thread.
type inboxRulingConversation struct {
	state   *primitives.InboxThreadState
	actors  []string
	entries func(inboxRoster) []map[string]any
}

func loadInboxRulingConversation(ctx context.Context, opts handlerOptions, reader, rulingID string) (inboxRulingConversation, error) {
	out := inboxRulingConversation{entries: func(inboxRoster) []map[string]any { return nil }}
	store, ok := opts.primitiveStore.(inboxThreadStore)
	if !ok {
		return out, nil
	}
	backing, found, err := inboxRulingBacking(ctx, opts, reader, rulingID)
	if err != nil || !found {
		return out, err
	}
	rows, err := store.InboxThreadTimeline(ctx, backing.ThreadID)
	if err != nil {
		return out, err
	}
	out.state = &backing
	out.actors = append(out.actors, backing.Participants...)
	out.actors = append(out.actors, backing.OwnerAgentActorID, backing.LastActorID, backing.ResolvedBy)
	for _, row := range rows {
		out.actors = append(out.actors, row.ActorID, anyString(row.Payload["to_actor_id"]))
	}
	out.entries = func(roster inboxRoster) []map[string]any {
		return inboxTimelineEntries(rows, roster, map[string]primitives.InboxSubjectCard{})
	}
	return out, nil
}
