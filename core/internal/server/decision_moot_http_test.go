package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/schema"
)

// End to end over the real write path: an agent files an ask naming the card
// by handle, then a human records a decision exactly as anx note --decided-by
// posts it (POST /events message_posted naming the card by id). The open ask
// must carry possibly_moot code subject_decided on GET /inbox, on the
// GET /inbox/threads summary, and on GET /brief/decisions.
func TestSubjectDecidedOverRealNoteWritePath(t *testing.T) {
	requireIntegrationTest(t)
	ctx := context.Background()
	workspace, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = workspace.Close() })
	contract, err := schema.Load(filepath.Join("..", "..", "..", "contracts", "anx-schema.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	store := primitives.NewStore(workspace.DB(), blob.NewFilesystemBackend(workspace.Layout().ArtifactContentDir), workspace.Layout().ArtifactContentDir)
	registry := actors.NewStore(workspace.DB())
	maintainer := NewProjectionMaintainer(ProjectionMaintainerConfig{PrimitiveStore: store, Contract: contract, InboxRiskHorizon: defaultInboxRiskHorizon, DirtyBatchSize: 100, SystemActorID: actors.SystemActorID})
	handler := newProjectionMaintainerAutoStepHandler(NewHandler(contract.Version, WithPrimitiveStore(store), WithSchemaContract(contract), WithActorRegistry(registry), WithProjectionMaintainer(maintainer)), maintainer)

	agent := auth.Principal{ActorID: "moot-agent", PrincipalKind: string(auth.PrincipalKindAgent)}
	human := auth.Principal{ActorID: "moot-human", PrincipalKind: string(auth.PrincipalKindHuman)}
	for _, p := range []auth.Principal{agent, human} {
		if _, err := registry.EnsureRegistered(ctx, actors.Actor{ID: p.ActorID, DisplayName: p.ActorID}); err != nil {
			t.Fatal(err)
		}
	}
	card, err := store.CreateWork(ctx, agent.ActorID, "", map[string]any{"title": "Quarterly budget"})
	if err != nil {
		t.Fatal(err)
	}
	threadID, handleRef, cardID := anyString(card["thread_id"]), anyString(card["ref"]), anyString(card["id"])
	if handleRef == "card:"+cardID {
		t.Fatalf("the regression needs distinct handle and id spellings: %s", handleRef)
	}
	call := func(method, path string, p auth.Principal, body any) map[string]any {
		t.Helper()
		var reader *bytes.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(raw)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
		cacheAuthenticatedPrincipal(req, &p)
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		if out.Code/100 != 2 {
			t.Fatalf("%s %s = %d: %s", method, path, out.Code, out.Body)
		}
		var response map[string]any
		if err := json.Unmarshal(out.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response
	}
	filed := call(http.MethodPost, "/events", agent, map[string]any{"event": map[string]any{
		"type": "human_attention_requested", "thread_id": threadID, "summary": "Approve the Q3 budget?",
		"refs": []string{"thread:" + threadID, handleRef},
		"payload": map[string]any{
			"kind": "ask", "title": "Approve the Q3 budget?", "requester_actor_id": agent.ActorID,
			"recipient_actor_id": human.ActorID, "subject_ref": handleRef, "response_proposals": []string{"Approve", "Hold"},
		},
		"provenance": map[string]any{"sources": []string{"inferred"}},
	}})
	askRef := anyString(filed["event"].(map[string]any)["ref"])

	moot := func(stage string) map[string]any {
		t.Helper()
		var inboxFlag, threadFlag, briefFlag map[string]any
		for _, raw := range call(http.MethodGet, "/inbox", human, nil)["items"].([]any) {
			item := raw.(map[string]any)
			if anyString(item["subject_ref"]) == handleRef && anyString(item["kind"]) == "ask" {
				inboxFlag, _ = item["possibly_moot"].(map[string]any)
			}
		}
		for _, raw := range call(http.MethodGet, "/inbox/threads?mailbox=inbox", human, nil)["threads"].([]any) {
			thread := raw.(map[string]any)
			if thread["has_open_proposal"] == true && anyString(thread["subject_ref"]) == handleRef {
				threadFlag, _ = thread["possibly_moot"].(map[string]any)
			}
		}
		for _, raw := range call(http.MethodGet, "/brief/decisions", human, nil)["decisions"].([]any) {
			decision := raw.(map[string]any)
			if strings.TrimPrefix(anyString(decision["event_ref"]), "event:") != "" {
				briefFlag, _ = decision["possibly_moot"].(map[string]any)
			}
		}
		flags := map[string]any{"inbox": inboxFlag, "threads": threadFlag, "brief": briefFlag}
		t.Logf("%s ask=%s flags=%v", stage, askRef, flags)
		return flags
	}
	for surface, flag := range moot("before") {
		if flag.(map[string]any)["code"] != nil {
			t.Fatalf("%s flagged before any decision: %v", surface, flag)
		}
	}

	time.Sleep(10 * time.Millisecond)
	// The exact body cli/internal/app/loop_tier.go runNote builds through
	// buildMessagePostedBody and cardMessageTarget: card:<id>, not the handle.
	call(http.MethodPost, "/events", human, map[string]any{"actor_id": human.ActorID, "event": map[string]any{
		"type": "message_posted", "actor_id": human.ActorID, "thread_id": threadID, "thread_ref": "thread:" + threadID,
		"refs": []string{"card:" + cardID, "thread:" + threadID}, "summary": "Approved in the budget call",
		"payload": map[string]any{
			"kind": "card_message", "text": "Approved in the budget call", "subject_ref": "card:" + cardID,
			"subject_kind": "card", "subject_id": cardID, "decided_by": "Ada",
		},
		"provenance": map[string]any{"sources": []any{"event:anx-cli"}},
	}})

	for surface, raw := range moot("after") {
		flag, _ := raw.(map[string]any)
		if flag["flagged"] != true || flag["code"] != "subject_decided" || flag["decided_by"] != "Ada" || !strings.HasPrefix(anyString(flag["note_ref"]), "event:") {
			t.Fatalf("%s did not flag subject_decided on real data: %v", surface, flag)
		}
	}
}
