package primitives

import (
	"context"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/testutil/perfguard"
)

func TestBriefOpenAsksSkipsLargeNonInboxPrefix(t *testing.T) {
	store, ws, card, original := askDeliveryFixture(t)
	if _, err := answerDeliveryFixture(store, original, "answered"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	db := ws.DB()
	seed := func(prefix, created string, count int) {
		t.Helper()
		if _, err := db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
			INSERT INTO events(id,handle,type,ts,actor_id,thread_id,refs_json,payload_json)
			SELECT ?||printf('%05d',i),?||printf('%05d',i),'human_attention_requested',?,'requester',?,'[]',
			       json_object('payload',json_object('kind','ask','title','Question '||i)) FROM n`,
			count, prefix, prefix, created, card["thread_id"]); err != nil {
			t.Fatal(err)
		}
	}
	seed("upkeep-live-", "2026-02-01T00:00:00Z", BriefSectionLimit+1)
	read := func() uint64 {
		t.Helper()
		pool, capture, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		build := briefBuild{s: NewStore(pool, nil, ""), ctx: ctx, reader: BriefReader{ActorID: "upkeep-agent", Kind: "agent"}, now: time.Now()}
		capture.Start()
		rows, truncated, err := build.openAsks()
		statements, queries, _ := capture.Stop()
		if err != nil || len(rows) != BriefSectionLimit || !truncated {
			t.Fatalf("open asks = %d, truncated = %t, error = %v", len(rows), truncated, err)
		}
		for _, row := range rows {
			if !strings.HasPrefix(anyStringValue(row["event_ref"]), "event:upkeep-live-") {
				t.Fatalf("unexpected ask in page: %v", row["event_ref"])
			}
		}
		if err := capture.WorkError(); err != nil {
			t.Fatal(err)
		}
		if queries != 1 || len(statements) != 1 {
			t.Fatalf("upkeep read used %d queries", queries)
		}
		plan, err := perfguard.Explain(ctx, db, statements[0])
		if err != nil || !strings.Contains(strings.Join(plan, "\n"), "idx_brief_asks_inbox_upkeep") {
			t.Fatalf("upkeep read missed mailbox index: %v, error = %v", plan, err)
		}
		return capture.Work().VMSteps
	}
	baseline := read()
	seed("upkeep-parked-", "2026-01-01T00:00:00Z", 10000)
	// Bulk setup exercises the same mailbox-change trigger as individual moves.
	if _, err := db.Exec(`UPDATE inbox_thread_state
		SET mailbox=CASE WHEN CAST(substr(thread_id,-5) AS INTEGER)%2=0 THEN 'snoozed' ELSE 'waiting' END
		WHERE thread_id LIKE 'upkeep-parked-%'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ANALYZE brief_asks`); err != nil {
		t.Fatal(err)
	}
	withPrefix := read()
	t.Logf("one 51-row inbox seek used %d VM steps, then %d with 10,000 earlier non-inbox asks", baseline, withPrefix)
	if withPrefix > baseline+100 || withPrefix > 10000 {
		t.Fatalf("open asks work grew with non-inbox prefix: %d to %d VM steps", baseline, withPrefix)
	}
}
