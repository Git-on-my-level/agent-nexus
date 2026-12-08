package primitives

import (
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/carddelta"
	"agent-nexus-core/internal/plans"
	"agent-nexus-core/internal/resourceaccess"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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

	type metrics struct{ nodeCount, nodeBytes, edges, edgeBytes, bodies int }
	manifest := func() (got metrics) {
		t.Helper()
		err := ws.DB().QueryRow(`SELECT count(*), COALESCE(sum(length(CAST(id AS BLOB))+length(CAST(atoms_json AS BLOB))+1),0),
 (SELECT count(*) FROM resource_access_edges WHERE source_kind='card_update_manifest'),
 (SELECT COALESCE(sum(length(CAST(source_kind AS BLOB))+length(CAST(source_id AS BLOB))+length(CAST(target_ref AS BLOB))+1),0)
 FROM resource_access_edges WHERE source_kind='card_update_manifest'),
 (SELECT COALESCE(sum(length(atom_key)+length(body)),0) FROM resource_access_atom_bodies)
 FROM card_update_manifest_nodes`).Scan(&got.nodeCount, &got.nodeBytes, &got.edges, &got.edgeBytes, &got.bodies)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	type eventMetrics struct{ payload, edges, edgeBytes, navigation, navigationBytes, rootBytes int }
	measure := func(id string) (got eventMetrics) {
		t.Helper()
		err := ws.DB().QueryRow(`SELECT length(CAST(payload_json AS BLOB)),
 (SELECT count(*) FROM resource_access_edges WHERE source_kind='event' AND source_id=e.id),
 (SELECT COALESCE(sum(length(CAST(source_kind AS BLOB))+length(CAST(source_id AS BLOB))+length(CAST(target_ref AS BLOB))+1),0)
 FROM resource_access_edges WHERE source_kind='event' AND source_id=e.id),
 (SELECT count(*) FROM ref_edges WHERE source_type='event' AND source_id=e.id),
 (SELECT COALESCE(sum(length(CAST(id AS BLOB))+length(CAST(source_type AS BLOB))+length(CAST(source_id AS BLOB))+
 length(CAST(target_type AS BLOB))+length(CAST(target_id AS BLOB))+length(CAST(edge_type AS BLOB))+
 COALESCE(length(CAST(metadata_json AS BLOB)),0)+length(CAST(created_at AS BLOB))),0)
 FROM ref_edges WHERE source_type='event' AND source_id=e.id),
 coalesce(length(CAST(card_update_manifest AS BLOB)),0)
 FROM events e WHERE id=?`, id).Scan(&got.payload, &got.edges, &got.edgeBytes, &got.navigation, &got.navigationBytes, &got.rootBytes)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	lastEvent := func() string {
		t.Helper()
		var id string
		if err := ws.DB().QueryRow(`SELECT id FROM events WHERE type='card_updated' ORDER BY rowid DESC LIMIT 1`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := manifest()
	seeded, err := s.PatchWork(ctx, "owner", anyStringValue(card["id"]), card["version"].(int64), map[string]any{"source_refs": base})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"UPDATE card_update_manifest_nodes SET atoms_json='corrupt'", "DELETE FROM card_update_manifest_nodes"} {
		if _, err := ws.DB().Exec(q); err == nil {
			t.Fatalf("mutable authorization manifest: %s", q)
		}
	}
	seed := manifest()
	seedEvent := measure(lastEvent())
	t.Logf("bootstrap event %+v; nodes=%d node bytes=%d shared edges=%d shared edge bytes=%d atom body bytes=%d",
		seedEvent, seed.nodeCount-before.nodeCount, seed.nodeBytes-before.nodeBytes, seed.edges-before.edges,
		seed.edgeBytes-before.edgeBytes, seed.bodies-before.bodies)
	if _, err := s.PatchWork(ctx, "owner", anyStringValue(card["id"]), seeded["version"].(int64), patch); err != nil {
		t.Fatal(err)
	}
	id := lastEvent()
	current, next := measure(id), manifest()
	sharedEdges := next.edges - seed.edges
	nodeBytes := next.nodeBytes - seed.nodeBytes
	bodyBytes := next.bodies - seed.bodies
	// Each access edge also has one compact projection with an integer row
	// ID and a 32-byte digest. Charge that footprint but count the logical
	// edge once. Body growth includes any new shared bodies from this patch.
	totalEdges := current.edges + current.navigation + sharedEdges
	totalBytes := current.payload + current.rootBytes + nodeBytes + bodyBytes +
		current.edgeBytes + current.navigationBytes + next.edgeBytes - seed.edgeBytes +
		40*(current.edges+sharedEdges)
	t.Logf("+1 event %+v; nodes=%d node bytes=%d shared edges=%d shared edge bytes=%d atom body bytes=%d total edges=%d total bytes=%d",
		current, next.nodeCount-seed.nodeCount, nodeBytes, sharedEdges, next.edgeBytes-seed.edgeBytes, bodyBytes, totalEdges, totalBytes)
	if totalBytes >= 5000 || totalEdges > 10 {
		t.Fatalf("+1 ref wrote %d bytes and %d edges, want <5000 bytes and <=10 edges", totalBytes, totalEdges)
	}
	var maxFanout int
	if err := ws.DB().QueryRow(`SELECT max(json_array_length(atoms_json)) FROM card_update_manifest_nodes`).Scan(&maxFanout); err != nil {
		t.Fatal(err)
	}
	if maxFanout > cardUpdateManifestLeafSize {
		t.Fatalf("manifest node fanout %d exceeds %d", maxFanout, cardUpdateManifestLeafSize)
	}

	event, err := s.GetEvent(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	payload := workMap(event["payload"])
	if _, ok := workMap(payload["patch"])["source_refs"]; ok {
		t.Fatal("event stores full source_refs")
	}
	replayed, err := carddelta.ApplyPatch(map[string]any{"source_refs": base}, workMap(payload["patch"]), eventListDeltas(t, payload))
	if err != nil {
		t.Fatal(err)
	}
	if workJSON(replayed) != workJSON(patch) {
		t.Fatal("delta replay changed the resulting state")
	}

	// The legacy control is inserted after measuring so it cannot pre-intern
	// any of the new atom bodies. Compare effective exact keys from the actual
	// edge triggers, including prospective aliases and long body digests.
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
	var oldID string
	if err := ws.DB().QueryRow(`SELECT id FROM events WHERE handle=?`, strings.TrimPrefix(oldRef, "event:")).Scan(&oldID); err != nil {
		t.Fatal(err)
	}
	t.Logf("legacy event %+v", measure(oldID))
	assertAtoms := func() {
		t.Helper()
		var missing, extra int
		err := ws.DB().QueryRow(`WITH RECURSIVE nodes(id) AS (
 SELECT card_update_manifest FROM events WHERE id=?
 UNION SELECT n.id FROM nodes p JOIN resource_access_edges e ON e.source_kind='card_update_manifest' AND e.source_id=p.id
 JOIN card_update_manifest_nodes n ON n.id=e.target_ref
), compact(key) AS (
 SELECT c.target_key FROM nodes n JOIN resource_access_edges e ON e.source_kind='card_update_manifest' AND e.source_id=n.id
 JOIN resource_access_compact_edges c ON c.edge_id=e.rowid
 WHERE NOT EXISTS(SELECT 1 FROM card_update_manifest_nodes child WHERE child.id=e.target_ref)
), legacy(key) AS (
 SELECT c.target_key FROM resource_access_edges e JOIN resource_access_compact_edges c ON c.edge_id=e.rowid
 WHERE e.source_kind='event' AND e.source_id=?
)
SELECT (SELECT count(*) FROM (SELECT key FROM legacy EXCEPT SELECT key FROM compact)),
       (SELECT count(*) FROM (SELECT key FROM compact EXCEPT SELECT key FROM legacy))`, id, oldID).Scan(&missing, &extra)
		if err != nil || missing != 0 || extra != 0 {
			t.Fatalf("manifest atom differences missing=%d extra=%d: %v", missing, extra, err)
		}
	}
	assertAtoms()
	// Drop one long atom's derived edge and rebuild it from the manifest.
	// Its body is retained independently of derived edges and event history.
	key := resourceaccess.AtomKey(workString(workMap(ref(500))["detail"]))
	if _, err := ws.DB().Exec(`DELETE FROM resource_access_edges WHERE target_ref=?`, resourceaccess.AtomBodyPrefix+key); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.DB().Exec(`UPDATE card_update_manifest_nodes SET atoms_json=atoms_json WHERE EXISTS(SELECT 1 FROM json_each(atoms_json) WHERE value=?)`, resourceaccess.AtomBodyPrefix+key); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.DB().Exec(`UPDATE events SET refs_json=refs_json WHERE id=?`, oldID); err != nil {
		t.Fatal(err)
	}
	assertAtoms()
}

func eventListDeltas(t *testing.T, payload map[string]any) map[string]carddelta.List {
	t.Helper()
	raw, err := json.Marshal(payload["list_deltas"])
	if err != nil {
		t.Fatal(err)
	}
	var lists map[string]carddelta.List
	if err := json.Unmarshal(raw, &lists); err != nil {
		t.Fatal(err)
	}
	return lists
}

func TestCardUpdatePlanReplayKeepsSeparatePredecessors(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	card, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": "Mixed plan edits"})
	if err != nil {
		t.Fatal(err)
	}
	id := workString(card["id"])
	step := func(name string) plans.Step {
		return plans.Step{ID: name, Title: name, After: []string{}}
	}
	annotation := []plans.Step{step("annotation")}
	dedicated := []plans.Step{step("dedicated")}
	annotationNext := append(slices.Clone(annotation), step("annotated"))
	dedicatedNext := append(slices.Clone(dedicated), step("planned"))
	for i, steps := range [][]plans.Step{annotation, dedicated, annotationNext, dedicatedNext} {
		card, err := s.GetWork(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		plan := plans.Plan{Steps: steps}
		if i%2 == 0 {
			_, err = s.PatchWork(ctx, "owner", id, card["version"].(int64), map[string]any{"plan": plan})
		} else {
			err = s.SetCardPlan(ctx, "owner", id, workString(card["updated_at"]), plan)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// A fold restore uses this writer to restore the dedicated plan.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	parent, err := s.loadBoardCardByGlobalID(ctx, tx, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.saveGroupingPlan(ctx, tx, "owner", parent, plans.Plan{Steps: dedicated}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	events, err := s.ListEvents(ctx, EventListFilter{Types: []string{"card_updated"}})
	if err != nil {
		t.Fatal(err)
	}
	events = slices.DeleteFunc(events, func(event map[string]any) bool {
		return workMap(event["payload"])["plan_activity"] == nil
	})
	writers := []int{0, 1, 0, 1, 1}
	if len(events) != len(writers) {
		t.Fatalf("got %d plan events, want %d", len(events), len(writers))
	}
	states := []map[string]any{{}, {}}
	keys := []string{"work_metadata.plan.steps", "plan.steps"}
	for i, event := range slices.Backward(events) {
		writer := writers[len(events)-1-i]
		payload := workMap(event["payload"])
		deltas := eventListDeltas(t, payload)
		if _, ok := deltas[keys[writer]]; !ok || len(deltas) != 1 {
			t.Fatalf("plan delta keys: %v", deltas)
		}
		if writer == 1 && !slices.Equal(anyStringSlice(payload["changed_fields"]), []string{"plan"}) {
			t.Fatalf("missing plan change marker: %v", payload["changed_fields"])
		}
		states[writer], err = carddelta.ApplyPatch(states[writer], workMap(payload["patch"]), deltas)
		if err != nil {
			t.Fatal(err)
		}
	}
	var metadataJSON, planJSON string
	if err := ws.DB().QueryRow(`SELECT metadata_json,body_json FROM work_metadata JOIN card_plans USING(card_id) WHERE card_id=?`, id).Scan(&metadataJSON, &planJSON); err != nil {
		t.Fatal(err)
	}
	var metadata, plan map[string]any
	for raw, out := range map[string]*map[string]any{metadataJSON: &metadata, planJSON: &plan} {
		if err := json.Unmarshal([]byte(raw), out); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []any{metadata["plan"], plan} {
		// Compare decoded JSON so the typed structs' key order is irrelevant.
		if got := workClone(workMap(states[i]["plan"])); workJSON(got) != workJSON(workMap(want)) {
			t.Fatalf("replayed %s state %v, want %v", keys[i], got, want)
		}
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
	private := map[string]any{"authority": "tracker", "connection_id": "fixture", "native_id": "a",
		"nested": map[string]any{"ref": " ThReAd : " + strings.ToUpper(anyStringValue(thread.Thread["handle"])) + " "}}
	lateID := strings.Repeat("legacy identity ", 20) + "end"
	late := map[string]any{"authority": "tracker", "connection_id": "fixture", "native_id": "late",
		"detail": "Read **thread:" + lateID + "** yesterday"}
	public := map[string]any{"authority": "tracker", "connection_id": "fixture", "native_id": "b"}
	base := []any{private}
	card, err := s.CreateWork(ctx, "owner", anyStringValue(board["id"]), map[string]any{"title": "Evidence", "source_refs": base})
	if err != nil {
		t.Fatal(err)
	}
	fresh := map[string]any{"authority": "tracker", "connection_id": "fixture", "native_id": "c"}
	var pairs [][2]string
	for _, refs := range [][]any{{private, public}, {public, fresh}, {public, fresh, late}, {}} {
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
		for _, actor := range []string{"owner", "stranger", "unauthorized-agent"} {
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
	if _, err := s.CreateThread(ctx, "owner", map[string]any{"id": lateID, "title": "Late private thread", "pm_actor_id": "owner"}); err != nil {
		t.Fatal(err)
	}
	assertAccess := func(ctx context.Context, cardPrivate bool) {
		t.Helper()
		for _, actor := range []string{"owner", "stranger", "unauthorized-agent"} {
			scope := WithAccessScope(ctx, AccessScope{ActorID: actor})
			for i, pair := range pairs {
				want := actor == "owner" || !cardPrivate && (i == 1 || i == 3)
				for _, id := range pair {
					_, err := s.GetEvent(scope, id)
					if err != nil && !errors.Is(err, ErrNotFound) || (err == nil) != want {
						t.Fatalf("historical access for %s event %d, want visible=%v: %v", actor, i, want, err)
					}
				}
			}
		}
	}
	// A removal alone leaves the last meaningful evidence watermark intact.
	// When its referenced identity becomes private the card and all its history
	// are private until new public evidence advances that watermark.
	assertAccess(ctx, true)
	card, err = s.PatchWork(ctx, "owner", anyStringValue(card["id"]), card["version"].(int64), map[string]any{"source_refs": []any{public}})
	if err != nil {
		t.Fatal(err)
	}
	assertAccess(ctx, false)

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
	assertAccess(WithPrivateAccessIndex(ctx), false)
}
