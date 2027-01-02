package desk

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"slices"
	"time"
)

type scope struct {
	*SQLiteStore
	w     WorkspaceID
	h     Human
	human bool
}

func (s *SQLiteStore) In(w WorkspaceID) Scope { return &scope{SQLiteStore: s, w: w} }
func (s *SQLiteStore) ForHuman(id HumanID, ws []WorkspaceID) Scope {
	ws = slices.Clone(ws)
	slices.Sort(ws)
	ws = slices.Compact(ws)
	h := &scope{SQLiteStore: s, h: Human{id, ws}, human: true}
	if len(ws) == 1 {
		h.w = ws[0]
	}
	return h
}
func (s *scope) agent() bool { return !s.human && s.w != "" }
func (s *scope) allows(w WorkspaceID) bool {
	return s.agent() && s.w == w || s.h.ID != "" && s.h.allows(w)
}

// Agents returns a bounded roster for a single authorized workspace.
// Never combine recipients across workspaces in the account-wide inbox.
func (s *scope) Agents(ctx context.Context) ([]Agent, error) {
	if !s.human || !s.allows(s.w) {
		return nil, Forbidden
	}
	rows, err := s.db.QueryContext(ctx, "SELECT agent_id FROM desk_agents WHERE workspace_id=? ORDER BY agent_id LIMIT 100", s.w)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var agents []Agent
	for rows.Next() {
		a := Agent{Workspace: s.w}
		if err := rows.Scan(&a.ID); err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	return agents, rows.Err()
}

func (s *scope) Find(ctx context.Context, id AgentID, key string) (r Receipt, err error) {
	if !s.agent() {
		return r, Forbidden
	}
	r.Workspace = s.w
	err = s.db.QueryRowContext(ctx, "SELECT thread_id FROM desk_asks WHERE workspace_id=? AND agent_id=? AND key=? AND tell=0", s.w, id, key).Scan(&r.ID)
	r.AskID = AskID(r.ID)
	return
}

type OpenAsk struct {
	AskID          AskID      `json:"ask_id"`
	ThreadID       ThreadID   `json:"thread_id"`
	AgentID        AgentID    `json:"agent_id"`
	SubjectRef     SubjectRef `json:"subject_ref"`
	Title          string     `json:"title"`
	Turn           string     `json:"turn"`
	Mailbox        Mailbox    `json:"mailbox"`
	Expired        bool       `json:"expired"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	LastActivityAt time.Time  `json:"last_activity_at"`

	WorkspaceID       WorkspaceID `json:"workspace_id"`
	Priority          string      `json:"priority"`
	RecommendedOption string      `json:"recommended_option,omitempty"`
	OptionsCount      int         `json:"options_count"`
	InboxPath         string      `json:"inbox_path"`
}

type OpenAsksPage struct {
	WorkspaceID WorkspaceID `json:"workspace_id"`
	OpenCount   int         `json:"open_count"`
	Truncated   bool        `json:"truncated"`
	NextCursor  string      `json:"next_cursor,omitempty"`
	Asks        []OpenAsk   `json:"asks"`
}

const openAsksPageSize = 200

func (s *scope) OpenAsks(ctx context.Context, after string) (OpenAsksPage, error) {
	page := OpenAsksPage{WorkspaceID: s.w, Asks: []OpenAsk{}}
	if !s.agent() {
		return page, Forbidden
	}
	var c cursor
	if after != "" {
		b, err := base64.RawURLEncoding.DecodeString(after)
		if err != nil || json.Unmarshal(b, &c) != nil {
			return page, Invalid
		}
	}
	now := time.Now().UTC()
	tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	counts := map[Mailbox]int{}
	if err := addCounts(ctx, tx, []WorkspaceID{s.w}, now.UnixNano(), counts); err != nil {
		return page, err
	}
	page.OpenCount = counts["inbox"] + counts["waiting"] + counts["snoozed"]
	query := `SELECT t.thread_id,t.agent_id,t.turn,t.snoozed_until,t.last_activity_at,t.follow_up_pickup_due_at,t.follow_up_due_at,t.follow_up_picked_up_at,
		EXISTS(SELECT 1 FROM desk_answers d WHERE d.workspace_id=t.workspace_id AND d.thread_id=t.thread_id AND d.seq>t.answer_floor),q.ask
		FROM desk_threads t JOIN desk_asks q USING(workspace_id,thread_id)
		WHERE t.workspace_id=? AND q.tell=0 AND t.closed_at IS NULL `
	args := []any{s.w}
	if after != "" {
		query += `AND t.last_activity_at<=? AND (t.last_activity_at<? OR t.thread_id>?) `
		args = append(args, c.At, c.At, c.ID)
	}
	rows, err := tx.QueryContext(ctx, query+`ORDER BY t.last_activity_at DESC,t.thread_id LIMIT ?`, append(args, openAsksPageSize+1)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	type rowItem struct {
		ask    OpenAsk
		lastAt int64
	}
	var items []rowItem
	for rows.Next() {
		var tid ThreadID
		var aid AgentID
		var turn string
		var snooze, pickup, due, picked *int64
		var lastAt int64
		var hasAnswer bool
		var rawAsk []byte
		if err := rows.Scan(&tid, &aid, &turn, &snooze, &lastAt, &pickup, &due, &picked, &hasAnswer, &rawAsk); err != nil {
			return page, err
		}
		var q Ask
		if err := json.Unmarshal(rawAsk, &q); err != nil {
			return page, err
		}
		q.normalize()
		instant := func(n *int64) *time.Time {
			if n == nil {
				return nil
			}
			v := time.Unix(0, *n).UTC()
			return &v
		}
		t := Thread{
			Receipt: Receipt{ID: tid, AskID: AskID(tid)}, Agent: aid, Turn: turn, Ask: q,
			SnoozedUntil: instant(snooze), FollowUpPickupDueAt: instant(pickup),
			FollowUpDueAt: instant(due), FollowUpPickedUpAt: instant(picked),
			hasAnswer: hasAnswer,
		}
		t.refresh(now)
		items = append(items, rowItem{
			lastAt: lastAt,
			ask: OpenAsk{
				AskID:          AskID(tid),
				ThreadID:       tid,
				AgentID:        aid,
				SubjectRef:     q.Subject,
				Title:          q.Title,
				Turn:           turn,
				Mailbox:        t.Mailbox(now),
				Expired:        t.Expired,
				ExpiresAt:      q.ExpiresAt,
				LastActivityAt: time.Unix(0, lastAt).UTC(),

				WorkspaceID:       s.w,
				Priority:          askPriority,
				RecommendedOption: q.recommendedLabel(),
				OptionsCount:      len(q.Options),
				InboxPath:         inboxPath(s.w, tid),
			},
		})
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(items) > openAsksPageSize {
		items = items[:openAsksPageSize]
		last := items[len(items)-1]
		page.Truncated = true
		page.NextCursor = base64.RawURLEncoding.EncodeToString(pack(cursor{At: last.lastAt, ID: last.ask.ThreadID, W: s.w}))
	}
	for _, it := range items {
		page.Asks = append(page.Asks, it.ask)
	}
	return page, nil
}

func (s *scope) Count(ctx context.Context, id AgentID) (n int, err error) {
	if !s.agent() {
		return 0, Forbidden
	}
	err = s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT n FROM desk_counts
		WHERE workspace_id=? AND agent_id=? AND bucket='unanswered' AND node=0),0)`, s.w, id).Scan(&n)
	return
}

const projection = `SELECT thread_id,t.agent_id,version,turn,closed_at,snoozed_until,last,ask,tell,proposal_revision,follow_up_pickup_due_at,follow_up_due_at,follow_up_picked_up_at,follow_up_version,answer_floor,close_reason,
 EXISTS(SELECT 1 FROM desk_answers d WHERE d.workspace_id=t.workspace_id AND d.thread_id=t.thread_id AND d.seq>answer_floor),
 a.last_used_at,coalesce(a.webhook_url!='' AND a.webhook_disabled_at IS NULL AND a.webhook_failures=0,0)
 FROM desk_threads t JOIN desk_asks USING(workspace_id,thread_id)
 LEFT JOIN desk_agents a ON a.workspace_id=t.workspace_id AND a.agent_id=t.agent_id WHERE t.workspace_id=? `

func scan(row interface{ Scan(...any) error }, w WorkspaceID) (t Thread, err error) {
	var closed, snooze, pickup, due, picked, used *int64
	var last, ask []byte
	var tell bool
	t.Workspace = w
	err = row.Scan(&t.ID, &t.Agent, &t.Version, &t.Turn, &closed, &snooze, &last, &ask, &tell, &t.ProposalRevision, &pickup, &due, &picked, &t.followUpVersion, &t.answerFloor, &t.CloseReason, &t.hasAnswer, &used, &t.webhookOnline)
	if err != nil {
		return
	}
	if !tell {
		t.AskID = AskID(t.ID)
	}
	instant := func(n *int64) *time.Time {
		if n == nil {
			return nil
		}
		v := time.Unix(0, *n).UTC()
		return &v
	}
	t.FollowUpPickupDueAt, t.FollowUpDueAt, t.FollowUpPickedUpAt, t.lastUsed = instant(pickup), instant(due), instant(picked), instant(used)
	t.ClosedAt, t.SnoozedUntil = instant(closed), instant(snooze)
	if err = json.Unmarshal(last, &t.Last); err == nil {
		err = json.Unmarshal(ask, &t.Ask)
		t.Ask.normalize()
		t.SupportsReplies = t.Ask.SupportsReplies
		t.refresh(time.Now())
	}
	return
}

const (
	defaultTimelineLimit = 100
	maxTimelineLimit     = 500
)

func loadAnswers(ctx context.Context, tx *sql.Tx, w WorkspaceID, id ThreadID, detail bool, minDetailSeq int64, t *Thread) error {
	var (
		rows *sql.Rows
		err  error
	)
	if !detail {
		rows, err = tx.QueryContext(ctx, "SELECT seq,data FROM desk_answers WHERE workspace_id=? AND thread_id=? AND seq>? ORDER BY seq", w, id, t.answerFloor)
	} else if minDetailSeq > 0 {
		rows, err = tx.QueryContext(ctx, "SELECT seq,data FROM desk_answers WHERE workspace_id=? AND thread_id=? AND (seq>? OR seq>=?) ORDER BY seq", w, id, t.answerFloor, minDetailSeq)
	} else {
		rows, err = tx.QueryContext(ctx, "SELECT seq,data FROM desk_answers WHERE workspace_id=? AND thread_id=? ORDER BY seq", w, id)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		var seq int64
		if err = rows.Scan(&seq, &b); err != nil {
			return err
		}
		var a Answer
		if err = json.Unmarshal(b, &a); err != nil {
			return err
		}
		if a.ProposalRevision == 0 {
			a.ProposalRevision = 1
		}
		if detail {
			if t.decisions == nil {
				t.decisions = map[int64]Answer{}
			}
			t.decisions[seq] = a
		}
		if seq > t.answerFloor {
			t.Answers = append(t.Answers, a)
		}
	}
	return rows.Err()
}

func load(ctx context.Context, tx *sql.Tx, w WorkspaceID, id ThreadID, detail bool) (Thread, error) {
	t, err := scan(tx.QueryRowContext(ctx, projection+"AND thread_id=?", w, id), w)
	if err != nil {
		return t, err
	}
	if err := loadAnswers(ctx, tx, w, id, detail, 0, &t); err != nil {
		return t, err
	}
	if !detail {
		return t, nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT seq,data FROM desk_entries WHERE workspace_id=? AND thread_id=? ORDER BY seq", w, id)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		var seq int64
		if err = rows.Scan(&seq, &b); err != nil {
			return t, err
		}
		var e Entry
		if err = json.Unmarshal(b, &e); err != nil {
			return t, err
		}
		e.seq = seq
		t.Entries = append(t.Entries, e)
	}
	if err = rows.Err(); err != nil {
		return t, err
	}
	return t, nil
}
func (s *scope) Get(ctx context.Context, w WorkspaceID, id ThreadID) (Thread, error) {
	if !s.allows(w) {
		return Thread{}, Forbidden
	}
	tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Thread{}, err
	}
	defer tx.Rollback()
	t, err := load(ctx, tx, w, id, true)
	if err == nil {
		s.applySignal(&t)
	}
	return t, err
}
func (s *scope) Header(ctx context.Context, w WorkspaceID, id ThreadID) (Thread, error) {
	if !s.allows(w) {
		return Thread{}, Forbidden
	}
	tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Thread{}, err
	}
	defer tx.Rollback()
	t, err := scan(tx.QueryRowContext(ctx, projection+"AND thread_id=?", w, id), w)
	if err == nil {
		s.applySignal(&t)
	}
	return t, err
}
func (s *scope) GetTail(ctx context.Context, w WorkspaceID, id ThreadID, limit int, before int64) (Thread, error) {
	if !s.allows(w) {
		return Thread{}, Forbidden
	}
	if before < 0 {
		return Thread{}, Invalid
	}
	if limit <= 0 {
		limit = defaultTimelineLimit
	} else if limit > maxTimelineLimit {
		limit = maxTimelineLimit
	}
	tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Thread{}, err
	}
	defer tx.Rollback()
	t, err := scan(tx.QueryRowContext(ctx, projection+"AND thread_id=?", w, id), w)
	if err != nil {
		return t, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT seq,data FROM desk_entries
 WHERE workspace_id=? AND thread_id=? AND (?=0 OR seq<?)
 ORDER BY seq DESC LIMIT ?`, w, id, before, before, limit+1)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	var tail []Entry
	for rows.Next() {
		var b []byte
		var seq int64
		if err = rows.Scan(&seq, &b); err != nil {
			return t, err
		}
		if len(tail) == limit {
			t.entriesTruncated = true
			break
		}
		var e Entry
		if err = json.Unmarshal(b, &e); err != nil {
			return t, err
		}
		e.seq = seq
		tail = append(tail, e)
	}
	if err = rows.Err(); err != nil {
		return t, err
	}
	rows.Close()
	slices.Reverse(tail)
	// Always keep the opening proposal entry (seq 1) on the initial tail page.
	if before == 0 && (len(tail) == 0 || tail[0].seq != 1) {
		var b []byte
		var seq int64
		if err := tx.QueryRowContext(ctx, "SELECT seq,data FROM desk_entries WHERE workspace_id=? AND thread_id=? AND seq=1", w, id).Scan(&seq, &b); err == nil {
			var first Entry
			if err = json.Unmarshal(b, &first); err != nil {
				return t, err
			}
			first.seq = seq
			tail = append([]Entry{first}, tail...)
		} else if err != sql.ErrNoRows {
			return t, err
		}
	}
	var minDetailSeq int64
	for _, e := range tail {
		if e.seq > 1 {
			minDetailSeq = e.seq
			break
		}
	}
	if err := loadAnswers(ctx, tx, w, id, true, minDetailSeq, &t); err != nil {
		return t, err
	}
	t.Entries = tail
	s.applySignal(&t)
	return t, nil
}
func (s *scope) pollThread(ctx context.Context, tx *sql.Tx, w WorkspaceID, id ThreadID) (Thread, error) {
	t, err := scan(tx.QueryRowContext(ctx, projection+"AND thread_id=?", w, id), w)
	if err != nil {
		return t, err
	}
	if err := loadAnswers(ctx, tx, w, id, false, 0, &t); err != nil {
		return t, err
	}
	if t.ClosedAt == nil && t.Turn == "needs_agent" && t.followUpVersion > 0 {
		var b []byte
		var seq int64
		err := tx.QueryRowContext(ctx, "SELECT seq,data FROM desk_entries WHERE workspace_id=? AND thread_id=? AND seq=?", w, id, t.followUpVersion).Scan(&seq, &b)
		if err == nil {
			var e Entry
			if err = json.Unmarshal(b, &e); err != nil {
				return t, err
			}
			e.seq = seq
			t.Entries = []Entry{e}
		} else if err != sql.ErrNoRows {
			return t, err
		}
	}
	s.applySignal(&t)
	return t, nil
}

// Poll returns the caller's asks among ids. When none of them is one, waiting
// could never end, so it fails like Get does for the first id.
func (s *scope) Poll(ctx context.Context, a AgentID, ids []AskID, wait time.Duration) ([]Thread, error) {
	if !s.agent() {
		return nil, Forbidden
	}
	if len(ids) == 0 || len(ids) > 100 || wait < 0 || wait > 30*time.Second {
		return nil, Invalid
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		changed := s.Changed()
		tx, err := s.db.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, err
		}
		out := []Thread{}
		ready := false
		var missing error
		for _, id := range ids {
			t, err := s.pollThread(ctx, tx, s.w, ThreadID(id))
			if err == nil && t.Agent != a {
				err = Forbidden
			} else if err == nil && t.AskID == "" {
				err = sql.ErrNoRows
			}
			if err == sql.ErrNoRows || err == Forbidden {
				if missing == nil {
					missing = err
				}
				continue
			}
			if err != nil {
				_ = tx.Rollback()
				return nil, err
			}
			out = append(out, t)
			ready = ready || len(t.Answers) > 0 || t.ClosedAt != nil || t.followUpVersion > 0 || t.Expired
		}
		_ = tx.Rollback()
		if len(out) == 0 {
			return nil, missing
		}
		if ready || wait == 0 {
			return out, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			wait = 0
		case <-tick.C:
		case <-changed:
		}
	}
}
