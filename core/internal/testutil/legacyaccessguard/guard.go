// Package legacyaccessguard installs a SQLite authorizer that rejects reads of
// the legacy resource_access_* ledger. Post-drop smoke tests run consumer
// reads under it to prove those reads no longer depend on the ledger.
//
// The guard is test support only. It reaches the driver's connection handle
// through reflection because modernc.org/sqlite does not export an authorizer.
package legacyaccessguard

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"modernc.org/libc"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Allowed are the resource_access_* tables that survive the ledger drop.
var Allowed = []string{"resource_access_atom_bodies", "resource_access_epoch"}

// Legacy reports whether a table belongs to the retired ledger.
func Legacy(table string) bool {
	return strings.HasPrefix(strings.ToLower(table), "resource_access_") && !slices.Contains(Allowed, strings.ToLower(table))
}

var (
	install sync.Once
	nextID  atomic.Uint64
	mu      sync.Mutex
	conns   = map[uintptr]string{} // authorizer argument -> DSN
	active  = map[string]*Guard{}  // database path -> guard
)

// Install registers the connection hook. Call it before opening the
// workspaces to guard, typically from TestMain or init.
func Install() {
	install.Do(func() {
		sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, dsn string) error {
			value := reflect.ValueOf(conn)
			if value.Kind() != reflect.Pointer || value.Elem().Kind() != reflect.Struct {
				return fmt.Errorf("legacy access guard: unexpected connection %T", conn)
			}
			db := value.Elem().FieldByName("db")
			tls := value.Elem().FieldByName("tls")
			if !db.IsValid() || !tls.IsValid() {
				return fmt.Errorf("legacy access guard: connection %T has no handle", conn)
			}
			id := uintptr(nextID.Add(1))
			mu.Lock()
			conns[id] = dsn
			mu.Unlock()
			handle := uintptr(db.Uint())
			state := (*libc.TLS)(unsafe.Pointer(tls.Pointer()))
			if rc := sqlite3.Xsqlite3_set_authorizer(state, handle, cFuncPointer(authorize), id); rc != sqlite3.SQLITE_OK {
				return fmt.Errorf("legacy access guard: set authorizer: %d", rc)
			}
			return nil
		})
	})
}

// Guard records denied reads for one database while it is enabled.
type Guard struct {
	mu      sync.Mutex
	denied  []string
	writers map[string]bool
}

var writerCTE = regexp.MustCompile(`(?i)\b([a-z_][a-z0-9_]*)\s*(?:\([^()]*\))?\s+AS\s+(?:NOT\s+)?(?:MATERIALIZED\s+)?\(`)

// ExemptWriterCTEs also exempts reads in the common table expressions of the
// legacy writer's own triggers. SQLite names the innermost CTE, not the
// trigger, as the scope of such a read; writes that fire the legacy writer
// pre-drop are projections being maintained, not consumer decisions.
func (g *Guard) ExemptWriterCTEs(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT name,sql FROM sqlite_schema WHERE type='trigger'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	names := map[string]bool{}
	for rows.Next() {
		var name, program string
		if err := rows.Scan(&name, &program); err != nil {
			return err
		}
		if !legacyWriter(name) {
			continue
		}
		for _, match := range writerCTE.FindAllStringSubmatch(program, -1) {
			names[match[1]] = true
		}
	}
	g.mu.Lock()
	g.writers = names
	g.mu.Unlock()
	return rows.Err()
}

// Enable starts denying legacy reads on every connection whose DSN names the
// database path. Stop the returned guard to read what it rejected.
func Enable(path string) *Guard {
	guard := &Guard{}
	mu.Lock()
	active[path] = guard
	mu.Unlock()
	return guard
}

// Stop disables the guard and returns the denied reads in order.
func (g *Guard) Stop() []string {
	mu.Lock()
	for path, guard := range active {
		if guard == g {
			delete(active, path)
		}
	}
	mu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.denied)
}

// Denied returns the reads rejected so far.
func (g *Guard) Denied() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.denied)
}

func guardFor(id uintptr) *Guard {
	mu.Lock()
	defer mu.Unlock()
	dsn := conns[id]
	for path, guard := range active {
		if strings.Contains(dsn, path) {
			return guard
		}
	}
	return nil
}

// authorize is the C authorizer callback. Reads performed by the legacy
// writer's own triggers are writes being projected, not consumer reads; Part 2
// drops those triggers with the tables. Every other read is a consumer read.
func authorize(tls *libc.TLS, arg uintptr, action int32, table, column, schema, trigger uintptr) int32 {
	if action != sqlite3.SQLITE_READ || table == 0 {
		return sqlite3.SQLITE_OK
	}
	name := libc.GoString(table)
	if !Legacy(name) {
		return sqlite3.SQLITE_OK
	}
	guard := guardFor(arg)
	if guard == nil {
		return sqlite3.SQLITE_OK
	}
	inside := ""
	if trigger != 0 {
		inside = libc.GoString(trigger)
	}
	guard.mu.Lock()
	if legacyWriter(inside) || guard.writers[inside] {
		guard.mu.Unlock()
		return sqlite3.SQLITE_OK
	}
	entry := name
	if inside != "" {
		entry += " (in " + inside + ")"
	}
	if !slices.Contains(guard.denied, entry) {
		guard.denied = append(guard.denied, entry)
	}
	guard.mu.Unlock()
	return sqlite3.SQLITE_DENY
}

// Legacy writer triggers maintain the ledger itself and are retired with it.
func legacyWriter(trigger string) bool {
	if trigger == "" {
		return false
	}
	for _, prefix := range []string{"access_", "admission_", "brief_loop_", "mention_", "receipt_access_", "resource_access_", "ra_private_sync_", "ra_private_graph_", "ra_private_queue_", "ra_private_provenance_", "ra_private_history_"} {
		if strings.HasPrefix(trigger, prefix) {
			return true
		}
	}
	return false
}

func cFuncPointer[T any](f T) uintptr {
	return *(*uintptr)(unsafe.Pointer(&struct{ f T }{f}))
}
