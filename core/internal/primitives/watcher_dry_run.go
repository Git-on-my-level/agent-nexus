package primitives

import (
	"context"
	"errors"

	"agent-nexus-core/internal/resourceaccess"
)

// Watcher sweeps evaluate on a read-only snapshot first. Any path that would
// write returns errWatcherWriteNeeded instead, and only those cards are
// re-evaluated authoritatively under the writer.
var errWatcherWriteNeeded = errors.New("watcher alarm state changed")

type watcherDryRunKey struct{}

// watcherDryRunState pins one canonical denial set per recipient for the
// snapshot. Without it every recipient-scoped statement would rebuild the
// recursive denied-ownership closure (a temp B-tree per statement).
type watcherDryRunState struct {
	scopes map[string]context.Context
}

func withWatcherDryRun(ctx context.Context) context.Context {
	return context.WithValue(ctx, watcherDryRunKey{}, &watcherDryRunState{scopes: map[string]context.Context{}})
}

func watcherDryRun(ctx context.Context) bool {
	_, ok := ctx.Value(watcherDryRunKey{}).(*watcherDryRunState)
	return ok
}

// watcherWrite guards every watcher write: a dry run stops at the first one.
func watcherWrite(ctx context.Context) error {
	if watcherDryRun(ctx) {
		return errWatcherWriteNeeded
	}
	return nil
}

func watcherWriteNeeded(err error) bool {
	return errors.Is(err, errWatcherWriteNeeded) || errors.Is(err, resourceaccess.ErrReadOnlyTransaction)
}

// watcherScope returns ctx scoped to actor. On a read-only snapshot the scope
// reuses one epoch-guarded denial set for the whole sweep; the snapshot cannot
// change, so the set cannot go stale. Write slices keep the full policy.
func watcherScope(ctx context.Context, actor string) context.Context {
	scoped := WithAccessScope(ctx, AccessScope{ActorID: actor})
	state, ok := ctx.Value(watcherDryRunKey{}).(*watcherDryRunState)
	if !ok {
		return scoped
	}
	if cached, ok := state.scopes[actor]; ok {
		return cached
	}
	// The proof is bound to the snapshot transaction and recomputed for any
	// other transaction or epoch, so it needs no explicit close.
	pinned, _ := withResponseMutationReads(scoped)
	state.scopes[actor] = pinned
	return pinned
}

// watcherCanRead is trackingActorCanRead through the sweep's pinned scope.
func watcherCanRead(ctx context.Context, tx *accessTx, actor, cardID string) bool {
	if actor == "" {
		return false
	}
	var id string
	return tx.QueryRowContext(watcherScope(ctx, actor), `SELECT id FROM cards WHERE id=?`, cardID).Scan(&id) == nil
}
