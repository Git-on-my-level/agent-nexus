package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/schema"
	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/perfguard"
)

func TestMessageAppendCost(t *testing.T) {
	requireIntegrationTest(t)
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	s := primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	card, err := s.CreateWork(ctx, "owner", "", map[string]any{"title": "Append scale"})
	if err != nil {
		t.Fatal(err)
	}
	private, err := s.CreateBoard(ctx, "other", map[string]any{"title": "Private"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PatchThread(ctx, "other", fmt.Sprint(private["thread_id"]), map[string]any{"pm_actor_id": "other"}, nil); err != nil {
		t.Fatal(err)
	}
	thread := fmt.Sprint(card["thread_id"])
	ref := "card:" + fmt.Sprint(card["id"])
	pool, c, err := perfguard.Open("file:" + ws.Layout().DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m := primitives.NewTestStore(pool, ws.Layout().ArtifactContentDir)
	contract, err := schema.Load(filepath.Join("..", "..", "..", "contracts", "anx-schema.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	opts := handlerOptions{primitiveStore: m, contract: contract, actorRegistry: actors.NewStore(ws.DB()), allowUnauthenticatedWrites: true, enableDevActorMode: true}
	if _, err = opts.actorRegistry.Register(ctx, actors.Actor{ID: "owner", DisplayName: "Writer", CreatedAt: "2026-03-04T10:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	measure := func(key, text string, want int) uint64 {
		t.Helper()
		raw := fmt.Sprintf(`{"actor_id":"owner","request_key":%q,"event":{"type":"message_posted","thread_id":%q,"refs":[%q,%q],"summary":"Append","payload":{"text":%q},"provenance":{"sources":["inferred"]}}}`, key, thread, ref, "thread:"+thread, text)
		r := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(raw))
		attachResourceAccessScope(r, opts)
		out := httptest.NewRecorder()
		c.Start()
		start := time.Now()
		handleAppendEvent(out, r, opts)
		_, calls, rows := c.Stop()
		if out.Code != want || c.WorkError() != nil {
			t.Fatalf("status=%d body=%s instrumentation=%v", out.Code, out.Body, c.WorkError())
		}
		t.Logf("key=%q calls=%d rows=%d work=%+v elapsed=%s", key, calls, rows, c.Work(), time.Since(start))
		return c.Work().VMSteps
	}
	small := measure("", "next message", 201)
	keyed := measure("first", "next message", 201)
	// Prior messages on the same public thread can each inherit another
	// board's privacy. A new public message need not enumerate those denials.
	history := 512
	if os.Getenv("ANX_PERFORMANCE_TEST") == "1" {
		history = 10701
	}
	_, err = ws.DB().Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
 INSERT INTO events(id,handle,thread_id,type,ts,actor_id,refs_json,payload_json)
 SELECT 'hist-'||i,'hist-'||i,?,'message_posted','2026-01-01T00:00:00Z','other',json_array(?, 'thread:'||?), '{"payload":{"text":"Prior message"}}' FROM n`, history, thread, "board:"+fmt.Sprint(private["id"]), thread)
	if err != nil {
		t.Fatal(err)
	}
	large := measure("", "next message", 201)
	largeKeyed := measure("second", "next message", 201)
	measure("second", "next message", 201)
	measure("denied", "See board:"+fmt.Sprint(private["id"]), 404)
	measure("denied-history", "See event:hist-1", 404)
	if large > small+1000 || largeKeyed > keyed+1000 {
		t.Fatalf("message append grew with history: %d -> %d, keyed %d -> %d", small, large, keyed, largeKeyed)
	}
}
