package commandcenter

import (
	"context"
	"crypto/sha256"
	"reflect"
	"sync"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

const rosterTTL = 2 * time.Second

type rosterKey struct {
	plan  [32]byte
	input string
	limit int
	hooks bool
}
type rosterEntry struct {
	gate             chan struct{}
	wall, now        time.Time
	data             []liveSignal
	conn             any
	version, changes int64
}
type rosterCache struct {
	sync.Mutex
	entries map[rosterKey]*rosterEntry
}

func (c *rosterCache) invalidate() {
	c.Lock()
	c.entries = nil
	c.Unlock()
}

// Both counters are local to one SQLite connection. data_version detects
// commits by other connections, total_changes includes this connection's
// updates and deletes. A pool switch conservatively starts a new generation.
func (s *Store) revision(ctx context.Context, e *rosterEntry) (bool, bool) {
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return false, false
	}
	defer conn.Close()
	var version, changes int64
	if conn.QueryRowContext(ctx, "SELECT data_version,total_changes() FROM pragma_data_version").Scan(&version, &changes) != nil {
		return false, false
	}
	same := false
	err = conn.Raw(func(driver any) error {
		// Opaque identity only. Compare inside Raw and never call the driver.
		same = e.conn == driver && e.version == version && e.changes == changes
		e.conn, e.version, e.changes = driver, version, changes
		return nil
	})
	return same, err == nil
}

// Resolve the same handle as the roster read. Borrowed transactions must
// never consume or populate the pooled cache, even with no policy installed.
func (s *Store) rosterPlan(ctx context.Context, query string, args []any) ([32]byte, bool) {
	pooled := false
	probe := resourceaccess.Policy{ReadOnDB: func(_ context.Context, q resourceaccess.QueryRower, sql string, a []any) (string, []any) {
		pooled = q == s.DB
		return sql, a
	}}
	var one int
	if resourceaccess.NewDB(s.DB).QueryRowContext(resourceaccess.WithPolicy(ctx, probe), "SELECT 1").Scan(&one) != nil || !pooled {
		return [32]byte{}, false
	}
	// The policy embeds the reader's authority in the SQL. Decline caching
	// for policies supplying additional snapshot bindings.
	if p, ok := resourceaccess.PolicyFrom(ctx); ok {
		if p.ReadOnDB != nil {
			planned, bound := p.ReadOnDB(ctx, s.DB, query, args)
			if !reflect.DeepEqual(bound, args) {
				return [32]byte{}, false
			}
			query = planned
		} else {
			query = p.Read(query)
		}
	}
	return sha256.Sum256([]byte(query)), true
}

// Serialize fills by key, never holding the map lock while waiting for
// SQLite. Even a waiter checks the revision: a write may have committed
// while the first caller was reading its snapshot.
func (s *Store) cachedSignals(ctx context.Context, now time.Time, key rosterKey, query string, args []any, load func() ([]liveSignal, error)) ([]liveSignal, error) {
	plan, ok := s.rosterPlan(ctx, query, args)
	if !ok {
		return load()
	}
	key.plan = plan
	c := &s.rosterCache
	c.Lock()
	e := c.entries[key]
	if e == nil {
		if c.entries == nil || len(c.entries) >= 128 {
			c.entries = make(map[rosterKey]*rosterEntry)
		}
		e = &rosterEntry{gate: make(chan struct{}, 1)}
		c.entries[key] = e
	}
	c.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case e.gate <- struct{}{}:
	}
	defer func() { <-e.gate }()
	same, valid := s.revision(ctx, e)
	if valid && same && time.Since(e.wall) < rosterTTL && now.Sub(e.now).Abs() < rosterTTL {
		return e.data, nil
	}
	e.wall = time.Time{}
	start := time.Now()
	data, err := load()
	if valid && err == nil {
		e.data, e.wall, e.now = data, start, now
	}
	return data, err
}
