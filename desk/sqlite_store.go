package desk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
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
		"temp_store(MEMORY)", "wal_autocheckpoint(1000)", "synchronous(NORMAL)",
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
	hash := sha256.Sum256(pack([]any{q, tell}))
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
		if _, err = tx.Exec("INSERT INTO desk_asks VALUES(?,?,?,?,?,?,?)", s.w, tid, id, q.Key, hash[:], pack(q), tell); err != nil {
			return err
		}
		_, err = save(tx, Thread{}, Event{Kind: kind, Receipt: r, Ask: q, Actor: Agent{id, s.w}, At: time.Now().UTC()})
		return err
	})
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
	err = s.write(ctx, func(tx *sql.Tx) error {
		t, err := load(ctx, tx, s.w, id, false)
		if err != nil {
			return err
		}
		if s.human && e.RequestKey != "" {
			replay, err = recordRequest(tx, t.Receipt, s.h.ID, e)
			if err != nil || replay {
				out = t
				return err
			}
		}
		e.At = time.Now().UTC()
		out, err = save(tx, t, e)
		return err
	})
	if err == nil && !replay {
		s.mu.Lock()
		close(s.changed)
		s.changed = make(chan struct{})
		s.mu.Unlock()
	}
	return
}

// Record the original action before interpreting a composer send against
// the current thread. A failed transition rolls back its key as well.
func recordRequest(tx *sql.Tx, r Receipt, actor HumanID, e Event) (bool, error) {
	hash := sha256.Sum256(pack([]any{e.Kind, e.Body, e.Until, e.Version, e.requestBody}))
	var prev []byte
	err := tx.QueryRow("SELECT hash FROM desk_human_requests WHERE workspace_id=? AND thread_id=? AND actor_id=? AND request_key=?", r.Workspace, r.ID, actor, e.RequestKey).Scan(&prev)
	if err == nil {
		if !bytes.Equal(hash[:], prev) {
			return false, Conflict
		}
		return true, nil
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	_, err = tx.Exec("INSERT INTO desk_human_requests VALUES(?,?,?,?,?)", r.Workspace, r.ID, actor, e.RequestKey, hash[:])
	return false, err
}

func save(tx *sql.Tx, before Thread, e Event) (Thread, error) {
	t, fx, err := Transition(before, e)
	if err != nil {
		return t, err
	}
	w, id, n := t.Workspace, t.ID, t.Version
	if n == 1 {
		_, err = tx.Exec("INSERT INTO desk_threads VALUES(?,?,?,?,?,NULL,NULL,?,?)", w, id, t.Agent, n, t.Turn, e.At.UnixNano(), pack(t.Last))
	} else {
		err = checked(tx.Exec("UPDATE desk_threads SET version=?,turn=?,closed_at=?,snoozed_until=?,last_activity_at=?,last=? WHERE workspace_id=? AND thread_id=? AND version=?", n, t.Turn, stamp(t.ClosedAt), stamp(t.SnoozedUntil), e.At.UnixNano(), pack(t.Last), w, id, n-1))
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
		if _, err = tx.Exec("INSERT INTO desk_outbox VALUES(?,?,?,?)", w, key, id, pack(OutboxEvent{Receipt: t.Receipt, Effect: f, DeliveryID: key})); err != nil {
			return t, err
		}
		if _, err = tx.Exec("INSERT INTO desk_deliveries VALUES(?,?,?,?,?,0,NULL,NULL)", w, key, t.Agent, Recorded, e.At.UnixNano()); err != nil {
			return t, err
		}
	}
	return t, nil
}
