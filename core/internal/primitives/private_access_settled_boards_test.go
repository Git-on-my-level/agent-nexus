package primitives

import (
	"context"
	"reflect"
	"testing"

	"agent-nexus-core/internal/testutil/privateaccessfixture"
)

func TestPrivateAccessSettledBoardsWithoutLegacy(t *testing.T) {
	ctx := context.Background()
	ws := privateaccessfixture.Open(ctx, t)
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	store := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	privateAccessExec(t, ws, `INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('restricted','restricted','now','owner','{"pm_actor_id":"owner"}');
INSERT INTO events(id,handle,type,ts,actor_id,payload_json) VALUES
('evidence','evidence','custom','2026-01-01T00:00:00Z','owner','{}')`)
	board, err := store.CreateBoard(ctx, "owner", map[string]any{"title": "Access rollups"})
	if err != nil {
		t.Fatal(err)
	}
	boardID := board["id"].(string)
	complete := "done"
	for _, input := range []AddBoardCardInput{
		{Title: "Ordinary work", ColumnKey: "ready"},
		{Title: "Restricted work", ColumnKey: "done", Resolution: &complete, ResolutionRefs: []string{"event:evidence"}, Refs: []string{"thread:restricted"}},
	} {
		if _, err := store.AddBoardCard(ctx, "owner", boardID, input); err != nil {
			t.Fatal(err)
		}
	}
	privateAccessDrain(t, ws)
	privateaccessfixture.Prepare(t, ws)
	privateAccessDrain(t, ws)
	read := func(actor string, independent bool) BoardListItem {
		t.Helper()
		readCtx := WithRequestAccessScope(ctx, AccessScope{ActorID: actor})
		if independent {
			readCtx = WithPrivateAccessIndex(readCtx)
		}
		boards, _, err := store.ListBoards(readCtx, BoardListFilter{})
		if err != nil || len(boards) != 1 {
			t.Fatalf("actor=%s independent=%t boards=%v err=%v", actor, independent, boards, err)
		}
		return boards[0]
	}
	readers := []string{"stranger", "owner"}
	released := make(map[string]BoardListItem, len(readers))
	for i, actor := range readers {
		released[actor] = read(actor, false)
		if row := released[actor]; row.Summary["card_count"] != i+1 || len(row.Board["card_refs"].([]string)) != i+1 {
			t.Fatalf("incorrect released fixture for %s: %+v", actor, row)
		}
	}
	compare := func() {
		t.Helper()
		for _, actor := range readers {
			got, want := read(actor, true), released[actor]
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("actor=%s independent=%+v released=%+v", actor, got, want)
			}
		}
	}
	privateAccessExec(t, ws, `UPDATE ra_private_control SET mode='on'`)
	compare()
	privateAccessExec(t, ws, `INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,2)`)
	compare()
	privateAccessDrain(t, ws)
	privateaccessfixture.DropLegacy(ctx, t, ws)
	compare()
}
