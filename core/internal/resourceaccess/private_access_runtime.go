package resourceaccess

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"maps"
	"strings"
	"sync"
	"time"

	"modernc.org/sqlite"
)

var privateAccessReleaseA bool

// EnablePrivateAccessReleaseA is called during anx-core process startup,
// before opening any workspace. Tools using the storage library can opt in
// to the additive schema explicitly without changing their serving policy.
func EnablePrivateAccessReleaseA() { privateAccessReleaseA = true }

func PrivateAccessReleaseAEnabled() bool { return privateAccessReleaseA }

const PrivateAccessModeSQL = `SELECT mode FROM main.ra_private_control WHERE singleton=1`

// PrivateReadProof is the reader state proven in one read snapshot. Settled
// means the switch is on, the independent writer owns the projection and no
// scan is pending, so the projection alone decides.
type PrivateReadProof struct {
	Mode    string
	Settled bool
}

// PrivateReadProofSQL proves the reader state. Its two columns scan into
// PrivateReadProof. Every reader derives settled from this one statement.
//
// A pending scan always unsettles the reader, also after the legacy ledger is
// retired (journal 177): a stage-0 rebuild clears the closure it would read,
// and a new owner label queues a re-match of older referencing sources. A
// retired workspace has no legacy reader to fall back to, so its unsettled
// readers fail closed (ErrPrivateAccessSettling) until the scan drains.
const PrivateReadProofSQL = `SELECT c.mode,c.mode='on' AND COALESCE(i.enabled,0)
AND ` + PrivateScanSettledSQL + `
FROM main.ra_private_control c LEFT JOIN main.ra_private_independent i ON i.singleton=1 WHERE c.singleton=1`

// PrivateScanSettledSQL is the scan half of settled: no scan is pending.
const PrivateScanSettledSQL = `NOT EXISTS(SELECT 1 FROM main.ra_private_pending_scan)`

type privateAccessReadKey struct{}

func planRead(ctx context.Context, q QueryRower, query string, args []any) (context.Context, string, []any) {
	scoped, bound := readOnDB(ctx, q, query, args)
	if _, pooled := q.(*sql.DB); !pooled || len(args) != len(bound) || scoped == strings.TrimSpace(query) {
		return ctx, scoped, bound
	}
	if p, ok := PolicyFrom(ctx); ok && p.PrivateAccessRead != nil {
		read := func(proof PrivateReadProof) string { return p.PrivateAccessRead(ctx, query, proof) }
		return context.WithValue(ctx, privateAccessReadKey{}, read), scoped, bound
	}
	return ctx, scoped, bound
}

// PrivateAccessRead returns the optional proof-selected SQL for a pooled
// read. Storage must prove the state and consume this SQL in one snapshot.
func PrivateAccessRead(ctx context.Context) func(PrivateReadProof) string {
	read, _ := ctx.Value(privateAccessReadKey{}).(func(PrivateReadProof) string)
	return read
}

type PrivateAccessCompareStatus struct {
	Decisions        uint64            `json:"decisions"`
	MismatchesByKind map[string]uint64 `json:"mismatches_by_kind"`
	LastMismatchAt   *time.Time        `json:"last_mismatch_at"`
}

var privateAccessCounts = struct {
	sync.Mutex
	decisions, mismatches uint64
	status                PrivateAccessCompareStatus
}{
	status: PrivateAccessCompareStatus{MismatchesByKind: map[string]uint64{}},
}

func init() {
	sqlite.MustRegisterScalarFunction("anx_private_access_compare", 3, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		kind, _ := args[0].(string)
		old, next := args[1], args[2]
		// SQL WHERE treats NULL and zero identically.
		privateAccessCounts.Lock()
		privateAccessCounts.decisions++
		privateAccessCounts.status.Decisions++
		if (old == int64(1)) != (next == int64(1)) {
			privateAccessCounts.mismatches++
			privateAccessCounts.status.MismatchesByKind[kind]++
			now := time.Now().UTC()
			privateAccessCounts.status.LastMismatchAt = &now
		}
		privateAccessCounts.Unlock()
		return old, nil
	})
}

// TakePrivateAccessCompareCounts reports aggregate decisions and mismatches.
func TakePrivateAccessCompareCounts() (decisions, mismatches uint64) {
	privateAccessCounts.Lock()
	defer privateAccessCounts.Unlock()
	decisions, mismatches = privateAccessCounts.decisions, privateAccessCounts.mismatches
	privateAccessCounts.decisions, privateAccessCounts.mismatches = 0, 0
	return decisions, mismatches
}

// PrivateAccessComparisonStatus returns cumulative counts independently of
// the interval counters drained by logging.
func PrivateAccessComparisonStatus() PrivateAccessCompareStatus {
	privateAccessCounts.Lock()
	defer privateAccessCounts.Unlock()
	status := privateAccessCounts.status
	status.MismatchesByKind = maps.Clone(status.MismatchesByKind)
	if status.LastMismatchAt != nil {
		last := *status.LastMismatchAt
		status.LastMismatchAt = &last
	}
	return status
}

// PrivateLegacyRetiredSQL reports whether the legacy resource_access_* ledger
// has been dropped (journal 177): the retirement journal exists and the edge
// ledger is gone. It reads only sqlite_schema, so it prepares on every schema.
const PrivateLegacyRetiredSQL = `EXISTS(SELECT 1 FROM main.sqlite_schema WHERE type='table' AND name='ra_private_retirement')
AND NOT EXISTS(SELECT 1 FROM main.sqlite_schema WHERE type='table' AND name='resource_access_edges')`

// SetPrivateAccessReleaseAForTest switches the process-wide release flag for
// a test and returns the restore function. It is not a serving path.
func SetPrivateAccessReleaseAForTest(enabled bool) (restore func()) {
	previous := privateAccessReleaseA
	privateAccessReleaseA = enabled
	return func() { privateAccessReleaseA = previous }
}
