package commandcenter_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	cc "agent-nexus-core/internal/commandcenter"
	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/perfguard"
)

func BenchmarkInboxRoster(b *testing.B) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer ws.Close()
	const series = "WITH RECURSIVE n(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM n WHERE i<49999) "
	for _, q := range []string{
		series + "INSERT INTO actors SELECT printf('a%d',i),'Agent','[]','now','{}' FROM n LIMIT 100",
		"INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) SELECT id,id,id,'now','now','{}' FROM actors WHERE id GLOB 'a[0-9]*'",
		series + "INSERT INTO runs(id,handle,launcher,external_id,host_id,agent_id,adapter,state,liveness,result_collected,labels_json,last_observed_at) SELECT i,i,'test',i,'h',printf('a%d',i%100),'test','completed','stale',0,'[]','2026-01-01T00:00:00Z' FROM n",
		series + "INSERT INTO events(id,type,ts,actor_id,refs_json,payload_json) SELECT i,'run_recorded','2026-01-01T00:00:00Z',printf('a%d',i%100),'[]','{}' FROM n",
	} {
		if _, err := ws.DB().Exec(q); err != nil {
			b.Fatal(err)
		}
	}
	db, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	ids := make([]string, 100)
	for i := range ids {
		ids[i] = fmt.Sprintf("a%d", i)
	}
	for _, page := range []bool{false, true} {
		for _, cold := range []bool{true, false} {
			b.Run(fmt.Sprintf("page=%t/cold=%t", page, cold), func(b *testing.B) {
				s := cc.NewStore(db, cc.SQLIdentities{DB: db})
				now := time.Now()
				read := func() {
					if cold {
						now = now.Add(time.Minute)
					}
					var rows []cc.Summary
					var err error
					if page {
						rows, _, err = s.RecipientRosterPage(ctx, now, 100, "")
					} else {
						rows, err = s.RosterForActors(ctx, ids, 100, now)
					}
					if err != nil || len(rows) != 100 {
						b.Fatalf("%d %v", len(rows), err)
					}
				}
				read()
				capture.Start()
				read()
				statements, count, _ := capture.Stop()
				if cold && testing.Verbose() {
					for _, st := range statements {
						rows, err := db.Query("EXPLAIN QUERY PLAN "+st.SQL, st.Args...)
						if err != nil {
							b.Fatal(err)
						}
						for rows.Next() {
							var x, y, z int
							var detail string
							if err := rows.Scan(&x, &y, &z, &detail); err != nil {
								b.Fatal(err)
							}
							b.Log(detail)
						}
						if err := rows.Err(); err != nil {
							b.Fatal(err)
						}
						rows.Close()
					}
				}
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					read()
				}
				b.ReportMetric(float64(count), "queries/op")
			})
		}
	}
}
