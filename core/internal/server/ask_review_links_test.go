package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/schema"
	"agent-nexus-reviewlinks"
)

func TestReviewLinksHTTP(t *testing.T) {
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
	maintainer := NewProjectionMaintainer(ProjectionMaintainerConfig{PrimitiveStore: store, Contract: contract, SystemActorID: actors.SystemActorID})
	handler := NewHandler(contract.Version, WithPrimitiveStore(store), WithSchemaContract(contract), WithActorRegistry(registry), WithProjectionMaintainer(maintainer))

	agent := auth.Principal{ActorID: "review-agent", PrincipalKind: string(auth.PrincipalKindAgent)}
	human := auth.Principal{ActorID: "review-human", PrincipalKind: string(auth.PrincipalKindHuman)}
	for _, principal := range []auth.Principal{agent, human} {
		if _, err := registry.EnsureRegistered(ctx, actors.Actor{ID: principal.ActorID, DisplayName: principal.ActorID}); err != nil {
			t.Fatal(err)
		}
	}
	card, err := store.CreateWork(ctx, agent.ActorID, "", map[string]any{"title": "Review links task"})
	if err != nil {
		t.Fatal(err)
	}
	threadID := anyString(card["thread_id"])
	ref := anyString(card["ref"])
	event := func(p auth.Principal, title string, fields map[string]any) map[string]any {
		payload := map[string]any{
			"kind": "ask", "title": title, "requester_actor_id": p.ActorID,
			"recipient_actor_id": human.ActorID, "subject_ref": ref,
			"response_proposals": []string{"Proceed", "Wait"},
		}
		for key, value := range fields {
			payload[key] = value
		}
		return map[string]any{
			"type": "human_attention_requested", "thread_id": threadID, "summary": title,
			"refs": []string{"thread:" + threadID, ref}, "payload": payload,
			"provenance": map[string]any{"sources": []string{"inferred"}},
		}
	}
	call := func(method, path string, p auth.Principal, body map[string]any, want int) map[string]any {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		cacheAuthenticatedPrincipal(req, &p)
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, out.Code, want, out.Body)
		}
		var response map[string]any
		if err := json.Unmarshal(out.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response
	}
	file := func(p auth.Principal, title string, fields map[string]any, want int) map[string]any {
		t.Helper()
		return call(http.MethodPost, "/events", p, map[string]any{"event": event(p, title, fields)}, want)
	}
	checkLinks := func(data map[string]any, want string) {
		t.Helper()
		links, ok := data["review_links"].([]any)
		if !ok || len(links) != 1 || links[0].(map[string]any)["url"] != want {
			t.Fatalf("review_links = %v, want %s", data["review_links"], want)
		}
	}

	t.Setenv("ANX_ASK_REVIEW_LINKS", "")
	defaultWarned := file(agent, "Approve the unlinked screen?", nil, 201)
	defaultWarnings, _ := defaultWarned["warnings"].([]any)
	if len(defaultWarnings) != 1 || defaultWarnings[0].(map[string]any)["code"] != reviewlinks.RequiredCode {
		t.Fatalf("default mode warnings = %v", defaultWarned["warnings"])
	}

	t.Setenv("ANX_ASK_REVIEW_LINKS", "enforce")
	missing := file(agent, "Approve PR #10?", nil, 422)
	if err := missing["error"].(map[string]any); err["code"] != reviewlinks.RequiredCode || err["message"] != reviewlinks.RequiredMessage {
		t.Fatalf("missing link error: %v", err)
	}
	file(agent, "Approve PR #11?", map[string]any{"review_links_waived": "Too short"}, 400)
	file(agent, "Approve PR #11?", map[string]any{"review_links_waived": "The reviewer already has the restricted link."}, 201)
	file(human, "Approve the preview?", nil, 201)

	const pull = "https://github.com/example/checkout/pull/12"
	created := file(agent, "Approve PR #12?", map[string]any{"situation": "Read " + pull + "."}, 201)
	checkLinks(created["event"].(map[string]any)["payload"].(map[string]any), pull)

	members := []map[string]any{event(agent, "Review the build?", nil), event(agent, "Approve the screenshot?", nil)}
	call(http.MethodPost, "/asks/batch", agent, map[string]any{"asks": members}, 422)
	batch := call(http.MethodPost, "/asks/batch", agent, map[string]any{
		"asks": members,
		"context": map[string]any{"situation": "The capture and build are in the preview.", "review_links": []map[string]any{
			{"label": "Release preview", "url": "https://example.org/preview"},
		}},
	}, 201)
	member := batch["events"].([]any)[0].(map[string]any)["payload"].(map[string]any)
	checkLinks(member["batch_context"].(map[string]any), "https://example.org/preview")

	t.Setenv("ANX_ASK_REVIEW_LINKS", "warn")
	request := map[string]any{"request_key": "missing-doc", "event": event(agent, "Approve the draft doc?", nil)}
	warned := call(http.MethodPost, "/events", agent, request, 201)
	warnings := warned["warnings"].([]any)
	if len(warnings) != 1 || warnings[0].(map[string]any)["code"] != reviewlinks.RequiredCode {
		t.Fatalf("warnings = %v", warnings)
	}
	t.Setenv("ANX_ASK_REVIEW_LINKS", "off")
	replayed := call(http.MethodPost, "/events", agent, request, 201)
	if fmt.Sprint(replayed["warnings"]) != fmt.Sprint(warnings) {
		t.Fatalf("retry lost the original warnings: %v", replayed)
	}
	silent := file(agent, "Review the unavailable mockup?", nil, 201)
	if silent["warnings"] != nil {
		t.Fatalf("off mode attached warnings: %v", silent["warnings"])
	}
	t.Setenv("ANX_ASK_REVIEW_LINKS", "")

	const legacyPR = "https://github.com/example/checkout/pull/42"
	legacy, err := store.AppendEvent(ctx, agent.ActorID, event(agent, "Review the older preview?", map[string]any{
		"evidence": []map[string]any{{"label": "Legacy PR", "url": legacyPR}},
		"body":     "Another URL in old prose https://example.org/never-scan-on-read",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := maintainer.RefreshThread(ctx, threadID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	rows := call(http.MethodGet, "/inbox", human, nil, 200)["items"].([]any)
	var inboxID string
	for _, raw := range rows {
		item := raw.(map[string]any)
		if item["title"] == "Review the older preview?" {
			inboxID = anyString(item["id"])
			checkLinks(item, legacyPR)
		}
	}
	if inboxID == "" {
		t.Fatal("legacy ask missing from inbox")
	}
	detail := call(http.MethodGet, "/inbox/"+url.PathEscape(inboxID), human, nil, 200)
	checkLinks(detail["item"].(map[string]any), legacyPR)
	lookup := call(http.MethodGet, "/brief/decisions/"+url.PathEscape(inboxID), human, nil, 200)
	checkLinks(lookup["decision"].(map[string]any), legacyPR)
	state := call(http.MethodGet, "/asks/"+url.PathEscape(anyString(legacy["ref"]))+"/presentation", human, nil, 200)
	checkLinks(state, legacyPR)
}
