package primitives

import (
	"context"
	"encoding/json"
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

func TestPatchWorkObservedAtOnlyKeepsCompactSourceEvidenceMarker(t *testing.T) {
	_, store, work := checkpointTestFixture(t)
	ctx := context.Background()
	cardID := workString(work["id"])
	makeRefs := func(ts string) []any {
		return []any{
			map[string]any{"authority": "linear", "connection_id": "conn-1", "native_id": "id-1", "observed_at": ts},
			map[string]any{"authority": "linear", "connection_id": "conn-1", "native_id": "id-2", "observed_at": ts},
		}
	}
	if _, err := store.PatchWork(ctx, "checkpoint-owner", cardID, 1, map[string]any{"source_refs": makeRefs("2026-12-10T00:00:00Z")}); err != nil {
		t.Fatalf("seed source_refs: %v", err)
	}
	// Polling that updates only observed_at must keep the compact boolean marker
	// instead of expanding _anx_source_evidence_refs back into a duplicate array.
	if _, err := store.PatchWork(ctx, "checkpoint-owner", cardID, 2, map[string]any{"source_refs": makeRefs("2026-12-11T00:00:00Z")}); err != nil {
		t.Fatalf("observed_at patch: %v", err)
	}
	var raw string
	if err := store.db.QueryRowContext(ctx, `SELECT metadata_json FROM work_metadata WHERE card_id=?`, cardID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		t.Fatal(err)
	}
	if got, ok := meta[sourceEvidenceRefsKey].(bool); !ok || !got {
		t.Fatalf("expected compact %s=true after observed_at-only patch, got %#v", sourceEvidenceRefsKey, meta[sourceEvidenceRefsKey])
	}
	// Removing a source_ref must expand _anx_source_evidence_refs to retain both
	// identities after unlink.
	if _, err := store.PatchWork(ctx, "checkpoint-owner", cardID, 3, map[string]any{"source_refs": makeRefs("2026-12-11T01:00:00Z")[:1]}); err != nil {
		t.Fatalf("remove ref patch: %v", err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT metadata_json FROM work_metadata WHERE card_id=?`, cardID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	meta = nil
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		t.Fatal(err)
	}
	retained, ok := meta[sourceEvidenceRefsKey].([]any)
	if !ok || len(retained) != 2 {
		t.Fatalf("expected 2 retained refs after unlink, got %#v", meta[sourceEvidenceRefsKey])
	}
}

func TestFoldWorkPreservesChildRetainedEvidenceWhenMarkerSet(t *testing.T) {
	ctx := context.Background()
	_, store, parent := checkpointTestFixture(t)
	child, err := store.CreateWork(ctx, "checkpoint-owner", "", map[string]any{"title": "Child with marker"})
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	childID := workString(child["id"])
	refs := []any{
		map[string]any{"authority": "linear", "connection_id": "conn-1", "native_id": "child-1"},
	}
	if _, err := store.PatchWork(ctx, "checkpoint-owner", childID, 1, map[string]any{"source_refs": refs}); err != nil {
		t.Fatalf("patch child refs: %v", err)
	}
	if _, err := store.FoldWork(ctx, "checkpoint-owner", workString(child["ref"]), workString(parent["ref"]), ""); err != nil {
		t.Fatalf("fold child: %v", err)
	}
	var raw string
	if err := store.db.QueryRowContext(ctx, `SELECT metadata_json FROM work_metadata WHERE card_id=?`, childID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var cm map[string]any
	if err := json.Unmarshal([]byte(raw), &cm); err != nil {
		t.Fatal(err)
	}
	retained, ok := cm[sourceEvidenceRefsKey].([]any)
	if !ok || len(retained) != 1 {
		t.Fatalf("expected folded child to retain 1 explicit ref, got %#v", cm[sourceEvidenceRefsKey])
	}
}
