package primitives

import (
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/carddelta"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCardUpdateListDeltaStorageAndReplay(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	board, err := s.CreateBoard(ctx, "owner", map[string]any{"title": "Storage"})
	if err != nil {
		t.Fatal(err)
	}
	ref := func(i int) any {
		return map[string]any{
			"authority": "tracker", "connection_id": "fixture", "native_id": fmt.Sprintf("issue-%d", i),
			"url": fmt.Sprintf("https://tracker.example/issue/%d", i), "title": fmt.Sprintf("Issue %d", i),
			"detail": fmt.Sprintf("%d %s", i, strings.Repeat("evidence ", 140)),
		}
	}
	base := make([]any, 500)
	for i := range base {
		base[i] = ref(i)
	}
	card, err := s.CreateWork(ctx, "owner", anyStringValue(board["id"]), map[string]any{"title": "Evidence", "source_refs": base})
	if err != nil {
		t.Fatal(err)
	}
	after := append(append([]any{}, base...), ref(500))
	patch := map[string]any{"source_refs": after}

	// Insert the previous writer's event as a control with the same envelope.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	oldRef, err := insertWorkEventRef(ctx, tx, "owner", card, "card_updated", "Work annotations updated", map[string]any{"changed_fields": []string{"work_annotations"}, "patch": patch})
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	updated, err := s.PatchWork(ctx, "owner", anyStringValue(card["id"]), card["version"].(int64), patch)
	if err != nil {
		t.Fatal(err)
	}
	type metrics struct{ bytes, edges, navigation int }
	measure := func(ref string) metrics {
		t.Helper()
		var got metrics
		err := ws.DB().QueryRow(`SELECT length(CAST(payload_json AS BLOB)),
 (SELECT count(*) FROM resource_access_edges WHERE source_kind='event' AND source_id=e.id),
 (SELECT count(*) FROM ref_edges WHERE source_type='event' AND source_id=e.id)
 FROM events e WHERE handle=?`, strings.TrimPrefix(ref, "event:")).Scan(&got.bytes, &got.edges, &got.navigation)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	previous := measure(oldRef)
	var id, handle string
	if err = ws.DB().QueryRow(`SELECT id,handle FROM events WHERE type='card_updated' ORDER BY rowid DESC LIMIT 1`).Scan(&id, &handle); err != nil {
		t.Fatal(err)
	}
	current := measure("event:" + handle)
	t.Logf("legacy %+v; delta %+v", previous, current)
	if current.bytes >= 5000 {
		t.Errorf("event payload grew to %d bytes", current.bytes)
	}
	if current.edges+current.navigation > 10 {
		t.Errorf("event edge count grew to %d", current.edges)
	}
	event, err := s.GetEvent(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	payload := workMap(event["payload"])
	if _, ok := workMap(payload["patch"])["source_refs"]; ok {
		t.Fatal("event stores full source_refs")
	}
	raw, _ := json.Marshal(payload["list_deltas"])
	var lists map[string]carddelta.List
	if err := json.Unmarshal(raw, &lists); err != nil {
		t.Fatal(err)
	}
	replayed, err := carddelta.ApplyPatch(map[string]any{"source_refs": base}, workMap(payload["patch"]), lists)
	if err != nil {
		t.Fatal(err)
	}
	if workJSON(replayed) != workJSON(patch) {
		t.Fatal("delta replay changed the resulting state")
	}
	manifestEdges := func() int {
		t.Helper()
		var count int
		if err := ws.DB().QueryRow(`SELECT count(*) FROM resource_access_edges WHERE source_kind='card_update_manifest'`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	seedEdges := manifestEdges()
	if _, err := s.PatchWork(ctx, "owner", anyStringValue(card["id"]), updated["version"].(int64), map[string]any{"source_refs": append(after, ref(501))}); err != nil {
		t.Fatal(err)
	}
	additionalEdges := manifestEdges() - seedEdges
	t.Logf("manifest bootstrap: %d shared edges; next +1 ref: %d shared edges", seedEdges, additionalEdges)
	if additionalEdges >= 60 {
		t.Fatalf("manifest rewrote too many shared edges: %d", additionalEdges)
	}
}

func TestCardUpdateListDeltaAccessAfterUnlink(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	board, err := s.CreateBoard(ctx, "owner", map[string]any{"title": "Public"})
	if err != nil {
		t.Fatal(err)
	}
	thread, err := s.CreateThread(ctx, "owner", map[string]any{"title": "Private", "pm_actor_id": "owner"})
	if err != nil {
		t.Fatal(err)
	}
	private := map[string]any{"authority": "tracker", "connection_id": "fixture", "native_id": "a", "nested": map[string]any{"ref": "thread:" + anyStringValue(thread.Thread["id"])}}
	public := map[string]any{"authority": "tracker", "connection_id": "fixture", "native_id": "b"}
	base := []any{private}
	card, err := s.CreateWork(ctx, "owner", anyStringValue(board["id"]), map[string]any{"title": "Evidence", "source_refs": base})
	if err != nil {
		t.Fatal(err)
	}
	fresh := map[string]any{"authority": "tracker", "connection_id": "fixture", "native_id": "c"}
	var pairs [][2]string
	for _, refs := range [][]any{{private, public}, {public, fresh}, {}} {
		patch := map[string]any{"source_refs": refs}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		legacyRef, err := insertWorkEventRef(ctx, tx, "owner", card, "card_updated", "Work annotations updated", map[string]any{"changed_fields": []string{"work_annotations"}, "patch": patch})
		if err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		card, err = s.PatchWork(ctx, "owner", anyStringValue(card["id"]), card["version"].(int64), patch)
		if err != nil {
			t.Fatal(err)
		}
		var legacyID, compactID string
		if err = ws.DB().QueryRow(`SELECT id FROM events WHERE handle=?`, strings.TrimPrefix(legacyRef, "event:")).Scan(&legacyID); err != nil {
			t.Fatal(err)
		}
		if err = ws.DB().QueryRow(`SELECT id FROM events WHERE type='card_updated' ORDER BY rowid DESC LIMIT 1`).Scan(&compactID); err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, [2]string{legacyID, compactID})
		for _, actor := range []string{"owner", "stranger"} {
			scope := WithAccessScope(ctx, AccessScope{ActorID: actor})
			for i, pair := range pairs {
				_, legacyErr := s.GetEvent(scope, pair[0])
				_, deltaErr := s.GetEvent(scope, pair[1])
				if legacyErr != nil && !errors.Is(legacyErr, ErrNotFound) || deltaErr != nil && !errors.Is(deltaErr, ErrNotFound) {
					t.Fatalf("lookup %s: legacy=%v delta=%v", actor, legacyErr, deltaErr)
				}
				if (legacyErr == nil) != (deltaErr == nil) || (deltaErr == nil) != (actor == "owner" || i > 0) {
					t.Fatalf("access mismatch for %s event %d after patch to %d refs: legacy=%v delta=%v", actor, i, len(refs), legacyErr, deltaErr)
				}
			}
		}
	}
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	for ready := false; !ready; {
		ready, err = ws.MaintainPrivateAccessProvenanceBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	for ready := false; !ready; {
		ready, err = ws.MaintainPrivateAccessBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := auth.SetPrivateAccessIndexMode(ctx, ws.DB(), "on"); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"owner", "stranger"} {
		scope := WithAccessScope(ctx, AccessScope{ActorID: actor})
		for i, pair := range pairs {
			for _, id := range pair {
				_, err := s.GetEvent(scope, id)
				if err != nil && !errors.Is(err, ErrNotFound) || (err == nil) != (actor == "owner" || i > 0) {
					t.Fatalf("private-index access for %s event %d: %v", actor, i, err)
				}
			}
		}
	}

}
