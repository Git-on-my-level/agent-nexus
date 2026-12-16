// Threaded inbox writes. Each mutation is one transaction: its canonical
// event(s), the inbox_thread_state transition, the timeline index rows, any
// agent wakeups and the request_key replay commit together. A replay returns
// the original thread id; the caller re-reads current detail.

package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrInboxThreadReplayConflict = errors.New("request_key was used for another inbox request")

// InboxWakeTarget is an agent the server resolved to wake.
type InboxWakeTarget struct {
	ActorID string
	Handle  string
}

// InboxMutation carries what every write needs. WakeupID derives the stable
// wakeup id (router.WakeupArtifactID); the server supplies it because the
// router package depends on primitives.
type InboxMutation struct {
	ActorID      string
	ActorDisplay string
	ActorIsHuman bool
	RequestScope string
	RequestKey   string
	RequestHash  string
	WorkspaceID  string
	WakeupID     func(workspaceID, threadID, eventID, actorID string) string
	Wake         []InboxWakeTarget
}

type InboxComposeInput struct {
	Subject, Body, ToActorID, SubjectRef, Priority, DecideBy string
	SpawnedFromThreadID                                      string
	// SubjectContext is stored on the first event so the thread inherits the
	// subject's content visibility (a ruling proposal citing a private ref).
	SubjectContext map[string]any
}

type InboxReplyInput struct {
	Body, ToActorID, Disposition string
}

type InboxTransitionInput struct {
	Op           string // resolve | reopen | snooze | reroute
	Reason, Note string
	Until        string
	ToActorID    string
}

func (s *Store) lookupInboxMutationReplay(ctx context.Context, m InboxMutation) (string, bool, error) {
	if m.RequestKey == "" {
		return "", false, nil
	}
	var hash, raw string
	err := s.db.QueryRowContext(ctx, `SELECT request_hash,response_json FROM idempotency_replays WHERE scope=? AND actor_id=? AND request_key=?`, m.RequestScope, m.ActorID, m.RequestKey).Scan(&hash, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if hash != m.RequestHash {
		return "", false, ErrInboxThreadReplayConflict
	}
	var stored struct {
		ThreadID string `json:"thread_id"`
	}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return "", false, err
	}
	return stored.ThreadID, true, nil
}

// RecordInboxDecideItem durably binds a decide request_key to its resolved
// inbox_item_id before dispatch so retries that omit optional inbox_item_id
// always replay cleanly even across crashes or closed proposals.
func (s *Store) RecordInboxDecideItem(ctx context.Context, threadID, actorID, requestKey, inboxItemID string) error {
	if s == nil || s.db == nil || requestKey == "" || inboxItemID == "" {
		return nil
	}
	scope := "inbox_thread_decide:" + threadID
	var existing string
	err := s.db.QueryRowContext(ctx, `SELECT request_hash FROM idempotency_replays WHERE scope=? AND actor_id=? AND request_key=?`,
		scope, actorID, requestKey).Scan(&existing)
	if err == nil {
		if existing != inboxItemID {
			return ErrInboxThreadReplayConflict
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	raw, _ := json.Marshal(map[string]string{"inbox_item_id": inboxItemID})
	_, err = s.db.ExecContext(ctx, `INSERT INTO idempotency_replays(scope,actor_id,request_key,request_hash,response_status,response_json) VALUES(?,?,?,?,200,?)`,
		scope, actorID, requestKey, inboxItemID, string(raw))
	return err
}

// LookupInboxDecideItem returns a previously resolved inbox_item_id for a
// decide request_key on this thread.
func (s *Store) LookupInboxDecideItem(ctx context.Context, threadID, actorID, requestKey string) (string, bool, error) {
	if s == nil || s.db == nil || requestKey == "" {
		return "", false, nil
	}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT response_json FROM idempotency_replays WHERE scope=? AND actor_id=? AND request_key=?`,
		"inbox_thread_decide:"+threadID, actorID, requestKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var stored struct {
		InboxItemID string `json:"inbox_item_id"`
	}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return "", false, err
	}
	return stored.InboxItemID, stored.InboxItemID != "", nil
}

func (s *Store) runInboxMutation(ctx context.Context, m InboxMutation, bytes int, fn func(*accessTx, string) (string, error)) (string, bool, error) {
	if s == nil || s.db == nil {
		return "", false, errors.New("primitives store database is not initialized")
	}
	// Resolve idempotent replays before enforcing write quota so a committed
	// write that exhausted remaining quota can still be replayed cleanly.
	endReplay := InboxPhase(ctx, "replay_lookup")
	replayID, found, err := s.lookupInboxMutationReplay(ctx, m)
	endReplay()
	if err != nil {
		return "", false, err
	} else if found {
		return replayID, true, nil
	}
	endWriter := InboxPhase(ctx, "writer_wait")
	tx, err := mutationTxBegin(ctx, s.db)
	endWriter()
	if err != nil {
		return "", false, err
	}
	defer InboxPhase(ctx, "writer_hold")()
	defer tx.Rollback()
	if err := s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{dbBytes: int64(bytes + 1024)}, blobLedgerWritePlan{}); err != nil {
		return "", false, err
	}
	if m.RequestKey != "" {
		var hash, raw string
		err := tx.QueryRowContext(ctx, `SELECT request_hash,response_json FROM idempotency_replays WHERE scope=? AND actor_id=? AND request_key=?`, m.RequestScope, m.ActorID, m.RequestKey).Scan(&hash, &raw)
		if err == nil {
			if hash != m.RequestHash {
				return "", false, ErrInboxThreadReplayConflict
			}
			var stored struct {
				ThreadID string `json:"thread_id"`
			}
			if err := json.Unmarshal([]byte(raw), &stored); err != nil {
				return "", false, err
			}
			return stored.ThreadID, true, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", false, err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	threadID, err := fn(tx, now)
	if err != nil {
		return "", false, err
	}
	if m.RequestKey != "" {
		endReceipt := InboxPhase(ctx, "receipt")
		raw, _ := json.Marshal(map[string]string{"thread_id": threadID})
		if _, err := tx.ExecContext(ctx, `INSERT INTO idempotency_replays(scope,actor_id,request_key,request_hash,response_status,response_json) VALUES(?,?,?,?,200,?)`, m.RequestScope, m.ActorID, m.RequestKey, m.RequestHash, string(raw)); err != nil {
			endReceipt()
			return "", false, err
		}
		endReceipt()
	}
	endCommit := InboxPhase(ctx, "commit")
	err = tx.Commit()
	endCommit()
	if err != nil {
		return "", false, err
	}
	return threadID, false, nil
}

// insertInboxEventTx appends one canonical event on the thread's anchor
// (backing) thread and indexes it on the inbox thread's timeline.
func insertInboxEventTx(ctx context.Context, tx *accessTx, actor, eventType, anchorThread, inboxThread, kind, summary string, refs []string, payload map[string]any) (map[string]any, error) {
	payload["inbox_thread_id"] = inboxThread
	refs = append(refs, "thread:"+anchorThread)
	prepared, err := prepareEventForInsert(actor, map[string]any{
		"type": eventType, "thread_id": anchorThread, "refs": uniqueSortedStrings(refs), "summary": truncateRunes(summary, 200),
		"payload": payload, "provenance": map[string]any{"sources": []string{"inferred"}},
	})
	if err != nil {
		return nil, err
	}
	if err := insertEvent(ctx, tx, prepared, false); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO inbox_thread_entries(event_id,thread_id,ts,kind) VALUES(?,?,?,?)`, prepared.Body["id"], inboxThread, prepared.Body["ts"], kind); err != nil {
		return nil, err
	}
	return prepared.Body, nil
}

// truncateRunes clips text to n runes at a word boundary, never mid-word or
// inside a markdown link's URL: a link cut short keeps only its label.
func truncateRunes(text string, n int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	cut := string(runes[:n-1])
	if open := strings.LastIndex(cut, "]("); open >= 0 && !strings.Contains(cut[open:], ")") {
		if start := strings.LastIndex(cut[:open], "["); start >= 0 {
			cut = cut[:start] + cut[start+1:open]
		}
	} else if space := strings.LastIndexAny(cut, " \t\n"); space >= len(cut)/2 {
		cut = cut[:space]
	}
	return strings.TrimRight(cut, " \t\n,;:.-") + "…"
}

func inboxPreview(text string) string {
	return truncateRunes(strings.Join(strings.Fields(text), " "), 280)
}

func (m InboxMutation) queueWakesTx(ctx context.Context, tx *accessTx, st InboxThreadState, event map[string]any, text string) error {
	eventID, ts := anyStringValue(event["id"]), anyStringValue(event["ts"])
	ref := "thread:" + st.ThreadID
	trigger := truncateRunes(text, 600) + "\n\nInbox thread " + ref + " (\"" + st.Subject + "\").\nRead it: anx thread " + ref + "\nAnswer: anx reply " + ref + " \"<message>\" (choose --ask for human input, --update for progress, or --resolve when done)."
	seen := map[string]bool{}
	for _, target := range m.Wake {
		actor := strings.TrimSpace(target.ActorID)
		if actor == "" || actor == m.ActorID || seen[actor] {
			continue
		}
		seen[actor] = true
		id := "wake_" + eventID + "_" + actor
		if m.WakeupID != nil {
			id = m.WakeupID(m.WorkspaceID, st.AnchorThreadID, eventID, actor)
		}
		refs := []string{"thread:" + st.AnchorThreadID, "event:" + eventID}
		if st.SubjectRef != "" {
			refs = append(refs, st.SubjectRef)
		}
		handle := target.Handle
		if handle == "" {
			handle = "agent"
		}
		if err := upsertAgentWakeupTx(ctx, tx, normalizeAgentWakeup(AgentWakeup{
			WakeupID: id, TargetHandle: handle, TargetActorID: actor, WorkspaceID: m.WorkspaceID,
			ThreadID: st.AnchorThreadID, ThreadTitle: st.Subject, TriggerEventID: eventID, TriggerCreatedAt: ts,
			TriggerText: trigger, Refs: refs,
		})); err != nil {
			return err
		}
	}
	return nil
}

func loadInboxStateTx(ctx context.Context, tx *accessTx, threadID string) (InboxThreadState, error) {
	defer InboxPhase(ctx, "state_read")()
	// The transaction edits stored state. Visibility-filtered preview and block
	// counts belong to the subsequent authorized response, never the writeback.
	const columns = inboxStatePrefix + "s.last_preview" + inboxStateSuffix + "0"
	row := tx.QueryRowContext(ctx, `SELECT `+columns+` FROM inbox_thread_state s WHERE s.thread_id=?`, threadID)
	st, err := scanInboxThreadState(row)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

func addParticipant(list []string, actor string) []string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return list
	}
	for _, p := range list {
		if p == actor {
			return list
		}
	}
	return append(list, actor)
}

func saveInboxStateTx(ctx context.Context, tx *accessTx, st InboxThreadState) error {
	defer InboxPhase(ctx, "state_save")()
	participants, _ := json.Marshal(st.Participants)
	unread := 0
	if st.Unread {
		unread = 1
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO inbox_thread_state(thread_id,mailbox,turn,subject,subject_ref,spawned_from_thread_id,owner_agent_actor_id,
		participants_json,priority,decide_by,snoozed_until,resolved_at,resolved_by,unread_for_human,turn_count,open_proposal_event_id,open_inbox_item_id,
		last_activity_at,last_actor_id,last_preview,summary_text,created_at,anchor_event_id,anchor_thread_id,recipient_actor_id,latest_proposal_event_id)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(thread_id) DO UPDATE SET mailbox=excluded.mailbox,turn=excluded.turn,owner_agent_actor_id=excluded.owner_agent_actor_id,
		participants_json=excluded.participants_json,snoozed_until=excluded.snoozed_until,resolved_at=excluded.resolved_at,resolved_by=excluded.resolved_by,
		unread_for_human=excluded.unread_for_human,turn_count=excluded.turn_count,last_activity_at=excluded.last_activity_at,
		last_actor_id=excluded.last_actor_id,last_preview=excluded.last_preview,summary_text=excluded.summary_text`,
		st.ThreadID, st.Mailbox, st.Turn, st.Subject, st.SubjectRef, st.SpawnedFromThreadID, st.OwnerAgentActorID,
		string(participants), st.Priority, st.DecideBy, st.SnoozedUntil, st.ResolvedAt, st.ResolvedBy, unread, st.TurnCount,
		st.OpenProposalEventID, st.OpenInboxItemID, st.LastActivityAt, st.LastActorID, st.LastPreview, st.SummaryText, st.CreatedAt,
		st.AnchorEventID, st.AnchorThreadID, st.RecipientActorID, st.LatestProposalEventID)
	return err
}

// ComposeInboxThread creates a backing thread, its first message and the
// thread state. A human sender hands the turn to the agent it wakes.
func (s *Store) ComposeInboxThread(ctx context.Context, m InboxMutation, in InboxComposeInput) (string, bool, error) {
	if strings.HasPrefix(strings.TrimSpace(in.SubjectRef), inboxRulingSubjectPrefix) {
		return "", false, inboxThreadInvalid("ruling:* subject_ref is reserved for ruling conversations")
	}
	return s.runInboxMutation(ctx, m, len(in.Body)+len(in.Subject), func(tx *accessTx, now string) (string, error) {
		return m.composeTx(ctx, tx, now, in)
	})
}

func (m InboxMutation) composeTx(ctx context.Context, tx *accessTx, now string, in InboxComposeInput) (string, error) {
	threadID := uuid.NewString()
	subject := truncateRunes(in.Subject, 200)
	handle, err := uniqueHandleTx(ctx, tx, "thread", subject, "thread-"+threadID)
	if err != nil {
		return "", err
	}
	body, _ := json.Marshal(map[string]any{"title": subject, "status": "active", "created_at": now, "created_by": m.ActorID})
	if _, err := tx.ExecContext(ctx, `INSERT INTO threads(id,handle,kind,thread_id,updated_at,updated_by,body_json,provenance_json) VALUES(?,?,'thread',?,?,?,?,?)`,
		threadID, handle, threadID, now, m.ActorID, string(body), inferredProvenanceJSON()); err != nil {
		return "", err
	}
	var refs []string
	if in.SubjectRef != "" {
		refs = append(refs, in.SubjectRef)
	}
	text := strings.TrimSpace(in.Body)
	payload := map[string]any{
		"body": text, "text": text, "title": subject, "to_actor_id": in.ToActorID, "subject_ref": in.SubjectRef,
		"spawned_from_thread_id": in.SpawnedFromThreadID,
	}
	if in.SubjectContext != nil {
		payload["subject_context"] = in.SubjectContext
	}
	event, err := insertInboxEventTx(ctx, tx, m.ActorID, "message_posted", threadID, threadID, "message", subject, refs, payload)
	if err != nil {
		return "", err
	}
	st := InboxThreadState{
		ThreadID: threadID, Subject: subject, SubjectRef: in.SubjectRef, SpawnedFromThreadID: in.SpawnedFromThreadID,
		Priority: in.Priority, DecideBy: in.DecideBy, TurnCount: 1, LastActivityAt: anyStringValue(event["ts"]), LastActorID: m.ActorID,
		LastPreview: inboxPreview(text), CreatedAt: anyStringValue(event["ts"]), AnchorEventID: anyStringValue(event["id"]), AnchorThreadID: threadID,
		Participants: addParticipant(addParticipant(nil, m.ActorID), in.ToActorID),
	}
	if m.ActorIsHuman {
		st.Mailbox, st.Turn, st.OwnerAgentActorID = "waiting", "waiting_on_agent", in.ToActorID
	} else {
		st.Mailbox, st.Turn, st.OwnerAgentActorID, st.Unread = "inbox", "needs_human", m.ActorID, true
	}
	if err := saveInboxStateTx(ctx, tx, st); err != nil {
		return "", err
	}
	if m.ActorIsHuman {
		if err := m.queueWakesTx(ctx, tx, st, event, m.ActorDisplay+" wrote: "+text); err != nil {
			return "", err
		}
	}
	return threadID, nil
}

// ReplyInboxThread appends a message. Humans pass the turn to the agent.
// Agents explicitly ask for input, keep the turn with an update, or resolve.
func (s *Store) ReplyInboxThread(ctx context.Context, m InboxMutation, threadID string, in InboxReplyInput) (string, bool, error) {
	return s.runInboxMutation(ctx, m, len(in.Body), func(tx *accessTx, now string) (string, error) {
		return m.replyTx(ctx, tx, threadID, in)
	})
}

func (m InboxMutation) replyTx(ctx context.Context, tx *accessTx, threadID string, in InboxReplyInput) (string, error) {
	st, err := loadInboxStateTx(ctx, tx, threadID)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(in.Body)
	payload := map[string]any{"body": text, "text": text, "to_actor_id": in.ToActorID}
	if m.ActorIsHuman {
		if in.Disposition != "" {
			return "", inboxThreadInvalid("human replies must omit disposition")
		}
		st.Mailbox, st.Turn, st.Unread = "waiting", "waiting_on_agent", false
	} else {
		switch in.Disposition {
		case "ask":
			st.Mailbox, st.Turn, st.Unread = "inbox", "needs_human", true
		case "update":
			st.Mailbox, st.Turn, st.Unread = "waiting", "waiting_on_agent", false
		case "resolve":
			st.Mailbox, st.Turn, st.Unread = "done", "none", true
			payload["settled"] = true
		default:
			return "", inboxThreadInvalid("agent replies require a disposition: ask, update or resolve")
		}
		payload["disposition"] = in.Disposition
		st.OwnerAgentActorID = m.ActorID
	}
	if !m.ActorIsHuman && in.Disposition == "resolve" {
		// Close the open proposal first so the timeline still ends with the
		// settling message and the resolution.
		if err := withdrawOpenProposalTx(ctx, tx, m, st, "Resolved with the agent's reply", true); err != nil {
			return "", err
		}
	}
	event, err := insertInboxEventTx(ctx, tx, m.ActorID, "message_posted", st.AnchorThreadID, st.ThreadID, "message", "Reply: "+st.Subject, nil, payload)
	if err != nil {
		return "", err
	}
	st.Participants = addParticipant(st.Participants, m.ActorID)
	st.TurnCount++
	st.LastActivityAt, st.LastActorID, st.LastPreview = anyStringValue(event["ts"]), m.ActorID, inboxPreview(text)
	st.SnoozedUntil, st.ResolvedAt, st.ResolvedBy = "", "", ""
	if m.ActorIsHuman {
		if to := strings.TrimSpace(in.ToActorID); to != "" {
			st.OwnerAgentActorID = to
			st.Participants = addParticipant(st.Participants, to)
		}
		if err := m.queueWakesTx(ctx, tx, st, event, m.ActorDisplay+" replied: "+text); err != nil {
			return "", err
		}
	} else if in.Disposition == "resolve" {
		st.ResolvedAt, st.ResolvedBy = st.LastActivityAt, m.ActorID
		if _, err := insertInboxEventTx(ctx, tx, m.ActorID, "inbox_thread_resolved", st.AnchorThreadID, st.ThreadID, "system", "Resolved: "+st.Subject, nil, map[string]any{"reason": "Resolved with the agent's reply"}); err != nil {
			return "", err
		}
	}
	return st.ThreadID, saveInboxStateTx(ctx, tx, st)
}

// TransitionInboxThread records resolve, reopen, snooze or reroute.
func (s *Store) TransitionInboxThread(ctx context.Context, m InboxMutation, threadID string, in InboxTransitionInput) (string, bool, error) {
	return s.runInboxMutation(ctx, m, len(in.Reason)+len(in.Note), func(tx *accessTx, now string) (string, error) {
		st, err := loadInboxStateTx(ctx, tx, threadID)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(st.SubjectRef, inboxRulingSubjectPrefix) && in.Op != "resolve" {
			if err := requireProposedRulingTx(ctx, tx, st.SubjectRef); err != nil {
				return "", err
			}
			if st.Mailbox == "done" {
				return "", ErrConflict
			}
		}
		var eventType, summary string
		payload := map[string]any{}
		switch in.Op {
		case "resolve":
			if err := withdrawOpenProposalTx(ctx, tx, m, st, in.Reason, false); err != nil {
				return "", err
			}
			eventType, summary = "inbox_thread_resolved", "Resolved: "+st.Subject
			payload["reason"] = in.Reason
			st.Mailbox, st.Turn, st.SnoozedUntil, st.ResolvedAt, st.ResolvedBy = "done", "none", "", now, m.ActorID
		case "reopen":
			eventType, summary = "inbox_thread_reopened", "Reopened: "+st.Subject
			st.Mailbox, st.Turn, st.Unread, st.SnoozedUntil, st.ResolvedAt, st.ResolvedBy = "inbox", "needs_human", true, "", "", ""
		case "snooze":
			eventType, summary = "inbox_thread_snoozed", "Snoozed: "+st.Subject
			payload["until"] = in.Until
			if in.Until == "" {
				st.Mailbox, st.Turn, st.SnoozedUntil = "inbox", "needs_human", ""
			} else {
				st.Mailbox, st.SnoozedUntil = "snoozed", in.Until
			}
		case "reroute":
			eventType, summary = "inbox_thread_rerouted", "Rerouted: "+st.Subject
			payload["from_actor_id"], payload["to_actor_id"], payload["note"] = st.OwnerAgentActorID, in.ToActorID, in.Note
			st.OwnerAgentActorID = in.ToActorID
			st.Participants = addParticipant(st.Participants, in.ToActorID)
			st.Mailbox, st.Turn, st.Unread, st.SnoozedUntil = "waiting", "waiting_on_agent", false, ""
		default:
			return "", inboxThreadInvalid("unknown transition")
		}
		event, err := insertInboxEventTx(ctx, tx, m.ActorID, eventType, st.AnchorThreadID, st.ThreadID, "system", summary, nil, payload)
		if err != nil {
			return "", err
		}
		st.TurnCount++
		st.LastActivityAt, st.LastActorID = anyStringValue(event["ts"]), m.ActorID
		if in.Op == "reroute" {
			text := m.ActorDisplay + " handed you this thread."
			if payload["from_actor_id"] == in.ToActorID {
				text = m.ActorDisplay + " retried delivery of this thread to you."
			}
			if strings.TrimSpace(in.Note) != "" {
				text += " Note: " + strings.TrimSpace(in.Note)
			}
			if err := m.queueWakesTx(ctx, tx, st, event, text); err != nil {
				return "", err
			}
		}
		return st.ThreadID, saveInboxStateTx(ctx, tx, st)
	})
}

// ForkInboxThread creates a flat child thread and records the fork on the parent.
func (s *Store) ForkInboxThread(ctx context.Context, m InboxMutation, parentID string, in InboxComposeInput) (string, bool, error) {
	if strings.HasPrefix(strings.TrimSpace(in.SubjectRef), inboxRulingSubjectPrefix) {
		return "", false, inboxThreadInvalid("ruling:* subject_ref is reserved for ruling conversations")
	}
	return s.runInboxMutation(ctx, m, len(in.Body)+len(in.Subject), func(tx *accessTx, now string) (string, error) {
		parent, err := loadInboxStateTx(ctx, tx, parentID)
		if err != nil {
			return "", err
		}
		in.SpawnedFromThreadID = parent.ThreadID
		if strings.TrimSpace(in.Body) == "" {
			in.Body = "Forked from \"" + parent.Subject + "\"."
		}
		childID, err := m.composeTx(ctx, tx, now, in)
		if err != nil {
			return "", err
		}
		event, err := insertInboxEventTx(ctx, tx, m.ActorID, "inbox_thread_forked", parent.AnchorThreadID, parent.ThreadID, "system", "Forked: "+truncateRunes(in.Subject, 120), nil, map[string]any{"child_thread_id": childID, "child_subject": in.Subject})
		if err != nil {
			return "", err
		}
		parent.LastActivityAt, parent.LastActorID = anyStringValue(event["ts"]), m.ActorID
		return childID, saveInboxStateTx(ctx, tx, parent)
	})
}

// MarkInboxThreadRead sets the human unread flag without an event.
func (s *Store) MarkInboxThreadRead(ctx context.Context, threadID string, unread bool) error {
	value := 0
	if unread {
		value = 1
	}
	result, err := s.db.ExecContext(ctx, `UPDATE inbox_thread_state SET unread_for_human=? WHERE thread_id=?`, value, threadID)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// BindInboxThreadForAskTx lets `anx ask --thread-id` continue an existing
// inbox thread: the ask is filed on the thread's anchor thread, carries
// payload.inbox_thread_id, and supersedes the thread's open proposal.
// A client-supplied inbox_thread_id that names no thread is dropped.
func bindInboxThreadForAskTx(ctx context.Context, tx *accessTx, body, payload map[string]any) error {
	candidate := strings.TrimSpace(anyStringValue(payload["inbox_thread_id"]))
	delete(payload, "inbox_thread_id")
	if candidate == "" {
		candidate = strings.TrimSpace(anyStringValue(body["thread_id"]))
	}
	candidate = strings.TrimPrefix(candidate, "thread:")
	if candidate == "" {
		return nil
	}
	var anchor, open, subject string
	err := tx.QueryRowContext(ctx, `SELECT anchor_thread_id,open_proposal_event_id,subject_ref FROM inbox_thread_state WHERE thread_id=?`, candidate).Scan(&anchor, &open, &subject)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	payload["inbox_thread_id"] = candidate
	if anchor != "" {
		body["thread_id"] = anchor
	}
	if open != "" && strings.TrimSpace(anyStringValue(payload["supersedes"])) == "" {
		payload["supersedes"] = "event:" + open
	}
	if strings.TrimSpace(anyStringValue(payload["subject_ref"])) == "" && subject != "" {
		payload["subject_ref"] = subject
	}
	return nil
}

type InboxSettings struct {
	DefaultRecipientActorID string
	UpdatedBy               string
	UpdatedAt               string
}

func (s *Store) GetInboxSettings(ctx context.Context) (InboxSettings, error) {
	var v InboxSettings
	err := s.db.QueryRowContext(ctx, `SELECT default_recipient_actor_id,updated_by,updated_at FROM workspace_inbox_settings WHERE singleton_id=1`).Scan(&v.DefaultRecipientActorID, &v.UpdatedBy, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return InboxSettings{}, nil
	}
	return v, err
}

func (s *Store) PutInboxSettings(ctx context.Context, actor, recipient string) (InboxSettings, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `INSERT INTO workspace_inbox_settings(singleton_id,default_recipient_actor_id,updated_by,updated_at) VALUES(1,?,?,?)
		ON CONFLICT(singleton_id) DO UPDATE SET default_recipient_actor_id=excluded.default_recipient_actor_id,updated_by=excluded.updated_by,updated_at=excluded.updated_at`, recipient, actor, now)
	if err != nil {
		return InboxSettings{}, err
	}
	return InboxSettings{DefaultRecipientActorID: recipient, UpdatedBy: actor, UpdatedAt: now}, nil
}
