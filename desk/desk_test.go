package desk

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func setup(t testing.TB) *SQLiteStore {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "desk.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func TestTransition(t *testing.T) {
	now := time.Now()
	a := Agent{"a", "w"}
	h := Human{"h", []WorkspaceID{"w"}}
	apply := func(th Thread, k string) (Thread, []Effect, error) {
		e := Event{At: now, Kind: k, Actor: h, Body: "yes", Evidence: "ref", Until: now.Add(time.Hour), Receipt: Receipt{"w", "t", "t"}, Ask: Ask{Title: "Title", Options: []Option{{Label: "Go"}}, SupportsReplies: true}}
		switch k {
		case "create", "tell", "relay", "withdraw":
			e.Actor = a
		case "witness":
			e.Actor = Agent{"b", "w"}
		}
		return Transition(th, e)
	}
	open, _, _ := apply(Thread{}, "create")
	snoozed, _, _ := apply(open, "snooze")
	waiting, _, _ := apply(open, "reply")
	relay, _, _ := apply(open, "relay")
	witness, _, _ := apply(relay, "witness")
	direct, _, _ := apply(witness, "decide")
	closed, _, _ := apply(open, "resolve")
	tell, _, _ := apply(Thread{}, "tell")
	for i, th := range []Thread{{}, open, snoozed, waiting, relay, witness, direct, closed, tell} {
		for k, states := range map[string]string{"create": "100000000", "tell": "100000000", "reply": "011111001", "decide": "011111000", "relay": "011100000", "witness": "000010000", "withdraw": "011100001", "snooze": "011111001", "resolve": "011111001", "reopen": "000000110"} {
			_, _, err := apply(th, k)
			if (err == nil) != (states[i] == '1') {
				t.Errorf("%d %s %v", i, k, err)
			}
		}
	}
	if snoozed.Mailbox(now) != "snoozed" || snoozed.Mailbox(now.Add(time.Hour)) != "inbox" || snoozed.SnoozedUntil == nil || closed.Mailbox(now) != "done" || tell.Mailbox(now) != "fyi" || direct.Mailbox(now) != "done" || waiting.Mailbox(now) != "waiting" {
		t.Fatal("mailbox")
	}
	for _, th := range []Thread{relay, witness} {
		next, fx, err := Transition(th, Event{Kind: "decide", Actor: h, Body: "no", At: now.Add(time.Hour)})
		if err != nil || fx[0].Kind != "answer.corrected" {
			t.Fatal(err)
		}
		best, _ := Effective(append([]Answer{{Assurance: Direct, At: now.Add(2 * time.Hour)}}, next.Answers...))
		if best.Text != "no" {
			t.Fatal(best)
		}
	}
}
func TestScope(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	b, a := s.In("b"), s.In("a")
	q := Ask{Title: "B only", Key: "k"}
	r, err := b.Create(ctx, "x", q, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Get(ctx, "b", r.ID); err != Forbidden {
		t.Fatal(err)
	}
	if _, err = a.Get(ctx, "a", r.ID); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if _, err = a.Find(ctx, "x", "k"); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if n, err := a.Count(ctx, "x"); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	if rows, err := a.Poll(ctx, "x", []AskID{r.AskID}, time.Second); len(rows) != 0 || err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if _, err = a.Apply(ctx, r.ID, Event{Kind: "withdraw", Actor: Agent{"x", "a"}}); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if _, err = a.Apply(ctx, r.ID, Event{Kind: "decide", Actor: Human{"h", []WorkspaceID{"a"}}}); err != Forbidden {
		t.Fatal(err)
	}
	if p, err := s.ForHuman("h", []WorkspaceID{"a"}).List(ctx, "inbox", ""); err != nil || len(p.Threads) != 0 {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err = a.Claim(ctx, "x", now); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	o, err := b.Claim(ctx, "x", now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Ack(ctx, "x", o.DeliveryID, o.Attempts, now) == nil {
		t.Fatal("foreign ack")
	}
	if _, err = b.Claim(ctx, "x", now); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	o2, err := b.Claim(ctx, "x", o.LeaseUntil)
	if err != nil || o2.Attempts != 2 || o2.DeliveryID != o.DeliveryID {
		t.Fatal(err)
	}
	// Stale attempt 1 must not acknowledge attempt 2's lease.
	if err = b.Ack(ctx, "x", o.DeliveryID, 1, o.LeaseUntil); err != Conflict {
		t.Fatalf("stale attempt ack = %v, want Conflict", err)
	}
	var st string
	var att int
	if err = s.db.QueryRow("SELECT status,attempts FROM desk_deliveries WHERE workspace_id='b' AND id=?", o.DeliveryID).Scan(&st, &att); err != nil || st != string(Delivered) || att != 2 {
		t.Fatalf("after stale ack: status=%q attempts=%d err=%v", st, att, err)
	}
	for range 2 {
		if err = b.Ack(ctx, "x", o.DeliveryID, o2.Attempts, o.LeaseUntil); err != nil {
			t.Fatal(err)
		}
	}
	if r2, err := a.Create(ctx, "x", q, false); err != nil || r2.ID == r.ID {
		t.Fatal(err)
	}
	for i := range MaxAttempts {
		ev, err := a.Claim(ctx, "x", now.Add(time.Duration(i+1)*time.Minute))
		if err != nil || ev.Attempts != i+1 {
			t.Fatal(err)
		}
	}
	if _, err = a.Claim(ctx, "x", now.Add(time.Hour)); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	var status string
	if err = s.db.QueryRow("SELECT status FROM desk_deliveries WHERE workspace_id='a'").Scan(&status); err != nil || status != "failed" {
		t.Fatal(status, err)
	}
	d := DashboardSnapshot{Slug: "x", Generation: 2, Report: []byte(report)}
	if err = b.Put(ctx, d); err != nil {
		t.Fatal(err)
	}
	if rows, err := a.Dashboards(ctx, ""); err != nil || len(rows) != 0 {
		t.Fatal(err)
	}
	d.Generation = 1
	if err = a.Put(ctx, d); err != nil {
		t.Fatal(err)
	}
	rows, err := b.Dashboards(ctx, "x")
	if err != nil || len(rows) != 1 || rows[0].Generation != 2 {
		t.Fatal(err)
	}
}
func TestRace(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	r, err := s.In("a").Create(ctx, "x", Ask{Title: "Title", Key: "k"}, false)
	if err != nil {
		t.Fatal(err)
	}
	h := s.ForHuman("h", []WorkspaceID{"a"})
	var wg sync.WaitGroup
	for _, v := range []string{"yes", "no"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.Apply(ctx, r.ID, Event{Kind: "decide", Body: v})
			if err != nil && err != Conflict {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	th, err := h.Get(ctx, "a", r.ID)
	if err != nil || len(th.Answers) != 1 || th.Version != 2 {
		t.Fatal(th, err)
	}
}

func TestCursor(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	ws := []WorkspaceID{"x", "y"}
	for _, w := range ws {
		for i := range 30 {
			if _, err := s.In(w).Create(ctx, "a", Ask{Title: "Test", Key: time.Duration(i).String()}, false); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.db.Exec("UPDATE desk_threads SET last_activity_at=1 WHERE workspace_id=?", w); err != nil {
			t.Fatal(err)
		}
	}
	h := s.ForHuman("h", ws)
	first, err := h.List(ctx, "inbox", "")
	if err != nil || len(first.Threads) != 50 || first.Next == "" {
		t.Fatal(err)
	}
	second, err := h.List(ctx, "inbox", first.Next)
	if err != nil || len(second.Threads) != 10 || second.Next != "" {
		t.Fatal(err)
	}
	seen := map[Receipt]bool{}
	for _, th := range append(first.Threads, second.Threads...) {
		if seen[th.Receipt] {
			t.Fatal(th.ID)
		}
		seen[th.Receipt] = true
	}
}

func TestPruneTerminalDeliveries(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	now := time.Now().UTC()
	eightDaysAgo := now.Add(-8 * 24 * time.Hour).UnixNano()
	oneHourAgo := now.Add(-time.Hour).UnixNano()
	thirtyDaysAgo := now.Add(-30 * 24 * time.Hour).UnixNano()

	// Seed a real outbox row so Claim can return the retained recorded row.
	r, err := s.In("w").Create(ctx, "a", Ask{Key: "keep-recorded", Title: "Keep me"}, false)
	if err != nil {
		t.Fatal(err)
	}
	// Backdate the recorded delivery to 30 days ago and insert 3 additional rows.
	if err := s.WriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE desk_deliveries SET next_attempt_at=? WHERE workspace_id='w'`, thirtyDaysAgo); err != nil {
			return err
		}
		rows := []struct {
			id, status string
			nextAt     int64
			ackAt      any
		}{
			{"ack-old", "acknowledged", eightDaysAgo, eightDaysAgo},
			{"failed-old", "failed", eightDaysAgo, nil},
			{"ack-recent", "acknowledged", oneHourAgo, oneHourAgo},
		}
		for _, row := range rows {
			if _, err := tx.Exec(`INSERT INTO desk_deliveries(workspace_id,id,agent_id,status,next_attempt_at,attempts,lease_until,acknowledged_at)
 VALUES('w',?, 'a', ?, ?, 1, NULL, ?)`, row.id, row.status, row.nextAt, row.ackAt); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	deleted, err := s.PruneTerminalDeliveries(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}
	var remaining []string
	rows, err := s.ReadDB().QueryContext(ctx, `SELECT status FROM desk_deliveries WHERE workspace_id='w' ORDER BY status`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err != nil {
			t.Fatal(err)
		}
		remaining = append(remaining, st)
	}
	if len(remaining) != 2 || remaining[0] != "acknowledged" || remaining[1] != "recorded" {
		t.Fatalf("remaining statuses = %v, want [acknowledged recorded]", remaining)
	}
	claimed, err := s.In("w").Claim(ctx, "a", now)
	if err != nil || claimed.ID != r.ID {
		t.Fatalf("Claim after prune = %+v err=%v, want thread %s", claimed, err, r.ID)
	}
}

func TestClaimSkipsCorruptOutboxBlob(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	now := time.Now().UTC()
	r, err := s.In("w").Create(ctx, "a", Ask{Key: "good-claim", Title: "Valid"}, false)
	if err != nil {
		t.Fatal(err)
	}
	earlier := now.Add(-time.Minute).UnixNano()
	if err := s.WriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO desk_outbox(workspace_id,id,thread_id,data,seq,actor_kind,agent_id,kind,created_at)
 VALUES('w','bad','t-bad',?,'9999','human','a','decide',?)`, []byte("{"), now.Format(time.RFC3339Nano)); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO desk_deliveries(workspace_id,id,agent_id,status,next_attempt_at,attempts,lease_until,acknowledged_at)
 VALUES('w','bad','a','recorded',?,0,NULL,NULL)`, earlier)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.In("w").Claim(ctx, "a", time.Now().UTC().Add(time.Second))
	if err != nil || claimed.ID != r.ID {
		t.Fatalf("Claim = %+v err=%v, want good thread %s", claimed, err, r.ID)
	}
	var badStatus string
	if err := s.ReadDB().QueryRowContext(ctx, `SELECT status FROM desk_deliveries WHERE workspace_id='w' AND id='bad'`).Scan(&badStatus); err != nil || badStatus != string(Failed) {
		t.Fatalf("bad delivery status = %q err=%v, want failed", badStatus, err)
	}
}
