package primitives

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"

	"agent-nexus-core/internal/resourceaccess"

	"modernc.org/sqlite"
)

// privateAccessRefusedSQL is the statement a transaction read runs when its
// own snapshot proves a retired workspace is unsettled. It names no legacy
// relation and fails with ErrPrivateAccessSettling's text, so the read fails
// closed and retryable instead of preparing dropped resource_access_* tables.
const privateAccessRefusedSQL = `SELECT anx_private_access_settling()`

func init() {
	sqlite.MustRegisterScalarFunction("anx_private_access_settling", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
		return nil, resourceaccess.ErrPrivateAccessSettling
	})
}

// privateTransactionProof proves the reader state inside a transaction's own
// snapshot: a proof pinned on this transaction, or one read now. A pooled
// handle is not a transaction; the storage connector proves those reads.
// ok is false when the caller should keep its existing reader.
func privateTransactionProof(ctx context.Context, q resourceaccess.QueryRower) (privateReadProof, bool, error) {
	if _, inTx := q.(*sql.Tx); !inTx || !privateAccessReader(ctx) {
		return privateReadProof{}, false, nil
	}
	scope, scoped := accessScopeFrom(ctx)
	if !scoped {
		return privateReadProof{}, false, nil
	}
	if proof := pinnedPrivateRead(ctx, q, scope); proof.mode != "" {
		return proof, true, nil
	}
	proof, err := readPrivateProof(ctx, q)
	if errors.Is(err, resourceaccess.ErrPrivateAccessSettling) {
		return proof, true, err
	}
	if err != nil || proof.mode == "" {
		// Without a readable control row the dynamic statement decides.
		return privateReadProof{}, false, nil
	}
	return proof, true, nil
}

// settledValuesAllowed checks submitted atoms against the settled projection
// alone, in the caller's snapshot.
func settledValuesAllowed(ctx context.Context, q queryRower, scope AccessScope, atoms string) (bool, error) {
	const atomInput = "(SELECT atoms FROM _anx_private_input)"
	var allowed bool
	err := q.QueryRowContext(ctx, "WITH _anx_private_input(atoms) AS (VALUES(?)) SELECT "+
		settledPrivateRead.privateAccessCleanAtoms(scope, atomInput), atoms).Scan(&allowed)
	return allowed, err
}

// privateTransactionRead selects the reader for a scoped read inside a
// write or borrowed transaction, proven in that transaction's snapshot. A
// settled proof reads the projection alone, so the statement names no
// retired resource_access_* relation; a retired unsettled workspace fails
// closed. Otherwise (off, or an unretired workspace mid-scan) ok is false
// and the caller keeps its existing reader: the released one when off, else
// the dynamic statement that decides the state inside SQL.
func privateTransactionRead(ctx context.Context, q resourceaccess.QueryRower, query string, args []any) (string, []any, bool) {
	proof, ok, err := privateTransactionProof(ctx, q)
	switch {
	case !ok:
		return query, args, false
	case err != nil:
		return privateAccessRefusedSQL, nil, true
	case proof.settled:
		return provenPrivateRead(ctx, query, resourceaccess.PrivateReadProof{Mode: proof.mode, Settled: true}, nil), args, true
	}
	return query, args, false
}
