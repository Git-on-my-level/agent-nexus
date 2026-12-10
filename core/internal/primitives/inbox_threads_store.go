// Threaded inbox reads over the inbox_thread_state projection (migration 169).
// Every statement is an indexed seek with a LIMIT. Visibility follows the
// canonical scoped relations: a thread is visible only when its anchor event
// and anchor thread are visible to the reader, the anchor thread is not
// another owner's private thread (pm_actor_id), and a recipient-private ask
// is addressed to the reader. The filter runs before LIMIT so hidden rows
// never fill a page or a count.

package primitives

import (
	contractenums "agent-nexus-contracts-go-client/enums"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidInboxThread = errors.New("invalid inbox thread request")

func inboxThreadInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInboxThread, fmt.Sprintf(format, args...))
}

// InboxThreadCountCap bounds every mailbox count.
const InboxThreadCountCap = 1000

// inboxThreadScanCap bounds the candidate window a text query or filter scans.
const inboxThreadScanCap = 1000

// InboxUnsnoozeBatch bounds the auto-unsnooze write on read.
const InboxUnsnoozeBatch = 100

var InboxMailboxes = []string{"inbox", "waiting", "snoozed", "done"}

type InboxThreadState struct {
	ThreadID              string
	Mailbox               string
	Turn                  string
	Subject               string
	SubjectRef            string
	SpawnedFromThreadID   string
	OwnerAgentActorID     string
	Participants          []string
	Priority              string
	DecideBy              string
	SnoozedUntil          string
	ResolvedAt            string
	ResolvedBy            string
	Unread                bool
	TurnCount             int
	OpenProposalEventID   string
	OpenInboxItemID       string
	LastActivityAt        string
	LastActorID           string
	LastPreview           string
	SummaryText           string
	CreatedAt             string
	AnchorEventID         string
	AnchorThreadID        string
	RecipientActorID      string
	LatestProposalEventID string
	BlocksCount           int
}

type InboxThreadListFilter struct {
	ReaderActorID string
	Mailbox       string
	Query         string
	Filter        string
	SubjectRef    string
	Limit         int
	Cursor        string
}

const inboxStatePrefix = `s.thread_id,s.mailbox,s.turn,s.subject,s.subject_ref,s.spawned_from_thread_id,s.owner_agent_actor_id,
	s.participants_json,s.priority,s.decide_by,s.snoozed_until,s.resolved_at,s.resolved_by,s.unread_for_human,s.turn_count,
	s.open_proposal_event_id,s.open_inbox_item_id,s.last_activity_at,s.last_actor_id,`

const inboxStateSuffix = `,s.summary_text,s.created_at,s.anchor_event_id,s.anchor_thread_id,s.recipient_actor_id,s.latest_proposal_event_id,`

const inboxThreadColumns = inboxStatePrefix + `CASE WHEN EXISTS (
		SELECT 1 FROM inbox_thread_entries e
		WHERE e.thread_id=s.thread_id AND e.kind IN ('message','proposal')
	) AND NOT EXISTS (
		SELECT 1 FROM (
			SELECT e.event_id FROM inbox_thread_entries e
			WHERE e.thread_id=s.thread_id AND e.kind IN ('message','proposal')
			ORDER BY e.ts DESC, e.event_id DESC LIMIT 1
		) latest JOIN events ev ON ev.id=latest.event_id
	) THEN '' ELSE s.last_preview END AS last_preview` + inboxStateSuffix + `COALESCE((SELECT b.blocks_count FROM brief_asks b WHERE b.ask_id=s.open_proposal_event_id AND s.open_proposal_event_id<>''),0) AS blocks_count`

const inboxThreadOuterColumns = `c.thread_id,c.mailbox,c.turn,c.subject,c.subject_ref,c.spawned_from_thread_id,c.owner_agent_actor_id,
	c.participants_json,c.priority,c.decide_by,c.snoozed_until,c.resolved_at,c.resolved_by,c.unread_for_human,c.turn_count,
	c.open_proposal_event_id,c.open_inbox_item_id,c.last_activity_at,c.last_actor_id,c.last_preview,c.summary_text,c.created_at,
	c.anchor_event_id,c.anchor_thread_id,c.recipient_actor_id,c.latest_proposal_event_id,c.blocks_count`

// inboxThreadVisibleJoin requires the anchor event and anchor thread through
// the scoped relations; a missing or hidden anchor is not public.
const inboxThreadVisibleJoin = ` CROSS JOIN events inbox_anchor_event ON inbox_anchor_event.id=s.anchor_event_id
	JOIN threads inbox_anchor_thread ON inbox_anchor_thread.id=s.anchor_thread_id`

func inboxThreadVisibleWhere(reader string) (string, []any) {
	reader = stripActor(reader)
	return `(s.recipient_actor_id='' OR s.recipient_actor_id IN (?,'actor:'||?))
	AND COALESCE(json_extract(inbox_anchor_thread.body_json,'$.pm_actor_id'),'') IN ('',?,'actor:'||?)`, []any{reader, reader, reader, reader}
}

// inboxThreadReadableWhere permits the addressed recipient, the current owning
// agent, or an agent that requested a proposal on the thread to read the
// thread detail and reply (for example, on an answer wake for a recipient-
// addressed ask). List and count views remain restricted to
// inboxThreadVisibleWhere, and private-owner (pm_actor_id) and scoped anchor
// checks still apply unconditionally.
func inboxThreadReadableWhere(reader string) (string, []any) {
	reader = stripActor(reader)
	return `(s.recipient_actor_id='' OR s.recipient_actor_id IN (?,'actor:'||?)
		OR (s.owner_agent_actor_id<>'' AND s.owner_agent_actor_id IN (?,'actor:'||?))
		OR EXISTS(SELECT 1 FROM inbox_thread_entries req_en
			CROSS JOIN events req_ev ON req_ev.id=req_en.event_id
			WHERE req_en.thread_id=s.thread_id AND req_en.kind='proposal'
				AND (req_ev.actor_id IN (?,'actor:'||?)
					OR COALESCE(json_extract(req_ev.payload_json,'$.payload.requester_actor_id'),'') IN (?,'actor:'||?))))
	AND COALESCE(json_extract(inbox_anchor_thread.body_json,'$.pm_actor_id'),'') IN ('',?,'actor:'||?)`,
		[]any{reader, reader, reader, reader, reader, reader, reader, reader, reader, reader}
}

func scanInboxThreadState(row interface{ Scan(...any) error }) (InboxThreadState, error) {
	var v InboxThreadState
	var participants string
	var unread int
	err := row.Scan(&v.ThreadID, &v.Mailbox, &v.Turn, &v.Subject, &v.SubjectRef, &v.SpawnedFromThreadID, &v.OwnerAgentActorID,
		&participants, &v.Priority, &v.DecideBy, &v.SnoozedUntil, &v.ResolvedAt, &v.ResolvedBy, &unread, &v.TurnCount,
		&v.OpenProposalEventID, &v.OpenInboxItemID, &v.LastActivityAt, &v.LastActorID, &v.LastPreview, &v.SummaryText, &v.CreatedAt,
		&v.AnchorEventID, &v.AnchorThreadID, &v.RecipientActorID, &v.LatestProposalEventID, &v.BlocksCount)
	if err != nil {
		return v, err
	}
	v.Unread = unread != 0
	_ = json.Unmarshal([]byte(participants), &v.Participants)
	return v, nil
}

// inboxSegment is one index-ordered range of a mailbox page. The inbox
// mailbox reads dated threads first (decide_by, priority, recency), then
// undated threads by priority p0..p3 and unprioritized, each by recency.
// Other mailboxes read one recency range. Each segment is served in index
// order by idx_inbox_thread_state_mailbox, idx_inbox_thread_state_mailbox_chrono,
// or idx_inbox_thread_state_recent.
type inboxSegment struct {
	where string
	args  []any
	order string
	dated bool
	// chrono orders the unprioritized segment by rtrim(last_activity_at,'Z'),
	// the same key as proposed rulings, so a fractional timestamp in a second
	// sorts after the exact second instead of before it.
	chrono bool
}

// The final inbox segment and proposed rulings share this key. RFC3339Nano
// drops a zero fraction, and the trailing Z would otherwise sort an earlier
// exact second after every later fraction in that second.
const inboxFinalRecencyOrder = `rtrim(s.last_activity_at,'Z') DESC, s.thread_id ASC`

const inboxFinalRecencyAfter = `(rtrim(s.last_activity_at,'Z')<rtrim(?,'Z') OR (rtrim(s.last_activity_at,'Z')=rtrim(?,'Z') AND s.thread_id>?))`

func inboxSegments(mailbox string) []inboxSegment {
	if mailbox != "inbox" {
		return []inboxSegment{{order: "s.last_activity_at DESC, s.thread_id ASC"}}
	}
	segments := []inboxSegment{{where: "s.decide_by<>''", order: "s.decide_by ASC, s.priority ASC, s.last_activity_at DESC, s.thread_id ASC", dated: true}}
	// Priorities are normalized to p0..p3 or empty on write.
	for _, p := range append(append([]string{}, contractenums.PriorityValues...), "") {
		seg := inboxSegment{where: "s.decide_by='' AND s.priority=?", args: []any{p}, order: "s.last_activity_at DESC, s.thread_id ASC"}
		if p == "" {
			seg.order, seg.chrono = inboxFinalRecencyOrder, true
		}
		segments = append(segments, seg)
	}
	return segments
}

type inboxCursor struct {
	Segment  int    `json:"s"`
	DecideBy string `json:"d,omitempty"`
	Priority string `json:"p,omitempty"`
	Last     string `json:"l"`
	ThreadID string `json:"t"`
}

func encodeInboxCursor(c inboxCursor) string {
	raw, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeInboxCursor(raw string) (inboxCursor, error) {
	var c inboxCursor
	if strings.TrimSpace(raw) == "" {
		return c, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || json.Unmarshal(decoded, &c) != nil || c.Segment < 0 || c.ThreadID == "" {
		return inboxCursor{}, inboxThreadInvalid("cursor is invalid")
	}
	return c, nil
}

func normalizeInboxMailbox(mailbox string) (string, error) {
	mailbox = strings.TrimSpace(mailbox)
	if mailbox == "" {
		return "inbox", nil
	}
	for _, m := range InboxMailboxes {
		if m == mailbox {
			return m, nil
		}
	}
	return "", inboxThreadInvalid("mailbox must be inbox, waiting, snoozed or done")
}

// ListInboxThreads returns one page and the cursor for the next. Each segment
// is one bounded seek; a text query or filter scans at most inboxThreadScanCap
// candidates per segment.
func (s *Store) ListInboxThreads(ctx context.Context, f InboxThreadListFilter) ([]InboxThreadState, string, error) {
	mailbox, err := normalizeInboxMailbox(f.Mailbox)
	if err != nil {
		return nil, "", err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	switch f.Filter {
	case "", "unread", "proposal", "blocked":
	default:
		return nil, "", inboxThreadInvalid("filter must be unread, proposal or blocked")
	}
	cursor, err := decodeInboxCursor(f.Cursor)
	if err != nil {
		return nil, "", err
	}
	segments := inboxSegments(mailbox)
	if cursor.Segment >= len(segments) {
		return nil, "", inboxThreadInvalid("cursor is invalid")
	}
	out := []InboxThreadState{}
	from := []int{}
	for i := cursor.Segment; i < len(segments) && len(out) <= limit; i++ {
		var after *inboxCursor
		if i == cursor.Segment && cursor.ThreadID != "" {
			after = &cursor
		}
		rows, err := s.listInboxSegment(ctx, f, mailbox, segments[i], after, limit+1-len(out))
		if err != nil {
			return nil, "", err
		}
		for _, row := range rows {
			out = append(out, row)
			from = append(from, i)
		}
	}
	if len(out) <= limit {
		return out, "", nil
	}
	last := out[limit-1]
	next := inboxCursor{Segment: from[limit-1], DecideBy: last.DecideBy, Priority: last.Priority, Last: last.LastActivityAt, ThreadID: last.ThreadID}
	return out[:limit], encodeInboxCursor(next), nil
}

func (s *Store) listInboxSegment(ctx context.Context, f InboxThreadListFilter, mailbox string, seg inboxSegment, after *inboxCursor, limit int) ([]InboxThreadState, error) {
	visible, visibleArgs := inboxThreadVisibleWhere(f.ReaderActorID)
	where := []string{"s.mailbox=?"}
	args := []any{mailbox}
	if seg.where != "" {
		where = append(where, seg.where)
		args = append(args, seg.args...)
	}
	if ref := strings.TrimSpace(f.SubjectRef); ref != "" {
		where = append(where, "s.subject_ref=?")
		args = append(args, ref)
	}
	if after != nil {
		if seg.dated {
			where = append(where, `(s.decide_by>? OR (s.decide_by=? AND (s.priority>? OR (s.priority=? AND (s.last_activity_at<? OR (s.last_activity_at=? AND s.thread_id>?))))))`)
			args = append(args, after.DecideBy, after.DecideBy, after.Priority, after.Priority, after.Last, after.Last, after.ThreadID)
		} else if seg.chrono {
			where = append(where, inboxFinalRecencyAfter)
			args = append(args, after.Last, after.Last, after.ThreadID)
		} else {
			where = append(where, `(s.last_activity_at<? OR (s.last_activity_at=? AND s.thread_id>?))`)
			args = append(args, after.Last, after.Last, after.ThreadID)
		}
	}
	where = append(where, visible)
	args = append(args, visibleArgs...)
	index := "idx_inbox_thread_state_mailbox"
	if seg.chrono {
		index = "idx_inbox_thread_state_mailbox_chrono"
	} else if !seg.dated && seg.where == "" {
		index = "idx_inbox_thread_state_recent"
	}
	inner := `SELECT ` + inboxThreadColumns + ` FROM inbox_thread_state s INDEXED BY ` + index + inboxThreadVisibleJoin +
		` WHERE ` + strings.Join(where, " AND ") + ` ORDER BY ` + seg.order + ` LIMIT ?`
	query := inner
	post, postArgs := inboxThreadPostFilter(f)
	if post == "" {
		args = append(args, limit)
	} else {
		// Scan a bounded candidate window, then match within it.
		args = append(args, inboxThreadScanCap)
		query = `SELECT ` + inboxThreadOuterColumns + ` FROM (` + inner + `) c WHERE ` + post +
			` ORDER BY ` + strings.ReplaceAll(seg.order, "s.", "c.") + ` LIMIT ?`
		args = append(args, postArgs...)
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxThreadState{}
	for rows.Next() {
		v, err := scanInboxThreadState(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func inboxThreadPostFilter(f InboxThreadListFilter) (string, []any) {
	var parts []string
	var args []any
	switch f.Filter {
	case "unread":
		parts = append(parts, "c.unread_for_human=1")
	case "proposal":
		parts = append(parts, "c.open_proposal_event_id<>''")
	case "blocked":
		parts = append(parts, "c.blocks_count>0")
	}
	if q := strings.ToLower(strings.TrimSpace(f.Query)); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		parts = append(parts, `(lower(c.subject) LIKE ? ESCAPE '\' OR lower(c.last_preview) LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	return strings.Join(parts, " AND "), args
}

// InboxWaitingOwnerCap bounds the distinct waiting-thread owners whose
// liveness a list page checks for counts.waiting_active.
const InboxWaitingOwnerCap = 100

// CountInboxThreads counts visible threads per mailbox, each capped at
// InboxThreadCountCap. The waiting count is grouped by owner agent in the same
// capped scan, returning at most InboxWaitingOwnerCap owners (busiest first) so
// the caller can count waiting threads whose agent is working.
func (s *Store) CountInboxThreads(ctx context.Context, reader string) (map[string]int, map[string]int, error) {
	visible, visibleArgs := inboxThreadVisibleWhere(reader)
	counts := map[string]int{}
	// Three independently capped index ranges share one authorized statement.
	args := append(append([]any{}, visibleArgs...), InboxThreadCountCap)
	totals, err := s.db.QueryContext(ctx, `WITH boxes(mailbox) AS (VALUES ('inbox'),('snoozed'),('done'))
 SELECT mailbox,(SELECT COUNT(*) FROM (SELECT 1 FROM inbox_thread_state s INDEXED BY idx_inbox_thread_state_recent`+inboxThreadVisibleJoin+`
 WHERE s.mailbox=boxes.mailbox AND `+visible+` LIMIT ?)) FROM boxes`, args...)
	if err != nil {
		return nil, nil, err
	}
	for totals.Next() {
		var mailbox string
		var n int
		if err := totals.Scan(&mailbox, &n); err != nil {
			totals.Close()
			return nil, nil, err
		}
		counts[mailbox] = n
	}
	if err := totals.Err(); err != nil {
		totals.Close()
		return nil, nil, err
	}
	totals.Close()
	args = append([]any{}, visibleArgs...)
	args = append(args, InboxThreadCountCap)
	rows, err := s.db.QueryContext(ctx, `SELECT w.owner,COUNT(*) AS n FROM (SELECT s.owner_agent_actor_id AS owner FROM inbox_thread_state s INDEXED BY idx_inbox_thread_state_recent`+inboxThreadVisibleJoin+`
		WHERE s.mailbox='waiting' AND `+visible+` LIMIT ?) w GROUP BY w.owner ORDER BY n DESC, w.owner`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	owners := map[string]int{}
	for rows.Next() {
		var owner string
		var n int
		if err := rows.Scan(&owner, &n); err != nil {
			return nil, nil, err
		}
		counts["waiting"] += n
		if owner != "" && len(owners) < InboxWaitingOwnerCap {
			owners[owner] = n
		}
	}
	return counts, owners, rows.Err()
}

// UnsnoozeDueInboxThreads returns at most InboxUnsnoozeBatch expired snoozes
// to the inbox. It is one indexed range on idx_inbox_thread_state_snooze.
func (s *Store) UnsnoozeDueInboxThreads(ctx context.Context, now time.Time) (int64, error) {
	at := now.UTC().Format(time.RFC3339)
	// Probe first so an ordinary read never takes the write lock.
	var due int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM inbox_thread_state INDEXED BY idx_inbox_thread_state_snooze
		WHERE mailbox='snoozed' AND snoozed_until<>'' AND snoozed_until<=? LIMIT 1)`, at).Scan(&due)
	if err != nil || due == 0 {
		return 0, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE inbox_thread_state SET mailbox='inbox',turn='needs_human',unread_for_human=1,snoozed_until=''
		WHERE thread_id IN (SELECT thread_id FROM inbox_thread_state INDEXED BY idx_inbox_thread_state_snooze
		WHERE mailbox='snoozed' AND snoozed_until<>'' AND snoozed_until<=? LIMIT ?)`, at, InboxUnsnoozeBatch)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// GetInboxThread returns one visible thread or ErrNotFound. It accepts a
// thread id (with or without thread:), a thread handle, or a legacy inbox
// item / ask event id so redirected /decide/{id} links land on the thread.
func (s *Store) GetInboxThread(ctx context.Context, threadID, reader string) (InboxThreadState, error) {
	visible, visibleArgs := inboxThreadVisibleWhere(reader)
	return s.getInboxThread(ctx, threadID, visible, visibleArgs)
}

// GetInboxThreadReadable returns one thread readable by reader (the addressed
// recipient, the current owning agent, or a proposal requester on the thread).
func (s *Store) GetInboxThreadReadable(ctx context.Context, threadID, reader string) (InboxThreadState, error) {
	visible, visibleArgs := inboxThreadReadableWhere(reader)
	return s.getInboxThread(ctx, threadID, visible, visibleArgs)
}

func (s *Store) getInboxThread(ctx context.Context, threadID, visible string, visibleArgs []any) (InboxThreadState, error) {
	raw := strings.TrimSpace(threadID)
	id := strings.TrimPrefix(raw, "thread:")
	if id == "" {
		return InboxThreadState{}, ErrNotFound
	}
	lookup := func(tid string) (InboxThreadState, error) {
		row := s.db.QueryRowContext(ctx, `SELECT `+inboxThreadColumns+` FROM inbox_thread_state s`+inboxThreadVisibleJoin+`
			WHERE s.thread_id=? AND `+visible, append([]any{tid}, visibleArgs...)...)
		return scanInboxThreadState(row)
	}
	v, err := lookup(id)
	if !errors.Is(err, sql.ErrNoRows) {
		return v, err
	}
	// Resolve legacy inbox:<item_id>, event:<ask_id>, or thread handle via O(1) indexed seeks.
	resolved := ""
	eventKey := strings.TrimPrefix(raw, "event:")
	if strings.HasPrefix(raw, "inbox:") {
		var askID string
		if err2 := s.db.QueryRowContext(ctx, `SELECT ask_id FROM brief_asks WHERE inbox_item_id=? LIMIT 1`, raw).Scan(&askID); err2 == nil && askID != "" {
			eventKey = askID
		} else if idx := strings.LastIndex(raw, ":"); idx >= 0 && idx+1 < len(raw) {
			eventKey = raw[idx+1:]
		}
	}
	if eventKey != "" {
		_ = s.db.QueryRowContext(ctx, `SELECT thread_id FROM inbox_thread_entries WHERE event_id=? LIMIT 1`, eventKey).Scan(&resolved)
	}
	if resolved == "" {
		_ = s.db.QueryRowContext(ctx, `SELECT id FROM threads WHERE handle=? LIMIT 1`, id).Scan(&resolved)
	}
	if resolved != "" && resolved != id {
		v, err = lookup(resolved)
		if !errors.Is(err, sql.ErrNoRows) {
			return v, err
		}
	}
	return InboxThreadState{}, ErrNotFound
}

type InboxThreadLink struct {
	ThreadID string
	Subject  string
	Mailbox  string
}

// ListInboxThreadLinks returns visible children of parent (by
// idx_inbox_thread_state_parent) or siblings about subjectRef (by
// idx_inbox_thread_state_subject), newest first, excluding one thread.
func (s *Store) ListInboxThreadLinks(ctx context.Context, reader, parent, subjectRef, exclude string, limit int) ([]InboxThreadLink, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	visible, visibleArgs := inboxThreadVisibleWhere(reader)
	var query string
	var args []any
	switch {
	case parent != "":
		query = `SELECT s.thread_id,s.subject,s.mailbox FROM inbox_thread_state s INDEXED BY idx_inbox_thread_state_parent` + inboxThreadVisibleJoin + `
			WHERE s.spawned_from_thread_id=? AND s.thread_id<>? AND ` + visible + ` LIMIT ?`
		args = []any{parent, exclude}
	case subjectRef != "":
		query = `SELECT s.thread_id,s.subject,s.mailbox FROM inbox_thread_state s INDEXED BY idx_inbox_thread_state_subject` + inboxThreadVisibleJoin + `
			WHERE s.subject_ref=? AND s.thread_id<>? AND ` + visible + ` ORDER BY s.last_activity_at DESC LIMIT ?`
		args = []any{subjectRef, exclude}
	default:
		return nil, nil
	}
	args = append(args, visibleArgs...)
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxThreadLink{}
	for rows.Next() {
		var l InboxThreadLink
		if err := rows.Scan(&l.ThreadID, &l.Subject, &l.Mailbox); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
