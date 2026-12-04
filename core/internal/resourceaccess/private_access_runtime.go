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
const PrivateAccessReadModeSQL = `SELECT CASE WHEN mode='on' AND i.enabled
AND NOT EXISTS(SELECT 1 FROM main.ra_private_pending_scan) THEN 'independent' ELSE mode END
FROM main.ra_private_control c CROSS JOIN main.ra_private_independent i WHERE c.singleton=1 AND i.singleton=1`

// These ordinals are persisted in the private provenance journal.
const (
	PrivateAccessProvenanceAtoms = iota
	PrivateAccessProvenanceWakeups
	PrivateAccessProvenanceTombstones
	PrivateAccessProvenanceComplete
)

type privateAccessReadVariantsKey struct{}

type PrivateAccessReadVariants struct {
	Off, Settled func() string
}

func planRead(ctx context.Context, q QueryRower, query string, args []any) (context.Context, string, []any) {
	scoped, bound := readOnDB(ctx, q, query, args)
	if _, pooled := q.(*sql.DB); !pooled || len(args) != len(bound) || scoped == strings.TrimSpace(query) {
		return ctx, scoped, bound
	}
	if p, ok := PolicyFrom(ctx); ok {
		var variants PrivateAccessReadVariants
		if p.PrivateAccessOffRead != nil {
			variants.Off = func() string { return p.PrivateAccessOffRead(ctx, query) }
		}
		if p.PrivateAccessSettledRead != nil {
			variants.Settled = func() string { return p.PrivateAccessSettledRead(ctx, query) }
		}
		if variants.Off != nil || variants.Settled != nil {
			return context.WithValue(ctx, privateAccessReadVariantsKey{}, variants), scoped, bound
		}
	}
	return ctx, scoped, bound
}

// ScopedReadVariants returns optional reader SQL for a pooled read. Storage
// must probe the mode and consume the selected SQL in the same snapshot.
func ScopedReadVariants(ctx context.Context) PrivateAccessReadVariants {
	variants, _ := ctx.Value(privateAccessReadVariantsKey{}).(PrivateAccessReadVariants)
	return variants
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
