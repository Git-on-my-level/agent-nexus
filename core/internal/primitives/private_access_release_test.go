package primitives

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
)

func privateAccessExec(t testing.TB, ws *storage.Workspace, query string, args ...any) {
	t.Helper()
	if _, err := ws.DB().ExecContext(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func privateAccessDrain(t testing.TB, ws *storage.Workspace) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < 10_000; i++ {
		done, err := ws.MaintainPrivateAccessProvenanceBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
	}
	for i := 0; i < 10_000; i++ {
		done, err := ws.MaintainPrivateAccessBatch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			return
		}
	}
	t.Fatal("private access scan did not finish")
}

func assertPrivateAccessLabels(t *testing.T, ws *storage.Workspace) {
	t.Helper()
	const shadow = `SELECT kind,id,unconditional,owner FROM ra_private_closure`
	const released = `SELECT kind,id,unconditional,owner FROM resource_access_admission_owners WHERE ledger=2`
	var differences int
	if err := ws.DB().QueryRow(`SELECT (SELECT count(*) FROM (` + shadow + ` EXCEPT ` + released + `)) +
(SELECT count(*) FROM (` + released + ` EXCEPT ` + shadow + `))`).Scan(&differences); err != nil || differences != 0 {
		t.Fatalf("closure differences=%d: %v", differences, err)
	}
}

func assertPrivateAccessFixedPoint(t *testing.T, ws *storage.Workspace) {
	t.Helper()
	var differences int
	err := ws.DB().QueryRow(`WITH RECURSIVE reached(kind,id,unconditional,owner) AS (
SELECT kind,id,unconditional,owner FROM ra_private_roots
UNION SELECT m.source_kind,m.source_id,r.unconditional,r.owner FROM reached r
JOIN ra_private_matches m ON m.target_kind=r.kind AND m.target_id=r.id
)
SELECT (SELECT count(*) FROM (SELECT * FROM reached EXCEPT SELECT * FROM ra_private_closure)) +
(SELECT count(*) FROM (SELECT * FROM ra_private_closure EXCEPT SELECT * FROM reached))`).Scan(&differences)
	if err != nil || differences != 0 {
		t.Fatalf("private matches fixed-point differences=%d: %v", differences, err)
	}
}

func TestPrivateAccessReleaseFenceSwitchAndResume(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	open := func() *storage.Workspace {
		t.Helper()
		ws, err := storage.InitializeWorkspace(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ws.Close() })
		if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
			t.Fatal(err)
		}
		return ws
	}
	ws := open()
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	read := func(actor string) context.Context {
		return WithRequestAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: actor})
	}
	reader, owner := read("reader"), read("owner")
	mode := func(value string) {
		t.Helper()
		privateAccessExec(t, ws, `UPDATE ra_private_control SET mode=? WHERE singleton=1`, value)
	}
	visible := func(c context.Context, id string, want bool) {
		t.Helper()
		_, err := store.GetEvent(c, id)
		if (err == nil) != want || err != nil && !strings.Contains(err.Error(), "not found") {
			t.Fatalf("event %s visible=%t want=%t: %v", id, err == nil, want, err)
		}
	}
	privateAccessExec(t, ws, `INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('target','later-private','2026-01-01T00:00:00Z','owner','{}')`)
	privateAccessExec(t, ws, `INSERT INTO events(id,handle,type,ts,actor_id,refs_json,payload_json) VALUES
('public','public','custom','2026-01-01T00:00:00Z','owner','[]','{}'),
('one','one','custom','2026-01-02T00:00:00Z','owner','[]','{"note":"Read **thread:late alias** today"}'),
('two','two','custom','2026-01-03T00:00:00Z','owner','["event:one"]','{}'),
('alias-ref','alias-ref','custom','2026-01-04T00:00:00Z','owner','["thread:late alias"]','{}'),
('direct','direct','custom','2026-01-05T00:00:00Z','owner','["thread:target"]','{}'),
('overflow','overflow','custom','2026-01-06T00:00:00Z','owner','["thread:target"]','{}')`)
	board, err := store.CreateBoard(ctx, "owner", map[string]any{"title": "Release A board"})
	if err != nil {
		t.Fatal(err)
	}
	boardID := board["id"].(string)
	complete := "done"
	for _, input := range []AddBoardCardInput{
		{Title: "Public card", ColumnKey: "done", Resolution: &complete, ResolutionRefs: []string{"event:public"}},
		{Title: "Related card", ColumnKey: "done", Resolution: &complete, ResolutionRefs: []string{"event:public"}, Refs: []string{"thread:target"}},
	} {
		if _, err := store.AddBoardCard(ctx, "owner", boardID, input); err != nil {
			t.Fatal(err)
		}
	}
	checkBoard := func(c context.Context, want int) {
		t.Helper()
		list, _, err := store.ListBoards(c, BoardListFilter{})
		if err != nil || len(list) != 1 || list[0].Summary["card_count"] != want || list[0].Summary["resolved_card_count"] != want {
			t.Fatalf("board summary: want %d cards: %+v, %v", want, list, err)
		}
		if refs, ok := list[0].Board["card_refs"].([]string); !ok || len(refs) != want {
			t.Fatalf("board card refs: want %d, got %v", want, list[0].Board["card_refs"])
		}
	}
	// Force a reached source to have more parents than the old proof budget.
	privateAccessExec(t, ws, `WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<129)
INSERT INTO resource_access_admission_graph SELECT 'event','overflow',0,'thread','fake-'||i,1 FROM n`)
	privateAccessDrain(t, ws)
	mode("on")
	visible(reader, "one", true)
	privateAccessExec(t, ws, `UPDATE threads SET body_json='{"pm_actor_id":"owner"}' WHERE id='target'`)
	privateAccessExec(t, ws, `INSERT INTO resource_handle_aliases(id,resource_type,alias_handle,resource_id,canonical_handle,created_at,created_by)
VALUES('alias','thread','late alias','target','later-private','2026-01-01T00:00:00Z','owner')`)
	assertPrivateAccessLabels(t, ws)
	checkPending := func() {
		t.Helper()
		visible(reader, "public", true)
		visible(owner, "public", true)
		for _, id := range []string{"one", "two", "alias-ref", "direct", "overflow"} {
			visible(reader, id, false)
			visible(owner, id, false)
		}
		var count int
		if err := resourceaccess.NewDB(ws.DB()).QueryRowContext(owner, `SELECT count(*) FROM events`).Scan(&count); err != nil || count != 1 {
			t.Fatalf("pending aggregation count=%d: %v", count, err)
		}
		var denied bool
		if err := resourceaccess.NewDB(ws.DB()).QueryRowContext(owner, `SELECT EXISTS(SELECT 1 FROM _anx_denied WHERE kind='event' AND id='direct')`).Scan(&denied); err != nil || !denied {
			t.Fatalf("explicit denial relation omitted the pending event: %t, %v", denied, err)
		}
		page, err := store.ListEventsPage(owner, EventListFilter{Limit: 1})
		if err != nil || len(page.Events) != 1 || page.Events[0]["id"] != "public" || page.NextCursor != "" {
			t.Fatalf("pending rows reached pagination: %+v, %v", page, err)
		}
		if err := store.CheckResourceValues(owner, []string{"Read **thread:late alias** today"}); err != ErrNotFound {
			t.Fatalf("pending prose selector: %v", err)
		}
		if err := store.CheckResourceValues(owner, []string{"thread:unrelated"}); err != nil {
			t.Fatalf("unrelated selector: %v", err)
		}
	}
	checkPending()
	checkBoard(owner, 1)
	stream := func(c context.Context, want int) {
		t.Helper()
		page, err := store.ListEventStreamPage(c, EventListFilter{}, EventCursor{TS: "2025-12-31T00:00:00Z"})
		if err != nil || len(page.Events) != want {
			t.Fatalf("stream rows=%d want=%d: %v", len(page.Events), want, err)
		}
	}
	stream(owner, 1)
	mode("off")
	visible(reader, "public", true)
	visible(reader, "two", false)
	visible(owner, "two", true)
	mode("on")

	for i := 0; i < 3; i++ {
		if done, err := ws.MaintainPrivateAccessBatch(ctx); err != nil || done {
			t.Fatalf("scan finished early=%t: %v", done, err)
		}
	}
	progress := func() string {
		t.Helper()
		var state string
		if err := ws.DB().QueryRow(`SELECT json_group_array(json_array(kind,id,stage,cursor1,cursor2)) FROM
(SELECT * FROM ra_private_change_log ORDER BY kind,id)`).Scan(&state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	before := progress()
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	ws = open()
	store = NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	if after := progress(); after != before {
		t.Fatalf("scan progress changed across reopen: %s -> %s", before, after)
	}
	checkPending()
	// Once the scan has passed the direct source, the owner can see it even
	// while the generation still contains pending work.
	for i := 0; ; i++ {
		if i == 100 {
			t.Fatal("direct source never completed its spelling job")
		}
		var scanned bool
		if err := ws.DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ra_private_change_log
WHERE kind='event' AND id='direct' AND stage>=3)`).Scan(&scanned); err != nil {
			t.Fatal(err)
		}
		if scanned {
			break
		}
		if done, err := ws.MaintainPrivateAccessBatch(ctx); err != nil || done {
			t.Fatalf("scan finished early=%t: %v", done, err)
		}
	}
	visible(owner, "direct", true)
	visible(reader, "direct", false)
	visible(owner, "overflow", false)
	for i := 0; ; i++ {
		var proven bool
		if err := ws.DB().QueryRow(`SELECT NOT (` + privateAccessUnprovenSource("'event'", "'overflow'") + `)`).Scan(&proven); err != nil {
			t.Fatal(err)
		}
		if proven {
			break
		}
		if done, err := ws.MaintainPrivateAccessBatch(ctx); err != nil || done || i >= 100 {
			t.Fatalf("overflow source did not complete its spelling job: %t, %v", done, err)
		}
	}
	visible(owner, "overflow", true)
	visible(reader, "overflow", false)
	privateAccessDrain(t, ws)
	assertPrivateAccessFixedPoint(t, ws)
	visible(reader, "public", true)
	visible(reader, "two", false)
	visible(owner, "two", true)
	page, err := store.ListEventsPage(reader, EventListFilter{Limit: 1})
	if err != nil || len(page.Events) != 1 || page.Events[0]["id"] != "public" || page.NextCursor != "" {
		t.Fatalf("private rows reached pagination: %+v, %v", page, err)
	}
	visible(owner, "overflow", true)
	checkBoard(owner, 2)
	checkBoard(reader, 1)
	stream(owner, 6)
	stream(reader, 1)
	for _, c := range []context.Context{reader, WithAccessScope(WithPrivateAccessIndex(ctx), AccessScope{ActorID: "reader"})} {
		if err := store.CheckResourceValues(c, []string{"Read **thread:late alias** today"}); err != ErrNotFound {
			t.Fatalf("private prose selector: %v", err)
		}
	}

	// A cycle does not retain ownership after its only root path disappears.
	privateAccessExec(t, ws, `UPDATE events SET refs_json='["event:two"]',payload_json='{}' WHERE id='one'`)
	assertPrivateAccessLabels(t, ws)
	privateAccessDrain(t, ws)
	assertPrivateAccessFixedPoint(t, ws)
	visible(reader, "two", true)
	privateAccessExec(t, ws, `DELETE FROM events WHERE id='one'`)
	assertPrivateAccessLabels(t, ws)
	privateAccessDrain(t, ws)

	// Deliberately perturb the shadow to distinguish switching from reading
	// equal answers from a single table. A normal writer cannot do this.
	mode("compare")
	privateAccessExec(t, ws, `INSERT INTO ra_private_closure VALUES('event','public',0,'owner')`)
	privateAccessExec(t, ws, `DELETE FROM ra_private_pending_scan`)
	resourceaccess.TakePrivateAccessCompareCounts()
	visible(reader, "public", true)
	if decisions, mismatches := resourceaccess.TakePrivateAccessCompareCounts(); decisions == 0 || mismatches == 0 {
		t.Fatalf("shadow comparison counted %d decisions and %d mismatches", decisions, mismatches)
	}
	mode("on")
	visible(reader, "public", false)
	mode("off")
	visible(reader, "public", true)
}

func BenchmarkPrivateAccessSourceRefsWrite392KiB(b *testing.B) {
	ctx := context.Background()
	for _, releaseA := range []bool{false, true} {
		b.Run(fmt.Sprintf("release_a=%t", releaseA), func(b *testing.B) {
			ws, err := initializeTestWorkspace(ctx, b.TempDir())
			if err != nil {
				b.Fatal(err)
			}
			defer ws.Close()
			privateAccessExec(b, ws, `INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('private','private','now','owner','{"pm_actor_id":"owner"}')`)
			if releaseA {
				if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
					b.Fatal(err)
				}
				privateAccessDrain(b, ws)
			}
			const left = `{"source_refs":[{"ref":"thread:private","body":"`
			const right = `"}]}`
			payload := left + strings.Repeat("x", 392*1024-len(left)-len(right)) + right
			tx, err := ws.DB().BeginTx(ctx, nil)
			if err != nil {
				b.Fatal(err)
			}
			defer tx.Rollback()
			b.SetBytes(int64(len(payload)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				id := fmt.Sprintf("source-refs-%d", i)
				if _, err := tx.ExecContext(ctx, `INSERT INTO events(id,handle,type,ts,actor_id,payload_json)
VALUES(?,?,'custom','2026-01-01T00:00:00Z','owner',?)`, id, id, payload); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
