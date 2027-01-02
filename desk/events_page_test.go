package desk

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEventsAdvancePastCorruptOutbox(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	now := time.Now().UTC()
	valid := func(seq int64, id, kind string) []byte {
		return pack(Change{
			Seq:        seq,
			Version:    seq,
			Receipt:    Receipt{Workspace: "w", ID: ThreadID(id), AskID: AskID(id)},
			Kind:       kind,
			Entry:      Entry{Kind: kind, Body: "ok-" + id, At: now},
			CreatedAt:  now,
			DeliveryID: "d-" + id,
		})
	}
	// Seed seq 1 (valid), seq 2 (corrupt JSON), seq 3 (valid decide).
	rows := []struct {
		seq  int64
		id   string
		kind string
		data []byte
	}{
		{1, "t1", "reply", valid(1, "t1", "reply")},
		{2, "t2", "decide", []byte("{")},
		{3, "t3", "decide", valid(3, "t3", "decide")},
	}
	for _, r := range rows {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO desk_outbox(workspace_id,seq,id,agent_id,actor_kind,kind,data) VALUES(?,?,?,?,'human',?,?)`,
			"w", r.seq, r.id, "a", r.kind, r.data); err != nil {
			t.Fatal(err)
		}
	}
	after := int64(0)
	page, err := s.In("w").Events(ctx, "a", &after, 0, 50, nil)
	if err != nil {
		t.Fatalf("Events failed on corrupt outbox row: %v", err)
	}
	if len(page.Events) != 2 || page.Events[0].Seq != 1 || page.Events[1].Seq != 3 || page.NextCursor != 3 {
		t.Fatalf("unexpected page: %+v", page)
	}
	after = page.NextCursor
	next, err := s.In("w").Events(ctx, "a", &after, 0, 50, nil)
	if err != nil || len(next.Events) != 0 || next.NextCursor != 3 || next.HasMore {
		t.Fatalf("second read mismatch: %+v err=%v", next, err)
	}
}

func TestEventsPreserveHasMoreAcrossCorruptRows(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	now := time.Now().UTC()
	valid := func(seq int64, id string) []byte {
		return pack(Change{
			Seq:        seq,
			Version:    seq,
			Receipt:    Receipt{Workspace: "w", ID: ThreadID(id), AskID: AskID(id)},
			Kind:       "decide",
			Entry:      Entry{Kind: "decide", Body: "ok-" + id, At: now},
			CreatedAt:  now,
			DeliveryID: "d-" + id,
		})
	}
	// Corrupt seq 1 followed by valid seqs 2 and 3 with limit=1 must report HasMore=true.
	rows := []struct {
		seq  int64
		id   string
		data []byte
	}{
		{1, "c1", []byte("{")},
		{2, "v2", valid(2, "v2")},
		{3, "v3", valid(3, "v3")},
	}
	for _, r := range rows {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO desk_outbox(workspace_id,seq,id,agent_id,actor_kind,kind,data) VALUES(?,?,?,?,'human','decide',?)`,
			"w", r.seq, r.id, "a", r.data); err != nil {
			t.Fatal(err)
		}
	}
	after := int64(0)
	page, err := s.In("w").Events(ctx, "a", &after, 0, 1, nil)
	if err != nil {
		t.Fatalf("Events failed: %v", err)
	}
	if len(page.Events) != 1 || page.Events[0].Seq != 2 || page.NextCursor != 2 || !page.HasMore {
		t.Fatalf("expected seq 2 with HasMore=true, got %+v", page)
	}
	after = page.NextCursor
	page2, err := s.In("w").Events(ctx, "a", &after, 0, 1, nil)
	if err != nil || len(page2.Events) != 1 || page2.Events[0].Seq != 3 || page2.NextCursor != 3 || page2.HasMore {
		t.Fatalf("expected seq 3 with HasMore=false, got %+v err=%v", page2, err)
	}
}

func TestEventsKindIndexAndNonBlockingReplyPickup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desk.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	other, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()

	ctx := context.Background()
	now := time.Now().UTC()
	// Seed 500 note rows + 1 decide row and verify agent_kind_cursor is used.
	if err := s.WriteTx(ctx, func(tx *sql.Tx) error {
		for i := 1; i <= 500; i++ {
			id := fmt.Sprintf("n-%d", i)
			raw := pack(Change{Seq: int64(i), Version: int64(i), Receipt: Receipt{Workspace: "w", ID: ThreadID(id), AskID: AskID(id)}, Kind: "note", Entry: Entry{Kind: "note", Body: "n", At: now}, CreatedAt: now, DeliveryID: id})
			if _, err := tx.Exec(`INSERT INTO desk_outbox(workspace_id,seq,id,agent_id,actor_kind,kind,data) VALUES('w',?,?,'a','human','note',?)`, i, id, raw); err != nil {
				return err
			}
		}
		raw := pack(Change{Seq: 501, Version: 501, Receipt: Receipt{Workspace: "w", ID: "d-1", AskID: "d-1"}, Kind: "decide", Entry: Entry{Kind: "decide", Body: "yes", At: now}, CreatedAt: now, DeliveryID: "d-1"})
		if _, err := tx.Exec(`INSERT INTO desk_outbox(workspace_id,seq,id,agent_id,actor_kind,kind,data) VALUES('w',501,'d-1','a','human','decide',?)`, raw); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE desk_sequence SET seq=501`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	after := int64(0)
	page, err := s.In("w").Events(ctx, "a", &after, 0, 50, []string{"decide"})
	if err != nil || len(page.Events) != 1 || page.Events[0].Seq != 501 {
		t.Fatalf("decide filter: %+v err=%v", page, err)
	}
	rows, err := s.ReadDB().QueryContext(ctx, `EXPLAIN QUERY PLAN
		SELECT seq,data FROM desk_outbox INDEXED BY agent_kind_cursor WHERE workspace_id=? AND agent_id=? AND actor_kind='human'
		AND kind=? AND seq>? ORDER BY seq LIMIT 51`, "w", "a", "decide", 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var planLines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		planLines = append(planLines, detail)
	}
	if plan := strings.Join(planLines, " | "); !strings.Contains(plan, "agent_kind_cursor") {
		t.Fatalf("expected agent_kind_cursor in plan, got: %s", plan)
	}

	// Now create a real ask + human reply, hold a write lock on the second handle,
	// and verify Events returns in <1s without dropping the page or blocking 5s.
	r, err := s.In("w").Create(ctx, "a", Ask{Key: "pickup", Title: "Reply?", SupportsReplies: true, Options: []Option{{Label: "Yes"}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ForHuman("h", []WorkspaceID{"w"}).Apply(ctx, r.ID, Event{Kind: "reply", Body: "More details?"}); err != nil {
		t.Fatal(err)
	}

	lockHeld := make(chan struct{})
	releaseLock := make(chan struct{})
	lockDone := make(chan error, 1)
	go func() {
		lockDone <- other.WriteTx(ctx, func(tx *sql.Tx) error {
			close(lockHeld)
			<-releaseLock
			return nil
		})
	}()
	<-lockHeld

	replyAfter := int64(501)
	start := time.Now()
	replyPage, err := s.In("w").Events(ctx, "a", &replyAfter, 0, 50, []string{"reply"})
	elapsed := time.Since(start)
	if err != nil {
		close(releaseLock)
		t.Fatalf("Events during write lock failed: %v", err)
	}
	if elapsed >= time.Second {
		close(releaseLock)
		t.Fatalf("Events blocked %v on busy writer (want <1s)", elapsed)
	}
	if len(replyPage.Events) != 1 || replyPage.Events[0].Kind != "reply" {
		close(releaseLock)
		t.Fatalf("unexpected reply page: %+v", replyPage)
	}
	var picked *int64
	if err := s.ReadDB().QueryRowContext(ctx, "SELECT follow_up_picked_up_at FROM desk_threads WHERE workspace_id='w' AND thread_id=?", r.ID).Scan(&picked); err != nil {
		close(releaseLock)
		t.Fatal(err)
	}
	if picked != nil {
		close(releaseLock)
		t.Fatalf("expected follow_up_picked_up_at NULL while writer locked, got %d", *picked)
	}

	close(releaseLock)
	if err := <-lockDone; err != nil {
		t.Fatal(err)
	}
	// Second poll with the ADVANCED cursor (past the reply) must still stamp
	// follow_up_picked_up_at via the pending pickup retry queue.
	nextCursor := replyPage.NextCursor
	replyPage2, err := s.In("w").Events(ctx, "a", &nextCursor, 0, 50, []string{"reply"})
	if err != nil || len(replyPage2.Events) != 0 {
		t.Fatalf("second reply poll with advanced cursor: %+v err=%v", replyPage2, err)
	}
	if err := s.ReadDB().QueryRowContext(ctx, "SELECT follow_up_picked_up_at FROM desk_threads WHERE workspace_id='w' AND thread_id=?", r.ID).Scan(&picked); err != nil || picked == nil {
		t.Fatalf("expected follow_up_picked_up_at stamped after lock release even on advanced cursor, got %v err=%v", picked, err)
	}
}

func TestLoadAnswersFloorAndPollSingleTx(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	a := s.In("w")
	h := s.ForHuman("h", []WorkspaceID{"w"})

	r1, err := a.Create(ctx, "a", Ask{Key: "floor", Title: "Choose", SupportsReplies: true, Options: []Option{{Label: "Yes"}, {Label: "No"}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(ctx, r1.ID, Event{Kind: "decide", Body: "First"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(ctx, r1.ID, Event{Kind: "reopen"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(ctx, r1.ID, Event{Kind: "decide", Body: "Second"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(ctx, r1.ID, Event{Kind: "reopen"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(ctx, r1.ID, Event{Kind: "decide", Body: "Third"}); err != nil {
		t.Fatal(err)
	}
	// Apply a note so load(..., detail=false) runs with answerFloor > 0.
	afterNote, err := h.Apply(ctx, r1.ID, Event{Kind: "note", Body: "checking"})
	if err != nil {
		t.Fatal(err)
	}
	if best, ok := Effective(afterNote.Answers); !ok || len(afterNote.Answers) != 1 || best.Text != "Third" {
		t.Fatalf("Apply answers=%+v effective=%+v ok=%v want only Third", afterNote.Answers, best, ok)
	}
	tail, err := h.GetTail(ctx, "w", r1.ID, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if best, ok := Effective(tail.Answers); !ok || len(tail.Answers) != 1 || best.Text != "Third" {
		t.Fatalf("GetTail answers=%+v effective=%+v ok=%v want only Third", tail.Answers, best, ok)
	}

	r2, err := a.Create(ctx, "a", Ask{Key: "p2", Title: "P2"}, false)
	if err != nil {
		t.Fatal(err)
	}
	r3, err := a.Create(ctx, "a", Ask{Key: "p3", Title: "P3"}, false)
	if err != nil {
		t.Fatal(err)
	}
	polled, err := a.Poll(ctx, "a", []AskID{r1.AskID, r2.AskID, r3.AskID}, 0)
	if err != nil || len(polled) != 3 {
		t.Fatalf("Poll got %d threads err=%v", len(polled), err)
	}
	if best, ok := Effective(polled[0].Answers); !ok || len(polled[0].Answers) != 1 || best.Text != "Third" {
		t.Fatalf("Poll[0] answers=%+v effective=%+v ok=%v", polled[0].Answers, best, ok)
	}
}
