package desk

import (
	"context"
	"database/sql"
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
func load(ctx context.Context, tx *sql.Tx, w WorkspaceID, id ThreadID, detail bool) (Thread, error) {
	t, err := scan(tx.QueryRowContext(ctx, projection+"AND thread_id=?", w, id), w)
	if err != nil {
		return t, err
	}
	for _, table := range []string{"desk_answers", "desk_entries"} {
		if !detail && table == "desk_entries" {
			break
		}
		rows, err := tx.QueryContext(ctx, "SELECT seq,data FROM "+table+" WHERE workspace_id=? AND thread_id=? ORDER BY seq", w, id)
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
			if table == "desk_answers" {
				var a Answer
				err = json.Unmarshal(b, &a)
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
			} else {
				var e Entry
				err = json.Unmarshal(b, &e)
				t.Entries = append(t.Entries, e)
			}
			if err != nil {
				return t, err
			}
		}
		if err = rows.Err(); err != nil {
			return t, err
		}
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
		s.mu.Lock()
		changed := s.changed
		s.mu.Unlock()
		out := []Thread{}
		ready := false
		for _, id := range ids {
			t, err := s.Get(ctx, s.w, ThreadID(id))
			if err == sql.ErrNoRows {
				continue
			}
			if err != nil {
				return nil, err
			}
			if t.Agent == a && t.AskID != "" {
				out = append(out, t)
				ready = ready || len(t.Answers) > 0 || t.ClosedAt != nil || t.followUpVersion > 0 || t.Expired
			}
		}
		if ready || wait == 0 || len(out) == 0 {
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
