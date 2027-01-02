package desk

import (
	"context"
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
