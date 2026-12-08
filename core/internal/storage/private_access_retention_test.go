package storage

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"agent-nexus-core/internal/testutil/perfguard"
)

func seedPrivateAccessRetention(b testing.TB) *Workspace {
	b.Helper()
	ctx := context.Background()
	ws, err := InitializeWorkspace(ctx, b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = ws.Close() })
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		b.Fatal(err)
	}
	exec := func(query string, args ...any) {
		b.Helper()
		if _, err := ws.DB().ExecContext(ctx, query, args...); err != nil {
			b.Fatal(err)
		}
	}
	exec(`
INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('agent','agent','owner','now','now','{}');
INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('host','host','Test','test','test','[]','now');
INSERT INTO series_adapters(name,description,agent_id,host_id,expected_interval,created_at) VALUES('adapter','Test','agent','host',60,'now');
INSERT INTO series_definitions(name,adapter,unit,kind) VALUES('retention','adapter','count','gauge');
INSERT INTO series_labels(series,labels) VALUES('retention','{}')`)
	var state strings.Builder
	for i := 0; i < 64; i++ {
		fmt.Fprintf(&state, "thread:item-%d ", i)
	}
	exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<32)
INSERT INTO series_points(series,labels,ts,state,received_day) SELECT 'retention','{}',i,?,0 FROM n`, state.String())
	exec(`UPDATE ra_private_migration SET phase=3`)
	return ws
}

func BenchmarkPrivateAccessRetentionDelete(b *testing.B) {
	ws := seedPrivateAccessRetention(b)
	db, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	restore := func() {
		b.Helper()
		if _, err := tx.Exec("ROLLBACK TO retention"); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := tx.Exec("SAVEPOINT retention"); err != nil {
		b.Fatal(err)
	}
	const deletePoints = "DELETE FROM series_points WHERE series='retention'"
	capture.Start()
	if _, err := tx.Exec(deletePoints); err != nil {
		b.Fatal(err)
	}
	capture.Stop()
	if err := capture.WorkError(); err != nil {
		b.Fatal(err)
	}
	steps := capture.Work().VMSteps
	restore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := tx.Exec(deletePoints); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		restore()
		b.StartTimer()
	}
	b.ReportMetric(float64(steps), "vmsteps/op")
}

func TestPrivateAccessRetentionSkipsPublicDeletesAfterProvenance(t *testing.T) {
	ws := seedPrivateAccessRetention(t)
	db, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, test := range []struct {
		name, setup string
		retain      bool
	}{
		{"public", "UPDATE ra_private_migration SET phase=3", false},
		{"copy pending", "UPDATE ra_private_migration SET phase=0", true},
		{"restricted", "UPDATE ra_private_migration SET phase=3; INSERT INTO ra_private_roots VALUES('thread','private',0,'owner')", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec(test.setup); err != nil {
				t.Fatal(err)
			}
			capture.Start()
			_, err = tx.Exec("DELETE FROM series_points WHERE series='retention'")
			capture.Stop()
			if err != nil || capture.WorkError() != nil {
				t.Fatalf("delete=%v capture=%v", err, capture.WorkError())
			}
			var atoms int
			if err := tx.QueryRow("SELECT count(*) FROM ra_private_provenance_atoms WHERE source_kind='series'").Scan(&atoms); err != nil || (atoms > 0) != test.retain {
				t.Fatalf("retained atoms=%d: %v", atoms, err)
			}
			steps := capture.Work().VMSteps
			if !test.retain && steps > 5000 {
				t.Fatalf("public retention delete used %d VM steps", steps)
			}
			t.Logf("delete work=%d VM steps", steps)
		})
	}
}
