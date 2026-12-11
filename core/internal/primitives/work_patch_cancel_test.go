package primitives

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

// abandonedContext reports cancellation through Err without closing Done, as
// a request abandoned after its last statement ran looks to the final check:
// no statement is interrupted, so only an explicit check stops the commit.
type abandonedContext struct {
	context.Context
	abandoned atomic.Bool
}

func (c *abandonedContext) Err() error {
	if c.abandoned.Load() {
		return context.Canceled
	}
	return c.Context.Err()
}

func TestPatchWorkDoesNotCommitAnAbandonedRequest(t *testing.T) {
	_, store, work := checkpointTestFixture(t)
	cardID := workString(work["id"])
	ctx := &abandonedContext{Context: context.Background()}
	originalBegin := mutationTxBegin
	mutationTxBegin = func(ctx context.Context, db *accessDB) (*accessTx, error) {
		tx, err := originalBegin(ctx, db)
		if abandoned, ok := ctx.Value(abandonedKey{}).(*abandonedContext); ok && err == nil {
			abandoned.abandoned.Store(true)
		}
		return tx, err
	}
	t.Cleanup(func() { mutationTxBegin = originalBegin })
	_, err := store.PatchWork(context.WithValue(ctx, abandonedKey{}, ctx), "checkpoint-owner", cardID, 1, map[string]any{"next_action": "Never committed"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("abandoned patch: %v", err)
	}
	after, err := store.GetWork(context.Background(), cardID)
	if err != nil {
		t.Fatal(err)
	}
	if after["version"] != int64(1) || workString(after["next_action"]) != "" {
		t.Fatalf("abandoned patch committed: version=%v next_action=%v", after["version"], after["next_action"])
	}
}

type abandonedKey struct{}
