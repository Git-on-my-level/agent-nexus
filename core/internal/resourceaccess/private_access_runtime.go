package resourceaccess

import (
	"database/sql/driver"
	"sync"

	"modernc.org/sqlite"
)

var privateAccessReleaseA bool

// EnablePrivateAccessReleaseA is called during anx-core process startup,
// before opening any workspace. Tools using the storage library can opt in
// to the additive schema explicitly without changing their serving policy.
func EnablePrivateAccessReleaseA() { privateAccessReleaseA = true }

func PrivateAccessReleaseAEnabled() bool { return privateAccessReleaseA }

var privateAccessCounts struct {
	sync.Mutex
	decisions, mismatches uint64
}

func init() {
	sqlite.MustRegisterScalarFunction("anx_private_access_compare", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		old, next := args[0], args[1]
		// SQL WHERE treats NULL and zero identically.
		privateAccessCounts.Lock()
		privateAccessCounts.decisions++
		if (old == int64(1)) != (next == int64(1)) {
			privateAccessCounts.mismatches++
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
