package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/schema"
	"agent-nexus-core/internal/storage"
)

type retiredAccessFixture struct {
	t              *testing.T
	ws             *storage.Workspace
	store          *primitives.Store
	authStore      *auth.Store
	handler        http.Handler
	owner, agent   lockoutPrincipalSeed
	intruder       lockoutPrincipalSeed
	privateThread  string
	privateCard    string
	privateCardRef string
	publicThread   string
	publicCard     string
	privateDoc     string
}

func retiredAccessDrain(t *testing.T, ws *storage.Workspace) {
	t.Helper()
	ctx := context.Background()
	for i := 0; ; i++ {
		done, err := ws.MaintainPrivateAccessProvenanceBatch(ctx)
		if err != nil || i > 10_000 {
			t.Fatalf("provenance drain: %v", err)
		}
		if done {
			break
		}
	}
	for i := 0; ; i++ {
		done, err := ws.MaintainPrivateAccessBatch(ctx)
		if err != nil || i > 10_000 {
			t.Fatalf("private access drain: %v", err)
		}
		if done {
			return
		}
	}
}

func newRetiredAccessFixture(t *testing.T) *retiredAccessFixture {
	t.Helper()
	requireIntegrationTest(t)
	t.Cleanup(resourceaccess.SetPrivateAccessReleaseAForTest(true))
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	db := ws.DB()
	f := &retiredAccessFixture{t: t, ws: ws}
	f.store = primitives.NewStore(db, blob.NewFilesystemBackend(ws.Layout().ArtifactContentDir), ws.Layout().ArtifactContentDir)
	f.authStore = auth.NewStore(db)
	f.owner = seedHumanPrincipalForLockoutTest(t, ctx, db, "retired-owner-id", "retired-owner", "retired-owner", "token-retired-owner")
	f.agent = seedMachinePrincipalForLockoutTest(t, ctx, db, "retired-agent-id", "retired-agent", "retired.agent", "token-retired-agent")
	f.intruder = seedMachinePrincipalForLockoutTest(t, ctx, db, "retired-intruder-id", "retired-intruder", "retired.intruder", "token-retired-intruder")
	registry := actors.NewStore(db)
	if _, err := registry.EnsureSystemActor(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	contract, err := schema.Load("../../../contracts/anx-schema.yaml")
	if err != nil {
		t.Fatal(err)
	}

	board, err := f.store.CreateBoard(ctx, f.owner.ActorID, map[string]any{"title": "Private plans"})
	f.must(err)
	f.privateThread = anyString(board["thread_id"])
	_, err = f.store.PatchThread(ctx, f.owner.ActorID, f.privateThread, map[string]any{"pm_actor_id": f.owner.ActorID}, nil)
	f.must(err)
	card, err := f.store.CreateWork(ctx, f.owner.ActorID, anyString(board["id"]), map[string]any{"title": "Private work item"})
	f.must(err)
	f.privateCard, f.privateCardRef = anyString(card["id"]), anyString(card["ref"])
	public, err := f.store.CreateBoard(ctx, f.owner.ActorID, map[string]any{"title": "Public plans"})
	f.must(err)
	f.publicThread = anyString(public["thread_id"])
	card, err = f.store.CreateWork(ctx, f.owner.ActorID, anyString(public["id"]), map[string]any{"title": "Public work item"})
	f.must(err)
	f.publicCard = anyString(card["id"])
	doc, _, err := f.store.CreateDocument(ctx, f.owner.ActorID, map[string]any{"title": "Private findings"}, "secret body", "text", nil)
	f.must(err)
	f.privateDoc = anyString(doc["id"])
	_, err = f.store.PatchThread(ctx, f.owner.ActorID, anyString(doc["thread_id"]), map[string]any{"pm_actor_id": f.owner.ActorID}, nil)
	f.must(err)

	f.must(ws.InitializePrivateAccessIndex(ctx))
	retiredAccessDrain(t, ws)
	f.exec(`UPDATE ra_private_control SET mode='compare'`)
	f.must(ws.PreparePrivateAccessIndependent(ctx))
	retiredAccessDrain(t, ws)
	f.exec(`UPDATE ra_private_control SET mode='on'`)
	if _, err := storage.RetirePrivateAccessLegacyForTest(ctx, ws); err != nil {
		t.Fatal(err)
	}
	f.assertRetired()

	maintainer := NewProjectionMaintainer(ProjectionMaintainerConfig{PrimitiveStore: f.store, Contract: contract, SystemActorID: actors.SystemActorID})
	f.handler = NewHandler("retired-access-test", WithPrimitiveStore(f.store), WithSchemaContract(contract), WithAuthStore(f.authStore),
		WithActorRegistry(registry), WithProjectionMaintainer(maintainer))
	return f
}

func (f *retiredAccessFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *retiredAccessFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.ws.DB().Exec(query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *retiredAccessFixture) assertRetired() {
	f.t.Helper()
	rows, err := f.ws.DB().Query(`SELECT name FROM sqlite_schema WHERE type='table' AND name LIKE 'resource\_access\_%' ESCAPE '\' ORDER BY name`)
	f.must(err)
	defer rows.Close()
	for rows.Next() {
		var name string
		f.must(rows.Scan(&name))
		if name != "resource_access_atom_bodies" && name != "resource_access_epoch" {
			f.t.Fatalf("retired table %s survived the drop", name)
		}
	}
	f.must(rows.Err())
}

// do issues one request and fails on any 500 or dropped-table error.
func (f *retiredAccessFixture) do(who lockoutPrincipalSeed, method, path string, body any) (int, map[string]any) {
	f.t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		f.must(err)
		reader = bytes.NewReader(raw)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+who.AccessToken)
	out := httptest.NewRecorder()
	f.handler.ServeHTTP(out, request)
	text := out.Body.String()
	if out.Code >= 500 && out.Code != http.StatusServiceUnavailable || strings.Contains(text, "no such table") || strings.Contains(text, "resource_access_") {
		f.t.Fatalf("%s %s as %s returned %d: %s", method, path, who.ActorID, out.Code, text)
	}
	var decoded map[string]any
	_ = json.Unmarshal(out.Body.Bytes(), &decoded)
	return out.Code, decoded
}

func (f *retiredAccessFixture) expectSettlingBusy(who lockoutPrincipalSeed, method, path string, body any) {
	f.t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		f.must(err)
		reader = bytes.NewReader(raw)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+who.AccessToken)
	out := httptest.NewRecorder()
	f.handler.ServeHTTP(out, request)
	var decoded map[string]any
	_ = json.Unmarshal(out.Body.Bytes(), &decoded)
	errObj := retiredNested(decoded, "error")
	if out.Code != http.StatusServiceUnavailable || anyString(errObj["code"]) != "busy" || out.Header().Get("Retry-After") == "" {
		f.t.Fatalf("%s %s as %s during settling returned %d (Retry-After=%q): %s", method, path, who.ActorID, out.Code, out.Header().Get("Retry-After"), out.Body.String())
	}
}

func (f *retiredAccessFixture) expect(who lockoutPrincipalSeed, method, path string, body any, want ...int) map[string]any {
	f.t.Helper()
	code, out := f.do(who, method, path, body)
	for _, w := range want {
		if code == w {
			return out
		}
	}
	f.t.Fatalf("%s %s as %s returned %d, want %v: %v", method, path, who.ActorID, code, want, out)
	return nil
}

// write issues a mutation, then lets the background worker drain the
// re-match pass a private write queues, as anx-core's maintenance loop does.
func (f *retiredAccessFixture) write(who lockoutPrincipalSeed, method, path string, body any, want ...int) map[string]any {
	f.t.Helper()
	out := f.expect(who, method, path, body, want...)
	retiredAccessDrain(f.t, f.ws)
	return out
}

func retiredNote(thread string, refs []string, text string) map[string]any {
	return map[string]any{"event": map[string]any{"type": "message_posted", "thread_id": thread, "summary": text,
		"refs": refs, "payload": map[string]any{"text": text}, "provenance": map[string]any{"sources": []string{"inferred"}}}}
}

func retiredNested(m map[string]any, keys ...string) map[string]any {
	for _, key := range keys {
		m, _ = m[key].(map[string]any)
	}
	return m
}

// TestRetiredPrivateAccessWritesAndClocks runs the serving HTTP handler and
// the background clocks against a workspace whose legacy resource_access_*
// ledger was physically dropped (journal 177). Every scoped write and read
// must succeed or fail closed: never a 500 or a dropped-table error, and
// private resources stay hidden from another principal.
func TestRetiredPrivateAccessWritesAndClocks(t *testing.T) {
	f := newRetiredAccessFixture(t)
	privateThreadRef := "thread:" + f.privateThread

	// Events: notes on private and public threads, a note on a card.
	f.expect(f.owner, "POST", "/events", retiredNote(f.privateThread, []string{privateThreadRef}, "private note"), 201)
	// The private write queued a re-match pass; until the background worker
	// drains it, a retired workspace refuses reads cleanly (503), never 500.
	f.expect(f.owner, "GET", "/events?thread_id="+f.privateThread, nil, 200, 503)
	retiredAccessDrain(t, f.ws)
	f.write(f.owner, "POST", "/events", retiredNote(f.publicThread, []string{"thread:" + f.publicThread}, "public note"), 201)
	f.write(f.agent, "POST", "/events", retiredNote(f.publicThread, []string{"thread:" + f.publicThread, "card:" + f.publicCard}, "agent card note"), 201)
	f.write(f.owner, "POST", "/events", retiredNote(f.privateThread, []string{privateThreadRef, f.privateCardRef}, "owner private card note"), 201)
	events := f.expect(f.owner, "GET", "/events?thread_id="+f.privateThread, nil, 200)
	if raw, _ := json.Marshal(events); !strings.Contains(string(raw), "owner private card note") {
		t.Fatalf("owner lost private events: %s", raw)
	}
	f.expect(f.owner, "GET", "/events?thread_id="+f.publicThread, nil, 200)

	// Isolation: the intruder can neither read nor write through private refs.
	f.expect(f.intruder, "POST", "/events", retiredNote(f.privateThread, []string{privateThreadRef}, "intrusion"), 404)
	f.expect(f.intruder, "POST", "/events", retiredNote(f.publicThread, []string{"thread:" + f.publicThread, f.privateCardRef}, "smuggled ref"), 404)
	f.expect(f.intruder, "GET", "/events?thread_id="+f.privateThread, nil, 404)
	f.expect(f.intruder, "GET", "/work/"+f.privateCardRef, nil, 404)
	f.expect(f.intruder, "GET", "/docs/"+f.privateDoc, nil, 404)
	f.expect(f.intruder, "PATCH", "/work/"+f.privateCardRef, map[string]any{"patch": map[string]any{"next_action": "Hijacked"}}, 404)
	f.expect(f.intruder, "POST", "/docs/"+f.privateDoc+"/revisions", map[string]any{"document": map[string]any{"title": "Hijacked"}, "content": "x", "content_type": "text"}, 404, 409)
	f.expect(f.intruder, "POST", "/refs/resolve", map[string]any{"refs": []string{f.privateCardRef, privateThreadRef}}, 200, 404)
	f.expect(f.intruder, "GET", "/events?thread_id="+f.publicThread, nil, 200)

	// Work: create under a private card and on the public board, patch, list.
	child := retiredNested(f.write(f.owner, "POST", "/work", map[string]any{"title": "Private child", "under": f.privateCardRef}, 201), "work")
	childRef := anyString(child["ref"])
	public := retiredNested(f.write(f.agent, "POST", "/work", map[string]any{"title": "Agent public work"}, 201), "work")
	f.write(f.owner, "PATCH", "/work/"+childRef, map[string]any{"if_version": child["version"], "patch": map[string]any{"next_action": "Finish the private child"}}, 200)
	f.write(f.agent, "PATCH", "/work/"+anyString(public["ref"]), map[string]any{"if_version": public["version"], "patch": map[string]any{"next_action": "Finish the public work"}}, 200)
	f.expect(f.intruder, "GET", "/work/"+childRef, nil, 404)
	f.expect(f.owner, "GET", "/work/"+childRef, nil, 200)
	for _, who := range []lockoutPrincipalSeed{f.owner, f.agent, f.intruder} {
		list := f.expect(who, "GET", "/work?limit=50", nil, 200)
		raw, _ := json.Marshal(list)
		if leaked := strings.Contains(string(raw), "Private child"); leaked != (who == f.owner) {
			t.Fatalf("GET /work as %s private visibility=%t: %s", who.ActorID, leaked, raw)
		}
		f.expect(who, "GET", "/boards?limit=20", nil, 200)
	}
	f.expect(f.owner, "GET", "/work/"+f.privateCardRef, nil, 200)

	// Documents: create, revise, read; trash and purge exercise tombstones.
	created := f.write(f.owner, "POST", "/docs", map[string]any{"document": map[string]any{"title": "Retired doc"}, "content": "v1", "content_type": "text"}, 201)
	docID := anyString(retiredNested(created, "document")["id"])
	revision := anyString(retiredNested(created, "revision")["revision_id"])
	f.write(f.owner, "POST", "/docs/"+docID+"/revisions", map[string]any{"document": map[string]any{"title": "Retired doc v2"}, "if_base_revision": revision, "content": "v2", "content_type": "text"}, 200, 201)
	f.expect(f.owner, "GET", "/docs/"+docID, nil, 200)
	f.expect(f.owner, "GET", "/docs/"+f.privateDoc, nil, 200)
	f.write(f.owner, "POST", "/docs/"+docID+"/trash", map[string]any{"reason": "retired cleanup"}, 200)
	// While a foreign re-match pass is pending, purge and event writes on a
	// retired workspace must return 503 busy (Retry-After), never 500.
	f.expect(f.owner, "POST", "/events", retiredNote(f.privateThread, []string{privateThreadRef}, "queue settling pass"), 201)
	f.expectSettlingBusy(f.owner, "POST", "/docs/"+docID+"/purge", map[string]any{})
	f.expectSettlingBusy(f.agent, "POST", "/events", retiredNote(f.publicThread, []string{"thread:" + f.publicThread}, "during settling"))
	retiredAccessDrain(t, f.ws)
	f.write(f.owner, "POST", "/docs/"+docID+"/purge", map[string]any{}, 200)

	// Asks: an agent asks the owner on a public card; the owner answers
	// through the response-mutation transaction; the intruder cannot.
	ask := map[string]any{"type": "human_attention_requested", "thread_id": f.publicThread, "summary": "Ship it?",
		"refs": []string{"thread:" + f.publicThread, "card:" + f.publicCard},
		"payload": map[string]any{"kind": "ask", "title": "Ship it?", "subject_ref": "card:" + f.publicCard, "requester_actor_id": f.agent.ActorID,
			"recipient_actor_id": f.owner.ActorID, "response_proposals": []string{"Proceed", "Wait"}, "delivery": "none"},
		"provenance": map[string]any{"sources": []string{"inferred"}}}
	posted := retiredNested(f.write(f.agent, "POST", "/events", map[string]any{"event": ask}, 201), "event")
	item, ok := deriveHumanAttentionInboxItem(posted)
	if !ok {
		t.Fatalf("ask produced no inbox item: %v", posted)
	}
	composed := f.write(f.owner, "POST", "/inbox/threads", map[string]any{
		"subject":     "Retired inbox thread",
		"body":        "Checking inbox compose and detail on a retired workspace.",
		"to_actor_id": f.agent.ActorID,
		"subject_ref": "card:" + f.publicCard,
	}, 201)
	inboxThreadID := anyString(retiredNested(composed, "thread")["thread_id"])
	if inboxThreadID == "" {
		t.Fatalf("compose inbox thread returned no thread id: %v", composed)
	}
	f.expect(f.owner, "GET", "/inbox/threads", nil, 200)
	f.expect(f.owner, "GET", "/inbox/threads/"+inboxThreadID, nil, 200)
	f.expect(f.intruder, "GET", "/inbox/threads/"+f.privateThread, nil, 404)
	f.expect(f.intruder, "POST", "/inbox/"+item.ID+"/respond", map[string]any{"response_text": "Not mine", "outcome": "answered", "notify_mode": "none"}, 403, 404)
	f.write(f.owner, "POST", "/inbox/"+item.ID+"/respond", map[string]any{"response_text": "Proceed", "outcome": "answered", "notify_mode": "none"}, 201)

	// Concurrent background drain worker: private writes + immediate readbacks
	// succeed while RunPrivateAccessMaintenance drains passes concurrently.
	workerCtx, stopWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		f.ws.RunPrivateAccessMaintenance(workerCtx, func(error) {})
	}()
	for i := 0; i < 3; i++ {
		code, _ := f.do(f.owner, "POST", "/events", retiredNote(f.privateThread, []string{privateThreadRef}, "concurrent drain note"))
		if code != 201 && code != 503 {
			stopWorker()
			<-workerDone
			t.Fatalf("concurrent drain POST /events returned %d, want 201 or 503", code)
		}
		code, _ = f.do(f.owner, "POST", "/work", map[string]any{"title": "Concurrent private work", "under": f.privateCardRef})
		if code != 201 && code != 503 {
			stopWorker()
			<-workerDone
			t.Fatalf("concurrent drain POST /work returned %d, want 201 or 503", code)
		}
	}
	stopWorker()
	<-workerDone
	retiredAccessDrain(t, f.ws)

	// Agent wakeups and notifications read the receipt projections.
	f.expect(f.agent, "GET", "/agent-notifications", nil, 200)
	ctx := context.Background()
	scoped := primitives.WithReadTickSnapshot(primitives.WithAccessScope(primitives.WithPrivateAccessIndex(ctx), primitives.AccessScope{ActorID: f.agent.ActorID}))
	cursor, err := f.store.ReceiptStreamCursor(scoped, f.publicThread, "", func(primitives.AgentWakeup) bool { return true })
	if err != nil {
		t.Fatalf("receipt stream cursor: %v", err)
	}
	if _, err := f.store.ListReceiptStreamPage(scoped, f.publicThread, cursor); err != nil {
		t.Fatalf("receipt stream page: %v", err)
	}

	// Background clocks, wired exactly as anx-core wires its maintenance loops.
	retiredAccessDrain(t, f.ws)
	clockCtx := primitives.WithServingPrivateAccessIndex(ctx)
	tracking := &WorkTrackingClock{Store: f.store, AuthStore: f.authStore, WorkspaceName: "retired"}
	delivered := map[string]bool{}
	tracking.Notify = func(_ context.Context, n primitives.TrackingNotice) error {
		for _, card := range n.Cards {
			delivered[card.ID] = true
		}
		return nil
	}
	later := time.Now().UTC().Add(72 * time.Hour)
	for tick := 0; tick < 3; tick++ {
		if err := tracking.Step(clockCtx, later); err != nil {
			t.Fatalf("work tracking clock tick %d: %v", tick, err)
		}
		retiredAccessDrain(t, f.ws)
	}
	if !delivered[f.privateCard] || !delivered[f.publicCard] {
		t.Fatalf("work tracking clock skipped lapsed cards: %v", delivered)
	}
	f.write(f.agent, "POST", "/cards/"+anyString(public["ref"])+"/lease/acquire", map[string]any{"owner": "actor:" + f.agent.ActorID, "ttl_seconds": 60}, 200, 201)
	f.exec(`UPDATE card_leases SET expires_at='2000-01-01T00:00:00Z'`)
	lease := &CardLeaseClock{Store: f.store, AuthStore: f.authStore, WorkspaceName: "retired"}
	if err := lease.Step(clockCtx); err != nil {
		t.Fatalf("card lease clock: %v", err)
	}
	retiredAccessDrain(t, f.ws)
	var expired string
	f.must(f.ws.DB().QueryRow(`SELECT COALESCE(max(expired_event_id),'') FROM card_leases`).Scan(&expired))
	if expired == "" {
		t.Fatal("card lease clock did not expire the lapsed lease")
	}
	canRead := NewEscalationReadCheck(f.store)
	askID := anyString(posted["id"])
	if !canRead(clockCtx, f.owner.ActorID, askID) {
		t.Fatal("escalation read check denied the ask's recipient")
	}
	var privateEvent string
	f.must(f.ws.DB().QueryRow(`SELECT id FROM events WHERE thread_id=? ORDER BY ts LIMIT 1`, f.privateThread).Scan(&privateEvent))
	if canRead(clockCtx, f.intruder.ActorID, privateEvent) {
		t.Fatal("escalation read check exposed a private event")
	}
	if !canRead(clockCtx, f.owner.ActorID, privateEvent) {
		t.Fatal("escalation read check denied the private event's owner")
	}

	// One bounded batch of every storage and primitive maintenance worker the
	// serving process runs, on the same context wiring.
	batches := map[string]func(context.Context) (bool, error){
		"ask_subjects":     f.ws.MaintainAskSubjectsBatch,
		"auth_audit":       f.ws.MaintainAuthAuditAccessBatch,
		"card_manifest":    f.ws.MaintainCardManifestBatch,
		"comment_search":   f.ws.MaintainCommentSearchBatch,
		"document_history": f.ws.MaintainDocumentAccessHistoryBatch,
		"scope_inbox":      f.ws.MaintainScopeInboxBatch,
		"document_search":  f.store.MaintainDocumentSearchBatch,
		"inbox_lifecycle":  func(c context.Context) (bool, error) { return f.ws.MaintainInboxLifecycleBatch(c, 50) },
		"ask_lifecycle":    func(c context.Context) (bool, error) { return true, f.store.MaintainAskLifecycleBatch(c) },
		"brief":            func(c context.Context) (bool, error) { return f.store.RefreshBriefInitiatives(c, 50) },
		"work_tracking":    func(c context.Context) (bool, error) { return true, f.store.MaintainWorkTracking(c, later) },
	}
	for name, batch := range batches {
		if _, err := batch(clockCtx); err != nil {
			t.Fatalf("%s maintenance batch on the retired workspace: %v", name, err)
		}
	}
	f.assertRetired()
}
