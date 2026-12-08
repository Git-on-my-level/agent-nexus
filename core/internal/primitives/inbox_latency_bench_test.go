package primitives

import (
	"context"
	"fmt"
	"sort"
	"sync/atomic"
	"testing"
	"time"
)

func BenchmarkInboxLatency(b *testing.B) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer ws.Close()
	s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	m := InboxMutation{ActorID: "writer", RequestScope: "resolve"}
	thread, _, err := s.ComposeInboxThread(ctx, m, InboxComposeInput{Body: "first", Subject: "latency"})
	if err != nil {
		b.Fatal(err)
	}
	doc, rev, err := s.CreateDocument(ctx, "writer", map[string]any{"title": "History"}, "first", "text", nil)
	if err != nil {
		b.Fatal(err)
	}
	id := doc["id"].(string)
	for i := 1; i < 32; i++ {
		_, rev, err = s.UpdateDocument(ctx, "writer", id, nil, rev["revision_id"].(string), fmt.Sprint(i), "text", nil, nil)
		if err != nil {
			b.Fatal(err)
		}
	}
	b.Run("history32", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			rows, err := s.ListDocumentHistory(ctx, id)
			if err != nil || len(rows) != 32 {
				b.Fatalf("history: %d %v", len(rows), err)
			}
		}
	})
	b.Run("counts", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, _, err := s.CountInboxThreads(ctx, "writer"); err != nil {
				b.Fatal(err)
			}
		}
	})
	var sequence atomic.Uint64
	b.Run("parallel_resolve", func(b *testing.B) {
		latencies := make([]time.Duration, b.N)
		holds := make([]time.Duration, b.N)
		var cursor atomic.Uint64
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				op := m
				op.RequestKey = fmt.Sprint(sequence.Add(1))
				op.RequestHash = op.RequestKey
				timed, phases := WithInboxTimings(ctx)
				start := time.Now()
				if _, _, err := s.TransitionInboxThread(timed, op, thread, InboxTransitionInput{Op: "resolve"}); err != nil {
					b.Error(err)
					return
				}
				at := cursor.Add(1) - 1
				latencies[at] = time.Since(start)
				holds[at] = phases["writer_hold"]
			}
		})
		b.StopTimer()
		sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
		sort.Slice(holds, func(i, j int) bool { return holds[i] < holds[j] })
		for _, p := range []int{50, 95, 99} {
			b.ReportMetric(float64(latencies[(len(latencies)*p-1)/100].Microseconds()), fmt.Sprintf("p%d-us", p))
		}
		if holds[len(holds)/2] != 0 {
			b.ReportMetric(float64(holds[len(holds)/2].Microseconds()), "writer-p50-us")
		}
	})
}
