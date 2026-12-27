package desk

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"
	"time"
)

func BenchmarkInboxList20k(b *testing.B)     { benchmark20k(b, false) }
func BenchmarkMailboxCounts20k(b *testing.B) { benchmark20k(b, true) }

func benchmark20k(b *testing.B, countsOnly bool) {
	s := setup(b)
	ctx := context.Background()
	var ws []WorkspaceID
	err := s.write(ctx, func(tx *sql.Tx) error {
		for i := range 20 {
			w := WorkspaceID(fmt.Sprint(i))
			ws = append(ws, w)
			for j := range 1000 {
				id := ThreadID(fmt.Sprint(j))
				q := Ask{Title: "Release decision", Key: string(id)}
				if _, err := tx.Exec("INSERT INTO desk_asks VALUES(?,?,?,?,?,?,0)", w, id, "a", q.Key, []byte{}, pack(q)); err != nil {
					return err
				}
				if _, err := save(tx, Thread{}, Event{Kind: "create", Actor: Agent{"a", w}, Receipt: Receipt{w, id, AskID(id)}, Ask: q, At: time.Unix(int64(j), 0).UTC()}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	times := make([]time.Duration, b.N)
	b.ResetTimer()
	for i := range b.N {
		start := time.Now()
		if countsOnly {
			counts := map[Mailbox]int{}
			tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
			if err != nil {
				b.Fatal(err)
			}
			if err := addCounts(ctx, tx, ws, start.UnixNano(), counts); err != nil {
				tx.Rollback()
				b.Fatal(err)
			}
			err = tx.Rollback()
			times[i] = time.Since(start)
			if err != nil || counts["inbox"] != 20000 {
				b.Fatal(err, counts)
			}
			continue
		}
		p, err := s.ForHuman("h", ws).List(ctx, "inbox", "")
		times[i] = time.Since(start)
		if err != nil || len(p.Threads) != 50 || p.Counts["inbox"] != 20000 {
			b.Fatal(err, p.Counts)
		}
	}
	b.StopTimer()
	slices.Sort(times)
	b.ReportMetric(float64(times[(95*b.N-1)/100])/1e6, "ms/p95")
}
