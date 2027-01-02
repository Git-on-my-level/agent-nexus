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
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Standalone context queries (including authentication, dashboards and
// webhook configuration) are SELECTs. Exec and write transactions stay on DB.
type storeDB struct {
	*sql.DB
	reads *sql.DB
}

func (db storeDB) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return db.reads.QueryContext(ctx, q, args...)
}

func (db storeDB) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	return db.reads.QueryRowContext(ctx, q, args...)
}

type pickupKey struct {
	ws     WorkspaceID
	agent  AgentID
	thread ThreadID
}

type SQLiteStore struct {
	db             storeDB
	heads          map[WorkspaceID]cachedHead
	wal            string
	sharedMem      bool
	seed           sync.Mutex
	active         map[Agent]time.Time
	pendingPickups map[pickupKey]int64
	mu             sync.RWMutex
	changed        chan struct{}
	revisions      map[WorkspaceID]uint64 // thread commits since Open
	writeStart     atomic.Uint64
	writeDone      atomic.Uint64
	closeOnce      sync.Once
	bgCancel       context.CancelFunc
	bgWG           sync.WaitGroup
}

func migrateWebhookSecret(tx *sql.Tx) error {
	r, err := tx.Exec("INSERT OR IGNORE INTO desk_migrations VALUES ('webhook-secret')")
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = tx.Exec("ALTER TABLE desk_agents ADD COLUMN webhook_secret BLOB NOT NULL DEFAULT x''")
	return err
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
		"journal_size_limit(67108864)",
	} {
		params.Add("_pragma", pragma)
	}
	db, err := sql.Open("sqlite", name+"?"+params.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema + attachmentSchema); err != nil {
		db.Close()
		return nil, err
	}
	s := &SQLiteStore{
		db:             storeDB{db, db},
		heads:          make(map[WorkspaceID]cachedHead),
		active:         make(map[Agent]time.Time),
		pendingPickups: make(map[pickupKey]int64),
		changed:        make(chan struct{}),
		revisions:      make(map[WorkspaceID]uint64),
	}
	if err := s.write(context.Background(), func(tx *sql.Tx) error {
		if err := ensureCountsSchema(tx); err != nil {
			return err
		}
		if err := migrateDashboardHistory(tx); err != nil {
			return err
		}
		if err := migrateWebhookSecret(tx); err != nil {
			return err
		}
		for _, ddl := range []string{
			"CREATE INDEX IF NOT EXISTS workspace_cursor ON desk_outbox(workspace_id,seq)",
			"CREATE INDEX IF NOT EXISTS agent_kind_cursor ON desk_outbox(workspace_id,agent_id,actor_kind,kind,seq)",
			"CREATE INDEX IF NOT EXISTS open_mailbox ON desk_threads(workspace_id,turn,last_activity_at DESC,thread_id) WHERE closed_at IS NULL",
		} {
			if _, err := tx.Exec(ddl); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		db.Close()
		return nil, err
	}
	// SQLite reports an empty filename for temporary and in-memory databases.
	var file string
	if err = db.QueryRow("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&file); err != nil {
		db.Close()
		return nil, err
	}
	if file != "" && params.Get("mode") != "memory" {
		// Configure every physical connection and leave read transactions deferred.
		uri := url.URL{Scheme: "file", Path: file, RawQuery: "mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(ON)"}
		reads, err := sql.Open("sqlite", uri.String())
		if err != nil {
			db.Close()
			return nil, err
		}
		reads.SetMaxOpenConns(4)
		reads.SetMaxIdleConns(4)
		if err = reads.Ping(); err != nil {
			reads.Close()
			db.Close()
			return nil, err
		}
		s.db.reads = reads
		s.wal = file + "-wal"
	} else if strings.EqualFold(params.Get("cache"), "shared") {
		// Named shared in-memory DBs have no observable WAL across handles.
		s.sharedMem = true
	}
	if err := s.rebuildCounts(context.Background()); err != nil {
		s.Close()
		return nil, err
	}
	if s.wal != "" {
		bgCtx, bgCancel := context.WithCancel(context.Background())
		s.bgCancel = bgCancel
		s.bgWG.Add(1)
		go s.walCheckpointLoop(bgCtx)
	}
	return s, nil
}

const (
	walCheckpointInterval = 5 * time.Minute
	walTruncateMinBytes   = 4 << 20
	defaultBusyTimeoutMS  = 5000
	journalSizeLimitBytes = 67108864
)

func (s *SQLiteStore) walCheckpointLoop(ctx context.Context) {
	defer s.bgWG.Done()
	ticker := time.NewTicker(walCheckpointInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var busy, logFrames, checkpointed int
			if err := s.db.DB.QueryRowContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)").Scan(&busy, &logFrames, &checkpointed); err != nil {
				continue
			}
			if busy != 0 {
				continue
			}
			if info, err := os.Stat(s.wal); err == nil && info.Size() > walTruncateMinBytes {
				_, _, _, _ = s.Checkpoint(ctx)
			}
		}
	}
}

// Checkpoint runs PRAGMA wal_checkpoint(TRUNCATE) with busy_timeout=0 on the
// writer connection so SQLite shrinks the WAL file when unpinned without
// stalling active writers behind a long read snapshot (such as online backups).
func (s *SQLiteStore) Checkpoint(ctx context.Context) (busy, logFrames, checkpointed int, err error) {
	conn, err := s.db.DB.Conn(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "PRAGMA busy_timeout=5000")
		_ = conn.Close()
	}()
	if _, err := conn.ExecContext(ctx, "PRAGMA busy_timeout=0"); err != nil {
		return 0, 0, 0, err
	}
	err = conn.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed)
	return
}

// WriteTx runs fn inside the store's single immediate-writer transaction pool.
func (s *SQLiteStore) WriteTx(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.write(ctx, fn)
}

// ReadDB returns the read-only connection pool used for concurrent queries.
func (s *SQLiteStore) ReadDB() *sql.DB { return s.db.reads }

func (s *SQLiteStore) Close() error {
	s.closeOnce.Do(func() {
		if s.bgCancel != nil {
			s.bgCancel()
			s.bgWG.Wait()
		}
	})
	s.mu.Lock()
	clear(s.heads)
	close(s.changed)
	s.changed = make(chan struct{})
	s.mu.Unlock()
	if s.db.reads != s.db.DB {
		return errors.Join(s.db.reads.Close(), s.db.Close())
	}
	return s.db.Close()
}
func (s *SQLiteStore) write(ctx context.Context, f func(*sql.Tx) error) error {
	s.writeStart.Add(1)
	defer s.writeDone.Add(1)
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

// writeTry runs an immediate write transaction with busy_timeout=0 so
// best-effort background stamps return immediately instead of queuing behind
// an active writer for 5s.
func (s *SQLiteStore) writeTry(ctx context.Context, f func(*sql.Tx) error) error {
	s.writeStart.Add(1)
	defer s.writeDone.Add(1)
	conn, err := s.db.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "PRAGMA busy_timeout=5000")
		_ = conn.Close()
	}()
	if _, err := conn.ExecContext(ctx, "PRAGMA busy_timeout=0"); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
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
	var head eventHead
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
		if err = checkExtras(tx, s.w, q, tell); err != nil {
			return err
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
					if _, err = head.save(tx, prior, Event{Actor: Agent{id, s.w}, Kind: "superseded", At: now}); err != nil {
						return err
					}
				}
			}
		}
		if _, err = tx.Exec("INSERT INTO desk_asks VALUES(?,?,?,?,?,?,?)", s.w, tid, id, q.Key, hash[:], pack(q.stored()), tell); err != nil {
			return err
		}
		_, err = head.save(tx, Thread{}, Event{Kind: kind, Receipt: r, Ask: q, Actor: Agent{id, s.w}, At: now, validated: true})
		return err
	})
	if err == nil && rejection != nil {
		return Receipt{}, rejection
	}
	if err == nil && head > 0 {
		s.notify(head)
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
	var head eventHead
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
				if err = checkExtras(tx, s.w, e.Ask, false); err != nil {
					return err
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
		out, err = head.save(tx, t, e)
		return err
	})
	if err == nil && rejection != nil {
		return Thread{}, rejection
	}
	if err == nil && !replay {
		s.notify(head)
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
		if e.requestBody == nil && e.ItemVerdicts != nil {
			data = append(data, e.ItemVerdicts)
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
	var head eventHead
	return head.save(tx, before, e)
}

// Carry the last sequence through multi-event transactions, publishing only after commit.
type eventHead int64

func (head *eventHead) save(tx *sql.Tx, before Thread, e Event) (Thread, error) {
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
		*head = eventHead(o.Seq)
		if _, err = tx.Exec("INSERT INTO desk_deliveries VALUES(?,?,?,?,?,0,NULL,NULL)", w, key, t.Agent, Recorded, e.At.UnixNano()); err != nil {
			return t, err
		}
	}
	return t, nil
}
