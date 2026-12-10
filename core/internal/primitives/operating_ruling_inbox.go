package primitives

// Operating-ruling reads for the threaded Inbox. A proposed ruling is shown
// as a virtual "ruling:<id>" thread, so these reads mirror the visibility
// rule of OperatingRulingPage: a ruling made from an ask is readable only by
// readers of that ask, and the scoped standing_rulings relation withholds
// rulings whose text names records the reader cannot see.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	contractenums "agent-nexus-contracts-go-client/enums"
	"agent-nexus-core/internal/askmatcher"
)

const operatingRulingVisible = `(source_ask_id='' OR EXISTS(SELECT 1 FROM events e WHERE e.id=source_ask_id))`

// GetOperatingRulingByID returns one visible ruling in any status, or
// ErrNotFound when it is absent or withheld from the reader.
func (s *Store) GetOperatingRulingByID(ctx context.Context, rulingID string) (OperatingRuling, error) {
	if !ValidOperatingRulingID(rulingID) {
		return OperatingRuling{}, ErrNotFound
	}
	ctx, closeRead, err := s.BeginResourceRead(ctx)
	if err != nil {
		return OperatingRuling{}, err
	}
	defer closeRead()
	rulings, err := s.readOperatingRulings(ctx, `WHERE ruling_id=? AND `+operatingRulingVisible, rulingID)
	if err != nil {
		return OperatingRuling{}, err
	}
	if len(rulings) == 0 {
		return OperatingRuling{}, ErrNotFound
	}
	return rulings[0], nil
}

// GetWithdrawnOperatingRuling returns the newest archived copy of a proposal
// the given actor withdrew. Only the withdrawer's own archive rows count, as
// in WithdrawOperatingRulingsAudited, so the archive is never an oracle over
// rulings the reader cannot see.
func (s *Store) GetWithdrawnOperatingRuling(ctx context.Context, rulingID, actorID string) (OperatingRuling, error) {
	if !ValidOperatingRulingID(rulingID) || strings.TrimSpace(actorID) == "" {
		return OperatingRuling{}, ErrNotFound
	}
	ctx, closeRead, err := s.BeginResourceRead(ctx)
	if err != nil {
		return OperatingRuling{}, err
	}
	defer closeRead()
	var by, at, record string
	err = s.db.QueryRowContext(ctx, `SELECT withdrawn_by,withdrawn_at,record_json FROM standing_ruling_withdrawals WHERE ruling_id=? AND withdrawn_by=? ORDER BY withdrawn_at DESC LIMIT 1`, rulingID, actorID).Scan(&by, &at, &record)
	if errors.Is(err, sql.ErrNoRows) {
		return OperatingRuling{}, ErrNotFound
	}
	if err != nil {
		return OperatingRuling{}, err
	}
	var saved struct {
		Question    string                    `json:"question"`
		Scope       string                    `json:"scope"`
		Topic       string                    `json:"topic"`
		Body        string                    `json:"body"`
		SourceQuote string                    `json:"source_quote"`
		Source      string                    `json:"source"`
		Aliases     []string                  `json:"aliases"`
		CreatedBy   string                    `json:"created_by"`
		CreatedAt   string                    `json:"created_at"`
		SourceAskID string                    `json:"source_ask_id"`
		Relations   []OperatingRulingRelation `json:"relations"`
		Matcher     *askmatcher.Spec          `json:"matcher"`
	}
	if err := json.Unmarshal([]byte(record), &saved); err != nil {
		return OperatingRuling{}, ErrNotFound
	}
	if saved.SourceAskID != "" {
		var visible int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM events e WHERE e.id=?`, saved.SourceAskID).Scan(&visible); err != nil {
			return OperatingRuling{}, err
		}
		if visible == 0 {
			return OperatingRuling{}, ErrNotFound
		}
	}
	return OperatingRuling{
		OperatingRulingProposal: OperatingRulingProposal{
			RulingID: rulingID, Scope: saved.Scope, Topic: saved.Topic, Title: saved.Question, Body: saved.Body,
			SourceQuote: saved.SourceQuote, Source: saved.Source, Aliases: saved.Aliases,
			Relations: saved.Relations, Matcher: saved.Matcher,
		},
		CreatedBy: saved.CreatedBy, CreatedAt: saved.CreatedAt, Status: "withdrawn", DecidedBy: by, DecidedAt: at,
	}, nil
}

// proposedOperatingRulingIDs seeks the newest proposals by the index
// migration 152 created, bounded by limit (at most InboxThreadCountCap).
func (s *Store) proposedOperatingRulingIDs(ctx context.Context, limit int) (string, error) {
	if limit <= 0 || limit > InboxThreadCountCap {
		limit = InboxThreadCountCap
	}
	ids, err := s.operatingRulingPositions(ctx, `WHERE status='proposed' ORDER BY rtrim(created_at,'Z') DESC,ruling_id LIMIT ?`, limit)
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(ids)
	return string(raw), nil
}

// ListProposedOperatingRulings returns the newest visible proposals, newest
// first. The candidate window is bounded before the visibility check.
func (s *Store) ListProposedOperatingRulings(ctx context.Context, limit int) ([]OperatingRuling, error) {
	ctx, closeRead, err := s.BeginResourceRead(ctx)
	if err != nil {
		return nil, err
	}
	defer closeRead()
	ids, err := s.proposedOperatingRulingIDs(ctx, limit)
	if err != nil {
		return nil, err
	}
	return s.readOperatingRulings(ctx, `WHERE ruling_id IN (SELECT value FROM json_each(?)) AND status='proposed' AND `+operatingRulingVisible+` ORDER BY rtrim(created_at,'Z') DESC,ruling_id`, ids)
}

// CountProposedOperatingRulings counts visible proposals, capped at
// InboxThreadCountCap.
func (s *Store) CountProposedOperatingRulings(ctx context.Context) (int, error) {
	ctx, closeRead, err := s.BeginResourceRead(ctx)
	if err != nil {
		return 0, err
	}
	defer closeRead()
	ids, err := s.proposedOperatingRulingIDs(ctx, InboxThreadCountCap)
	if err != nil {
		return 0, err
	}
	var n int
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM standing_rulings WHERE ruling_id IN (SELECT value FROM json_each(?)) AND status='proposed' AND `+operatingRulingVisible, ids).Scan(&n)
	return n, err
}

// InboxCursorPosition is where an inbox-mailbox list cursor points. Final
// is true in the last (undated, unprioritized) segment, where items that
// are not inbox_thread_state rows are merged by recency.
type InboxCursorPosition struct {
	Set, Final             bool
	LastActivityAt, Thread string
}

func inboxFinalSegment() int { return len(contractenums.PriorityValues) + 1 }

// DecodeInboxCursorPosition reads a cursor ListInboxThreads accepts.
func DecodeInboxCursorPosition(raw string) (InboxCursorPosition, error) {
	c, err := decodeInboxCursor(raw)
	if err != nil || c.ThreadID == "" {
		return InboxCursorPosition{}, err
	}
	return InboxCursorPosition{Set: true, Final: c.Segment == inboxFinalSegment(), LastActivityAt: c.Last, Thread: c.ThreadID}, nil
}

// InboxSegmentOf is the inbox-mailbox list segment that holds st.
func InboxSegmentOf(st InboxThreadState) int {
	if st.DecideBy != "" {
		return 0
	}
	for i, p := range contractenums.PriorityValues {
		if st.Priority == p {
			return i + 1
		}
	}
	return inboxFinalSegment()
}

// IsFinalInboxSegment reports whether st sorts in the last inbox segment.
func IsFinalInboxSegment(st InboxThreadState) bool { return InboxSegmentOf(st) == inboxFinalSegment() }

// EncodeInboxCursorAfter is the inbox-mailbox cursor that resumes after st.
func EncodeInboxCursorAfter(st InboxThreadState) string {
	return encodeInboxCursor(inboxCursor{Segment: InboxSegmentOf(st), DecideBy: st.DecideBy, Priority: st.Priority, Last: st.LastActivityAt, ThreadID: st.ThreadID})
}

// EncodeInboxMailboxCursorAfter resumes a list of mailbox after st. Waiting,
// snoozed and done are one recency segment; the inbox mailbox uses st's segment.
func EncodeInboxMailboxCursorAfter(mailbox string, st InboxThreadState) string {
	if m := strings.TrimSpace(mailbox); m != "" && m != "inbox" {
		return encodeInboxCursor(inboxCursor{Segment: 0, Last: st.LastActivityAt, ThreadID: st.ThreadID})
	}
	return EncodeInboxCursorAfter(st)
}
