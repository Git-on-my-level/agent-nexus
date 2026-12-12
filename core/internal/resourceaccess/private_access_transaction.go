package resourceaccess

import (
	"context"
	"database/sql"
	"sync"
)

// A private write's own triggers queue a re-match pass (phase 2: a new
// vertex's first label, a changed spelling) that unsettles every later
// reader until the background worker drains it. On a retired workspace an
// unsettled reader fails closed, so without the records here a write could
// not read its own rows back, inside its transaction or after its commit.
//
// The tolerance is narrow. The closure itself is maintained synchronously,
// so a new or newly private vertex is hidden exactly; a pending re-match can
// only leave visible an older source that was visible in the settled state
// the write began from. It applies only to a pass that this writer alone
// queued: inside the transaction (SQLite serializes writers, so a pass
// pending in a transaction that began settled is its own) and, after commit,
// to the same request while a witness proves nothing else has changed. A
// stage-0 rebuild (phase 0 or 1) clears the closure and never qualifies.

// privateTransactionBaselines records each open scoped write transaction
// that proved a settled reader in its first snapshot, before its own writes.
var privateTransactionBaselines sync.Map // *sql.Tx -> struct{}

func notePrivateTransactionBegin(ctx context.Context, tx *sql.Tx) {
	if p, ok := PolicyFrom(ctx); !ok || p.PrivateAccessRead == nil {
		return
	}
	var mode string
	var settled bool
	if tx.QueryRowContext(ctx, PrivateReadProofSQL).Scan(&mode, &settled) == nil && settled {
		privateTransactionBaselines.Store(tx, struct{}{})
	}
}

// finishPrivateTransaction runs just before a top-level commit or rollback.
// It returns the witness to publish once the commit succeeds.
func finishPrivateTransaction(ctx context.Context, tx *sql.Tx, commit bool) string {
	_, began := privateTransactionBaselines.LoadAndDelete(tx)
	if !began || !commit || ctx == nil {
		return ""
	}
	if _, ok := ctx.Value(privateOwnWritesKey{}).(*privateOwnWrites); !ok {
		return ""
	}
	var witness string
	if tx.QueryRowContext(ctx, PrivateOwnPassWitnessSQL).Scan(&witness) != nil {
		return ""
	}
	return witness
}

func publishPrivateOwnPass(ctx context.Context, witness string) {
	if ctx == nil || witness == "" {
		return
	}
	if own, ok := ctx.Value(privateOwnWritesKey{}).(*privateOwnWrites); ok && witness != "" {
		own.mu.Lock()
		own.witness = witness
		own.mu.Unlock()
	}
}

// PrivateTransactionBeganSettled reports whether this open write transaction
// proved a settled private reader before its own first write.
func PrivateTransactionBeganSettled(tx *sql.Tx) bool {
	_, began := privateTransactionBaselines.Load(tx)
	return began
}

type privateOwnWritesKey struct{}
type privateOwnWrites struct {
	mu       sync.Mutex
	witness  string
	settling bool
}

// WithPrivateOwnWrites starts one request's record of its own committed
// private writes. Never attach it to a context shared across requests.
func WithPrivateOwnWrites(ctx context.Context) context.Context {
	return context.WithValue(ctx, privateOwnWritesKey{}, &privateOwnWrites{})
}

// NotePrivateAccessSettling records that this request observed a retired
// settling refusal, so any handler falling back to a generic 500 still answers
// 503 busy with Retry-After instead of an unrecoverable server error.
func NotePrivateAccessSettling(ctx context.Context) {
	if ctx == nil {
		return
	}
	if own, ok := ctx.Value(privateOwnWritesKey{}).(*privateOwnWrites); ok {
		own.mu.Lock()
		own.settling = true
		own.mu.Unlock()
	}
}

// PrivateAccessSettlingNoted reports whether this request observed a retired
// settling refusal.
func PrivateAccessSettlingNoted(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	own, ok := ctx.Value(privateOwnWritesKey{}).(*privateOwnWrites)
	if !ok {
		return false
	}
	own.mu.Lock()
	defer own.mu.Unlock()
	return own.settling
}

// PrivateOwnPassWitness is the witness this request's last write published,
// or empty. A reader compares it with PrivateOwnPassWitnessSQL in its own
// snapshot; equal means the pending pass is still exactly that write's.
func PrivateOwnPassWitness(ctx context.Context) string {
	own, ok := ctx.Value(privateOwnWritesKey{}).(*privateOwnWrites)
	if !ok {
		return ""
	}
	own.mu.Lock()
	defer own.mu.Unlock()
	return own.witness
}

// PrivateOwnScanSQL holds when every pending private-access pass is a
// re-match (phase 2 or later) with the switch on and the independent writer
// enabled. It decides inside a transaction that began settled.
const PrivateOwnScanSQL = `SELECT c.mode='on' AND COALESCE(i.enabled,0)
AND NOT EXISTS(SELECT 1 FROM main.ra_private_pending_scan WHERE phase<2)
FROM main.ra_private_control c LEFT JOIN main.ra_private_independent i ON i.singleton=1 WHERE c.singleton=1`

// PrivateOwnPassWitnessSQL fingerprints every counter another writer or a mode
// change advances: the pass generation, the independent-writer revision, the
// authorization epoch and whether a pass is pending. It excludes
// ra_private_change_log stage/count so the background drain worker advancing
// stages for this request's own pass does not break the request's post-commit
// readback; any foreign private write increments i.revision, and any rebuild
// sets phase<2 (returning NULL).
const PrivateOwnPassWitnessSQL = `SELECT json_array(c.generation,i.revision,
(SELECT version FROM main.resource_access_epoch WHERE singleton=1),
(SELECT count(*) FROM main.ra_private_pending_scan))
FROM main.ra_private_control c JOIN main.ra_private_independent i ON i.singleton=1
WHERE c.singleton=1 AND c.mode='on' AND i.enabled
AND NOT EXISTS(SELECT 1 FROM main.ra_private_pending_scan WHERE phase<2)`

// PrivateOwnPassSettled reports whether an unsettled proof made in q's
// snapshot is unsettled only by a re-match pass this writer alone queued.
func PrivateOwnPassSettled(ctx context.Context, q QueryRower) bool {
	if tx, ok := q.(*sql.Tx); ok && PrivateTransactionBeganSettled(tx) {
		var own bool
		if q.QueryRowContext(ctx, PrivateOwnScanSQL).Scan(&own) == nil && own {
			return true
		}
	}
	witness := PrivateOwnPassWitness(ctx)
	if witness == "" {
		return false
	}
	var current sql.NullString
	return q.QueryRowContext(ctx, PrivateOwnPassWitnessSQL).Scan(&current) == nil && current.Valid && current.String == witness
}
