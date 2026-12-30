package desk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
	"net/url"
	"strings"
	"sync"
	"time"
)

type SQLiteStore struct {
	db      *sql.DB
	mu      sync.Mutex
	changed chan struct{}
}

func Open(path string) (*SQLiteStore, error) {
	// Reserve the writer before reading a snapshot. Upgrading a deferred
	// transaction after another handle commits bypasses SQLite's busy timeout.
	name, raw, _ := strings.Cut(path, "?")
	params, err := url.ParseQuery(raw)
	if err != nil {
		return nil, err
	}
	params.Set("_txlock", "immediate")
	for _, pragma := range []string{
		"busy_timeout(5000)", "foreign_keys(ON)", "cache_size(-32000)",
		"temp_store(MEMORY)", "wal_autocheckpoint(1000)", "synchronous(FULL)",
	} {
		params.Add("_pragma", pragma)
	}
	db, err := sql.Open("sqlite", name+"?"+params.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	s := &SQLiteStore{db: db, changed: make(chan struct{})}
	if err := s.write(context.Background(), migrateCounts); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *SQLiteStore) Close() error { return s.db.Close() }
func (s *SQLiteStore) write(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = f(tx); err != nil {
		return err
	}
	return tx.Commit()
}
func pack(v any) []byte { b, _ := json.Marshal(v); return b }
func stamp(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixNano()
}
func checked(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return Conflict
	}
	return err
}
func (s *scope) Create(ctx context.Context, id AgentID, q Ask, tell bool) (r Receipt, err error) {
	if !s.agent() || strings.TrimSpace(q.Key) == "" {
		return r, Invalid
	}
	q.LintWarnings = nil
	hash := sha256.Sum256(pack([]any{q, tell}))
	created := false
	var rejection *LintError
	err = s.write(ctx, func(tx *sql.Tx) error {
		var prev []byte
		var tid ThreadID
		err := tx.QueryRow("SELECT thread_id,hash FROM desk_asks WHERE workspace_id=? AND agent_id=? AND key=?", s.w, id, q.Key).Scan(&tid, &prev)
		if err == nil && !bytes.Equal(prev, hash[:]) {
			return Conflict
		}
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err != nil {
			tid = ThreadID(uuid.NewString())
		}
		r = Receipt{s.w, tid, AskID(tid)}
		kind := "create"
		if tell {
			kind = "tell"
			r.AskID = ""
		}
		if err == nil {
			return nil
		}
		now := time.Now().UTC()
		if !tell {
			if err = intake(tx, Agent{id, s.w}, &q, now); err != nil {
				if errors.As(err, &rejection) {
					return nil
				}
				return err
			}
			if q.Supersedes != "" {
				prior, err := load(ctx, tx, s.w, q.Supersedes, false)
				if err != nil && err != sql.ErrNoRows {
					return err
				}
				if err == nil && prior.Agent == id && prior.ClosedAt == nil {
					if _, err = save(tx, prior, Event{Actor: Agent{id, s.w}, Kind: "superseded", At: now}); err != nil {
						return err
					}
				}
			}
		}
		created = true
		if _, err = tx.Exec("INSERT INTO desk_asks VALUES(?,?,?,?,?,?,?)", s.w, tid, id, q.Key, hash[:], pack(q.stored()), tell); err != nil {
			return err
		}
		_, err = save(tx, Thread{}, Event{Kind: kind, Receipt: r, Ask: q, Actor: Agent{id, s.w}, At: now, validated: true})
		return err
	})
	if err == nil && rejection != nil {
		return Receipt{}, rejection
	}
	if err == nil && created {
		s.notify()
	}
	return
}
func (s *scope) Apply(ctx context.Context, id ThreadID, e Event) (out Thread, err error) {
	if s.w == "" || e.Kind == "create" || e.Kind == "tell" {
		return out, Forbidden
	}
	if s.agent() {
		a, ok := e.Actor.(Agent)
		if !ok || a.Workspace != s.w {
			return out, Forbidden
		}
	} else {
		if s.h.ID == "" {
			return out, Forbidden
		}
		e.Actor = s.h
	}
	var replay bool
	var rejection *LintError
	err = s.write(ctx, func(tx *sql.Tx) error {
		t, err := load(ctx, tx, s.w, id, false)
		if err != nil {
			return err
		}
		if s.agent() && e.Kind != "witness" && e.Actor.(Agent).ID != t.Agent {
			return Forbidden
		}
		e.At = time.Now().UTC()
		if e.Kind == "delivery_failed" && e.Version > 0 {
			// A note after the decision does not invalidate a delivery failure.
			var current int64
			if err = tx.QueryRow("SELECT coalesce(max(seq),0) FROM desk_answers WHERE workspace_id=? AND thread_id=? AND seq>?", s.w, id, t.answerFloor).Scan(&current); err != nil {
				return err
			}
			if current != e.Version {
				return Conflict
			}
			e.Version = t.Version
		}
		original := e
		if e.RequestKey != "" {
			replay, err = checkRequest(tx, t.Receipt, original, false)
			if err != nil || replay {
				out = t
				return err
			}
		}
		if s.agent() && (e.Kind == "reply" || e.Kind == "revise") {
			if e.Version != 0 && e.Version != t.Version {
				return versionConflict(tx, t, e.Version)
			}
			if e.Kind == "revise" {
				if t.ClosedAt != nil || t.AskID == "" {
					return Conflict
				}
				if e.revision != nil {
					e.Ask = e.revision.merge(t.Ask)
				}
				if err = intake(tx, e.Actor.(Agent), &e.Ask, e.At); err != nil {
					if errors.As(err, &rejection) {
						return nil
					}
					return err
				}
				e.validated = true
			}
		}
		if e.RequestKey != "" {
			if _, err = checkRequest(tx, t.Receipt, original, true); err != nil {
				return err
			}
		}
		out, err = save(tx, t, e)
		return err
	})
	if err == nil && rejection != nil {
		return Thread{}, rejection
	}
	if err == nil && !replay {
		s.notify()
	}
	return
}

// Record the original action before interpreting a composer send against
// the current thread. A failed transition rolls back its key as well.
func checkRequest(tx *sql.Tx, r Receipt, e Event, record bool) (bool, error) {
	table := "desk_human_requests"
	var actor string
	data := []any{e.Kind, e.Body, e.Until, e.Version, e.requestBody}
	if a, ok := e.Actor.(Agent); ok {
		actor = string(a.ID)
		table = "desk_agent_requests"
		data = append(data, e.SupportsReplies, e.Ask, e.revision)
	} else {
		actor = string(e.Actor.(Human).ID)
		if e.requestBody == nil && (e.OptionID != "" || e.Comment != "" || e.ProposalRevision != 0 || e.ReturnAfterSeconds != nil) {
			data = append(data, e.OptionID, e.Comment, e.ProposalRevision, e.ReturnAfterSeconds)
		}
	}
	hash := sha256.Sum256(pack(data))
	if record {
		_, err := tx.Exec("INSERT INTO "+table+" VALUES(?,?,?,?,?)", r.Workspace, r.ID, actor, e.RequestKey, hash[:])
		return false, err
	}
	var prev []byte
	err := tx.QueryRow("SELECT hash FROM "+table+" WHERE workspace_id=? AND thread_id=? AND actor_id=? AND request_key=?", r.Workspace, r.ID, actor, e.RequestKey).Scan(&prev)
	if err == nil {
		if !bytes.Equal(hash[:], prev) {
			return false, Conflict
		}
		return true, nil
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	return false, nil
}

func save(tx *sql.Tx, before Thread, e Event) (Thread, error) {
	t, fx, err := Transition(before, e)
	if err != nil {
		return t, err
	}
	w, id, n := t.Workspace, t.ID, t.Version
	if n == 1 {
		_, err = tx.Exec("INSERT INTO desk_threads(workspace_id,thread_id,agent_id,version,turn,closed_at,snoozed_until,last_activity_at,last) VALUES(?,?,?,?,?,NULL,NULL,?,?)", w, id, t.Agent, n, t.Turn, e.At.UnixNano(), pack(t.Last))
	} else {
		err = checked(tx.Exec("UPDATE desk_threads SET version=?,turn=?,closed_at=?,snoozed_until=?,last_activity_at=?,last=?,proposal_revision=?,follow_up_pickup_due_at=?,follow_up_due_at=?,follow_up_picked_up_at=?,follow_up_version=?,answer_floor=?,close_reason=? WHERE workspace_id=? AND thread_id=? AND version=?", n, t.Turn, stamp(t.ClosedAt), stamp(t.SnoozedUntil), e.At.UnixNano(), pack(t.Last), t.ProposalRevision, stamp(t.FollowUpPickupDueAt), stamp(t.FollowUpDueAt), stamp(t.FollowUpPickedUpAt), t.followUpVersion, t.answerFloor, t.CloseReason, w, id, n-1))
		if err == nil && (e.Kind == "revise" || e.Kind == "reply" && e.SupportsReplies != nil) {
			err = checked(tx.Exec("UPDATE desk_asks SET ask=? WHERE workspace_id=? AND thread_id=?", pack(t.Ask.stored()), w, id))
		}
	}
	if err != nil {
		return t, err
	}
	if err = updateCounts(tx, before, t); err != nil {
		return t, err
	}
	if _, err = tx.Exec("INSERT INTO desk_entries VALUES(?,?,?,?)", w, id, n, pack(t.Last)); err != nil {
		return t, err
	}
	for _, f := range fx {
		if f.Answer != nil {
			if _, err = tx.Exec("INSERT INTO desk_answers VALUES(?,?,?,?)", w, id, n, pack(f.Answer)); err != nil {
				return t, err
			}
		}
		key := uuid.NewString()
		o := OutboxEvent{Receipt: t.Receipt, Effect: f, DeliveryID: key, Version: n, ProposalRevision: t.ProposalRevision, CreatedAt: e.At, RequestState: t.Ask.RequestState}
		if err = tx.QueryRow("UPDATE desk_sequence SET seq=seq+1 RETURNING seq").Scan(&o.Seq); err != nil {
			return t, err
		}
		if _, err = tx.Exec("INSERT INTO desk_outbox(workspace_id,id,thread_id,data,seq,actor_kind,agent_id,kind,created_at) VALUES(?,?,?,?,?,?,?,?,?)", w, key, id, pack(o), o.Seq, t.Last.Actor.Kind, t.Agent, f.Kind, e.At.Format(time.RFC3339Nano)); err != nil {
			return t, err
		}
		if _, err = tx.Exec("INSERT INTO desk_deliveries VALUES(?,?,?,?,?,0,NULL,NULL)", w, key, t.Agent, Recorded, e.At.UnixNano()); err != nil {
			return t, err
		}
	}
	return t, nil
}
