package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Git-on-my-level/agent-nexus/mcp/catalog"
	"github.com/Git-on-my-level/agent-nexus/mcp/protocol"
)

func TestAccessAndSummaryRejectUnsupportedArgumentsBeforeHTTP(t *testing.T) {
	cat := generatedTestCatalog(t, catalog.DefaultAllowedClassifications())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid arguments reached the workspace")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	exec := NewWorkspaceExecutor(server.URL, Options{})
	for _, tt := range []struct {
		name string
		id   string
		args map[string]any
	}{
		{"unsupported retry key", "auth.access-requests.request", map[string]any{
			"body": map[string]any{"grant": "auth-admin", "reason": "Maintain authentication"}, "idempotency_key": "retry-1",
		}},
		{"negative limit", "inbox.summary", map[string]any{"query": map[string]any{"limit": -1}}},
		{"above maximum", "inbox.summary", map[string]any{"query": map[string]any{"limit": 51}}},
		{"fractional limit", "inbox.summary", map[string]any{"query": map[string]any{"limit": 0.5}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tool, ok := cat.Lookup(catalog.ToolName(tt.id))
			if !ok {
				t.Fatalf("missing tool %s", tt.id)
			}
			_, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tool, Arguments: tt.args})
			if err == nil || !strings.Contains(err.Error(), "idempotency_key") && !strings.Contains(err.Error(), "query.limit") {
				t.Fatalf("expected argument validation error, got %v", err)
			}
		})
	}
}

func TestWorkspaceExecutorExecutesReadWithBoundedDefaultLimit(t *testing.T) {
	var gotAuth string
	var gotLimit string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/cards" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		gotAuth = r.Header.Get("Authorization")
		gotLimit = r.URL.Query().Get("limit")
		writeJSON(t, w, http.StatusOK, map[string]any{
			"card":        map[string]any{"id": "card-1"},
			"next_cursor": "cursor-2",
		})
	}))
	defer server.Close()

	exec := NewWorkspaceExecutor(server.URL, Options{Auth: AuthContext{BearerToken: "workspace-token"}})
	result, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{
		Tool:      testTool(t, "cards.list"),
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if gotAuth != "Bearer workspace-token" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if gotLimit != "50" {
		t.Fatalf("default limit = %q, want 50", gotLimit)
	}
	if result.CommandID != "cards.list" || result.Status != "ok" {
		t.Fatalf("unexpected result envelope: %#v", result)
	}
	if result.Pagination["next_cursor"] != "cursor-2" {
		t.Fatalf("pagination = %#v", result.Pagination)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "defaulted query.limit") {
		t.Fatalf("warnings = %#v", result.Warnings)
	}
}

func TestWorkspaceExecutorExecutesWriteAndPropagatesIdempotency(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/boards" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		if got := r.Header.Get("Idempotency-Key"); got != "idem-1" {
			t.Fatalf("Idempotency-Key = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["request_key"] != "idem-1" {
			t.Fatalf("request_key = %#v, want idem-1; body=%#v", body["request_key"], body)
		}
		writeJSON(t, w, http.StatusCreated, map[string]any{"board": map[string]any{"id": "board-1"}})
	}))
	defer server.Close()

	exec := NewWorkspaceExecutor(server.URL, Options{})
	result, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{
		Tool: testTool(t, "boards.create"),
		Arguments: map[string]any{
			"body":            map[string]any{"title": "Launch"},
			"idempotency_key": "idem-1",
		},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.CommandID != "boards.create" {
		t.Fatalf("command_id = %q", result.CommandID)
	}
}

func TestWorkspaceExecutorExecutesPatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/cards/card-1" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		writeJSON(t, w, http.StatusOK, map[string]any{"card": map[string]any{"id": "card-1", "title": "Updated"}})
	}))
	defer server.Close()

	exec := NewWorkspaceExecutor(server.URL, Options{})
	_, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{
		Tool: testTool(t, "cards.patch"),
		Arguments: map[string]any{
			"path": map[string]any{"card_id": "card-1"},
			"body": map[string]any{"title": "Updated"},
		},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
}

func TestWorkspaceExecutorRepresentativeCommandGroups(t *testing.T) {
	t.Setenv("AGENTCTL_EXECUTION_ID", "")
	tests := []struct {
		name          string
		commandID     string
		arguments     map[string]any
		wantMethod    string
		wantPath      string
		wantQuery     map[string]string
		wantBodyField map[string]any
	}{
		{
			name:       "actors admin read",
			commandID:  "actors.list",
			wantMethod: http.MethodGet,
			wantPath:   "/actors",
			wantQuery:  map[string]string{"limit": "50"},
		},
		{
			name:       "agent notifications read",
			commandID:  "agent.notifications.list",
			wantMethod: http.MethodGet,
			wantPath:   "/agent-notifications",
		},
		{
			name:       "agent notifications write",
			commandID:  "agent.notifications.read",
			arguments:  map[string]any{"body": map[string]any{"notification_ids": []any{"note-1"}}},
			wantMethod: http.MethodPost,
			wantPath:   "/agent-notifications/read",
		},
		{
			name:       "agents me read",
			commandID:  "agents.me.get",
			wantMethod: http.MethodGet,
			wantPath:   "/agents/me",
		},
		{
			name:          "agents me presence",
			commandID:     "agents.me.presence",
			arguments:     map[string]any{"body": map[string]any{"current_card_ref": "card:tune-combat", "note": "testing parry window"}},
			wantMethod:    http.MethodPatch,
			wantPath:      "/agents/me/presence",
			wantBodyField: map[string]any{"current_card_ref": "card:tune-combat"},
		},
		{
			name:       "artifacts read",
			commandID:  "artifacts.get",
			arguments:  map[string]any{"path": map[string]any{"artifact_id": "artifact-1"}},
			wantMethod: http.MethodGet,
			wantPath:   "/artifacts/artifact-1",
		},
		{
			name:          "self scoped access request",
			commandID:     "auth.access-requests.request",
			arguments:     map[string]any{"body": map[string]any{"grant": "auth-admin", "reason": "Maintain workspace authentication"}},
			wantMethod:    http.MethodPost,
			wantPath:      "/auth/access-requests",
			wantBodyField: map[string]any{"grant": "auth-admin", "reason": "Maintain workspace authentication"},
		},
		{
			name:          "self scoped multi-grant access request",
			commandID:     "auth.access-requests.request",
			arguments:     map[string]any{"body": map[string]any{"grants": []any{"asks.triage", "asks.answer_under_ruling"}, "reason": "Triage the backlog"}},
			wantMethod:    http.MethodPost,
			wantPath:      "/auth/access-requests",
			wantBodyField: map[string]any{"reason": "Triage the backlog"},
		},
		{
			name:          "cards write",
			commandID:     "cards.create",
			arguments:     map[string]any{"body": map[string]any{"board_id": "board-1", "card": map[string]any{"title": "Do it"}}},
			wantMethod:    http.MethodPost,
			wantPath:      "/cards",
			wantBodyField: map[string]any{"board_id": "board-1", "card.title": "Do it"},
		},
		{
			name:          "card revisions write",
			commandID:     "cards.revisions.create",
			arguments:     map[string]any{"path": map[string]any{"card_id": "card-1"}, "body": map[string]any{"revision": map[string]any{"summary": "Updated", "title": "Card v2"}, "if_base_revision": "rev-1"}},
			wantMethod:    http.MethodPost,
			wantPath:      "/cards/card-1/revisions",
			wantBodyField: map[string]any{"revision.summary": "Updated"},
		},
		{
			name:          "doc revisions write",
			commandID:     "docs.revisions.create",
			arguments:     map[string]any{"path": map[string]any{"document_id": "doc-1"}, "body": map[string]any{"content": "body", "content_type": "text", "if_base_revision": "rev-1"}},
			wantMethod:    http.MethodPost,
			wantPath:      "/docs/doc-1/revisions",
			wantBodyField: map[string]any{"content_type": "text"},
		},
		{
			name:          "events bounded write",
			commandID:     "events.create",
			arguments:     map[string]any{"body": map[string]any{"event": map[string]any{"actor_id": "actor-1", "provenance": map[string]any{"sources": []any{}}, "refs": []any{}, "summary": "noted", "type": "custom"}}},
			wantMethod:    http.MethodPost,
			wantPath:      "/events",
			wantBodyField: map[string]any{"event.type": "custom"},
		},
		{
			name:       "events bounded read",
			commandID:  "events.list",
			wantMethod: http.MethodGet,
			wantPath:   "/events",
			wantQuery:  map[string]string{"limit": "50"},
		},
		{
			name:       "inbox read",
			commandID:  "inbox.get",
			arguments:  map[string]any{"path": map[string]any{"inbox_id": "inbox-1"}},
			wantMethod: http.MethodGet,
			wantPath:   "/inbox/inbox-1",
		},
		{
			name:       "meta read",
			commandID:  "meta.commands.get",
			arguments:  map[string]any{"path": map[string]any{"command_id": "cards.get"}},
			wantMethod: http.MethodGet,
			wantPath:   "/meta/commands/cards.get",
		},
		{
			name:       "bounded inbox summary",
			commandID:  "inbox.summary",
			arguments:  map[string]any{"query": map[string]any{"limit": 3}},
			wantMethod: http.MethodGet,
			wantPath:   "/inbox/summary",
			wantQuery:  map[string]string{"limit": "3"},
		},
		{
			name:       "inbox summary server default",
			commandID:  "inbox.summary",
			wantMethod: http.MethodGet,
			wantPath:   "/inbox/summary",
			wantQuery:  map[string]string{"limit": ""},
		},
		{
			name:       "inbox summary count only",
			commandID:  "inbox.summary",
			arguments:  map[string]any{"query": map[string]any{"limit": 0}},
			wantMethod: http.MethodGet,
			wantPath:   "/inbox/summary",
			wantQuery:  map[string]string{"limit": "0"},
		},
		{
			name:       "inbox summary maximum",
			commandID:  "inbox.summary",
			arguments:  map[string]any{"query": map[string]any{"limit": 50}},
			wantMethod: http.MethodGet,
			wantPath:   "/inbox/summary",
			wantQuery:  map[string]string{"limit": "50"},
		},
		{
			name:       "topics timeline",
			commandID:  "topics.timeline",
			arguments:  map[string]any{"path": map[string]any{"topic_id": "topic-1"}},
			wantMethod: http.MethodGet,
			wantPath:   "/topics/topic-1/timeline",
			wantQuery:  map[string]string{"limit": "50"},
		},
		{
			name:       "threads projection read",
			commandID:  "threads.context",
			arguments:  map[string]any{"path": map[string]any{"thread_id": "thread-1"}},
			wantMethod: http.MethodGet,
			wantPath:   "/threads/thread-1/context",
		},
		{
			name:       "usage admin summary",
			commandID:  "usage.summary.v1",
			wantMethod: http.MethodGet,
			wantPath:   "/v1/usage/summary",
		},
	}

	cat := generatedTestCatalog(t, map[string]bool{
		catalog.ClassificationExposedRead:  true,
		catalog.ClassificationExposedWrite: true,
		catalog.ClassificationGatedAdmin:   true,
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.commandID == "cards.create" && r.Method == "GET" && r.URL.Path == "/work" {
					fmt.Fprint(w, `{"work":[]}`)
					return
				}
				if r.Method != tt.wantMethod || r.URL.Path != tt.wantPath {
					t.Fatalf("unexpected request %s %s, want %s %s", r.Method, r.URL.String(), tt.wantMethod, tt.wantPath)
				}
				for key, want := range tt.wantQuery {
					if got := r.URL.Query().Get(key); got != want {
						t.Fatalf("query %s = %q, want %q", key, got, want)
					}
				}
				if len(tt.wantBodyField) > 0 {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatalf("decode body: %v", err)
					}
					for key, want := range tt.wantBodyField {
						var got any = body
						for _, part := range strings.Split(key, ".") {
							object, _ := got.(map[string]any)
							got = object[part]
						}
						if got != want {
							t.Fatalf("body.%s = %#v, want %#v; body=%#v", key, got, want, body)
						}
					}
				}
				writeJSON(t, w, http.StatusOK, map[string]any{"ok": true})
			}))
			defer server.Close()

			tool, ok := cat.Lookup(catalog.ToolName(tt.commandID))
			if !ok {
				t.Fatalf("missing generated test tool %s", tt.commandID)
			}
			exec := NewWorkspaceExecutor(server.URL, Options{})
			if _, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tool, Arguments: tt.arguments}); err != nil {
				t.Fatalf("CallTool() error = %v", err)
			}
		})
	}
}

func TestWorkspaceExecutorArgumentValidation(t *testing.T) {
	exec := NewWorkspaceExecutor("http://127.0.0.1", Options{})
	tests := []struct {
		name      string
		tool      catalog.Tool
		arguments map[string]any
		want      string
	}{
		{
			name:      "missing path",
			tool:      testTool(t, "cards.get"),
			arguments: map[string]any{},
			want:      "path is required",
		},
		{
			name:      "query too large",
			tool:      testTool(t, "cards.list"),
			arguments: map[string]any{"query": map[string]any{"limit": 1000}},
			want:      "query.limit must be between",
		},
		{
			name:      "body not accepted",
			tool:      testTool(t, "cards.get"),
			arguments: map[string]any{"path": map[string]any{"card_id": "card-1"}, "body": map[string]any{"title": "bad"}},
			want:      "body arguments are not accepted",
		},
		{
			name:      "required body",
			tool:      testTool(t, "boards.create.required"),
			arguments: map[string]any{"body": map[string]any{}},
			want:      "missing body.title",
		},
		{
			name:      "body type mismatch",
			tool:      testTool(t, "boards.create.required"),
			arguments: map[string]any{"body": map[string]any{"title": 123}},
			want:      "body.title must be a string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tt.tool, Arguments: tt.arguments})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestWorkspaceExecutorRedactsSensitiveResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]any{
			"access_token":  "access-123",
			"refresh_token": "refresh-123",
			"invite_token":  "invite-123",
			"private_key":   "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----",
			"environment":   "ANX_SECRET=value\nPATH=/bin",
			"nested":        map[string]any{"secret_value": "secret-123"},
		})
	}))
	defer server.Close()

	cat := testCatalog(t)
	exec := NewWorkspaceExecutor(server.URL, Options{})
	mcp := protocol.NewServer(cat, exec, protocol.Options{})
	raw, err := mcp.Handle(context.Background(), mustJSON(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "anx_cards_get",
			"arguments": map[string]any{"path": map[string]any{"card_id": "card-1"}},
		},
	}))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	text := string(raw)
	for _, leaked := range []string{"access-123", "refresh-123", "invite-123", "BEGIN PRIVATE KEY", "ANX_SECRET", "secret-123"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("MCP response leaked %q: %s", leaked, text)
		}
	}
}

func TestWorkspaceExecutorRedactsSecretRevealValueResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/secrets/reveal-batch" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"secrets": []any{
				map[string]any{"name": "db_password", "value": "batch-secret"},
			},
			"metadata": map[string]any{"value": "metadata-secret"},
		})
	}))
	defer server.Close()

	allowed := catalog.DefaultAllowedClassifications()
	allowed[catalog.ClassificationGatedSensitive] = true
	cat := generatedTestCatalog(t, allowed)
	exec := NewWorkspaceExecutor(server.URL, Options{})
	mcp := protocol.NewServer(cat, exec, protocol.Options{})
	raw, err := mcp.Handle(context.Background(), mustJSON(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "anx_secrets_reveal_batch",
			"arguments": map[string]any{
				"body": map[string]any{"names": []any{"db_password"}},
			},
		},
	}))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	text := string(raw)
	for _, leaked := range []string{"batch-secret", "metadata-secret"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("MCP response leaked %q: %s", leaked, text)
		}
	}
	if !strings.Contains(text, "[REDACTED]") {
		t.Fatalf("MCP response did not include redaction marker: %s", text)
	}
}

func TestWorkspaceExecutorRejectsStreamingResponseOverCap(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 32; i++ {
			if _, err := w.Write([]byte(`{"token":"SENSITIVE-STREAM-PAYLOAD"}`)); err != nil {
				return
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}
	}))
	defer server.Close()

	exec := NewWorkspaceExecutor(server.URL, Options{MaxResponseBytes: 64})
	_, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{
		Tool:      testTool(t, "cards.get"),
		Arguments: map[string]any{"path": map[string]any{"card_id": "card-1"}},
	})
	if err == nil {
		t.Fatal("expected oversized response error")
	}
	var toolErr protocol.ToolError
	if !asToolError(err, &toolErr) {
		t.Fatalf("error type = %T, want protocol.ToolError", err)
	}
	if toolErr.Code != "workspace_response_too_large" {
		t.Fatalf("code = %q, want workspace_response_too_large", toolErr.Code)
	}
	if strings.Contains(err.Error(), "SENSITIVE-STREAM-PAYLOAD") {
		t.Fatalf("oversized response content leaked into error: %v", err)
	}
}

func TestWorkspaceExecutorOversizedResponseDoesNotLeakThroughMCP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		for i := 0; i < 32; i++ {
			if _, err := w.Write([]byte(`{"access_token":"OVERSIZED-SECRET-TOKEN"}`)); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	cat := testCatalog(t)
	exec := NewWorkspaceExecutor(server.URL, Options{MaxResponseBytesByCommand: map[string]int64{"cards.get": 64}})
	mcp := protocol.NewServer(cat, exec, protocol.Options{})
	raw, err := mcp.Handle(context.Background(), mustJSON(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "anx_cards_get",
			"arguments": map[string]any{"path": map[string]any{"card_id": "card-1"}},
		},
	}))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "workspace_response_too_large") {
		t.Fatalf("MCP response missing stable oversized error: %s", text)
	}
	if strings.Contains(text, "OVERSIZED-SECRET-TOKEN") || strings.Contains(text, "access_token") {
		t.Fatalf("MCP response leaked oversized payload: %s", text)
	}
	if strings.Contains(text, "structuredContent") || strings.Contains(text, `"content"`) {
		t.Fatalf("MCP oversized error included tool result content: %s", text)
	}
}

func TestWorkspaceExecutorShapesUpstreamErrors(t *testing.T) {
	statuses := map[int]string{
		http.StatusBadRequest:          "invalid_arguments",
		http.StatusUnauthorized:        "workspace_auth_failed",
		http.StatusForbidden:           "workspace_auth_failed",
		http.StatusNotFound:            "workspace_error",
		http.StatusConflict:            "workspace_error",
		http.StatusTooManyRequests:     "rate_limited",
		http.StatusInternalServerError: "workspace_error",
	}
	for status, wantCode := range statuses {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, status, map[string]any{
					"code":          "upstream_code",
					"message":       "failed with Bearer secret-token",
					"access_token":  "must-not-leak",
					"refresh_token": "must-not-leak",
				})
			}))
			defer server.Close()

			exec := NewWorkspaceExecutor(server.URL, Options{})
			_, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{
				Tool:      testTool(t, "cards.get"),
				Arguments: map[string]any{"path": map[string]any{"card_id": "card-1"}},
			})
			if err == nil {
				t.Fatal("expected error")
			}
			var toolErr protocol.ToolError
			if !asToolError(err, &toolErr) {
				t.Fatalf("error type = %T, want protocol.ToolError", err)
			}
			if toolErr.Code != wantCode {
				t.Fatalf("code = %q, want %q; err=%v", toolErr.Code, wantCode, err)
			}
			for _, leaked := range []string{"secret-token", "must-not-leak"} {
				if strings.Contains(err.Error(), leaked) {
					t.Fatalf("error leaked %q: %v", leaked, err)
				}
			}
		})
	}
}

func asToolError(err error, target *protocol.ToolError) bool {
	if e, ok := err.(protocol.ToolError); ok {
		*target = e
		return true
	}
	return false
}

func testTool(t *testing.T, commandID string) catalog.Tool {
	t.Helper()
	tool, ok := testCatalog(t).Lookup(catalog.ToolName(commandIDForCatalog(commandID)))
	if !ok {
		t.Fatalf("missing test tool %s", commandID)
	}
	if commandID == "boards.create.required" {
		tool.Metadata.CommandID = "boards.create"
	}
	return tool
}

func commandIDForCatalog(commandID string) string {
	if commandID == "boards.create.required" {
		return commandID
	}
	return commandID
}

func testCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Build(catalog.CommandRegistry{Commands: []catalog.Command{
		{
			CommandID:  "cards.get",
			Group:      "cards",
			Method:     http.MethodGet,
			Path:       "/cards/{card_id}",
			PathParams: []string{"card_id"},
		},
		{
			CommandID: "cards.list",
			Group:     "cards",
			Method:    http.MethodGet,
			Path:      "/cards",
			InputMode: "none",
		},
		{
			CommandID:  "cards.patch",
			Group:      "cards",
			Method:     http.MethodPatch,
			Path:       "/cards/{card_id}",
			PathParams: []string{"card_id"},
			InputMode:  "json-body",
		},
		{
			CommandID: "boards.create",
			Group:     "boards",
			Method:    http.MethodPost,
			Path:      "/boards",
			InputMode: "json-body",
		},
		{
			CommandID: "boards.create.required",
			Group:     "boards",
			Method:    http.MethodPost,
			Path:      "/boards",
			InputMode: "json-body",
			BodySchema: catalog.FieldSchema{Required: []catalog.Field{
				{Name: "title", Type: "string"},
			}},
		},
	}}, catalog.Policy{
		ValidClassifications: []string{catalog.ClassificationExposedRead, catalog.ClassificationExposedWrite},
		Commands: map[string]catalog.PolicyEntry{
			"cards.get":              {Classification: catalog.ClassificationExposedRead},
			"cards.list":             {Classification: catalog.ClassificationExposedRead},
			"cards.patch":            {Classification: catalog.ClassificationExposedWrite},
			"boards.create":          {Classification: catalog.ClassificationExposedWrite},
			"boards.create.required": {Classification: catalog.ClassificationExposedWrite},
		},
	}, catalog.BuildOptions{})
	if err != nil {
		t.Fatalf("catalog.Build() error = %v", err)
	}
	return cat
}

func generatedTestCatalog(t *testing.T, allowed map[string]bool) *catalog.Catalog {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	mcpRoot := filepath.Dir(filepath.Dir(file))
	commandsFile, err := os.Open(filepath.Join(mcpRoot, "..", "contracts", "gen", "meta", "commands.json"))
	if err != nil {
		t.Fatalf("open commands metadata: %v", err)
	}
	defer commandsFile.Close()
	registry, err := catalog.LoadCommandRegistry(commandsFile)
	if err != nil {
		t.Fatalf("LoadCommandRegistry() error = %v", err)
	}
	policyFile, err := os.Open(filepath.Join(mcpRoot, "policy", "default_tool_policy.yaml"))
	if err != nil {
		t.Fatalf("open default policy: %v", err)
	}
	defer policyFile.Close()
	policy, err := catalog.LoadPolicy(policyFile)
	if err != nil {
		t.Fatalf("LoadPolicy() error = %v", err)
	}
	cat, err := catalog.Build(registry, policy, catalog.BuildOptions{AllowedClassifications: allowed})
	if err != nil {
		t.Fatalf("catalog.Build() error = %v", err)
	}
	return cat
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, payload any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}

func mustJSON(t *testing.T, payload any) []byte {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return encoded
}

func TestUnifiedObservationIdempotencyUsesCanonicalNestedField(t *testing.T) {
	cat := generatedTestCatalog(t, catalog.DefaultAllowedClassifications())
	tool, ok := cat.Lookup(catalog.ToolName("work.observations.submit"))
	if !ok {
		t.Fatal("missing observation tool")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		observation, _ := body["observation"].(map[string]any)
		if observation["idempotency_key"] != "report-1" {
			t.Errorf("canonical observation key missing: %#v", body)
		}
		if _, invented := body["request_key"]; invented {
			t.Errorf("invented root request key: %#v", body)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{"duplicate": true, "observation": map[string]any{"id": "observation-1"}})
	}))
	defer server.Close()
	executor := NewWorkspaceExecutor(server.URL, Options{})
	result, err := executor.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tool, Arguments: map[string]any{"path": map[string]any{"card_ref": "card:fixture"}, "body": map[string]any{"observation": map[string]any{"reader_id": "synthetic", "reader_revision": "v1", "observed_at": "2026-09-08T00:00:00Z", "status": "reported"}}, "idempotency_key": "report-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Result.(map[string]any)["duplicate"] != true {
		t.Errorf("duplicate lost: %#v", result)
	}
	_, err = executor.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tool, Arguments: map[string]any{"path": map[string]any{"card_ref": "card:fixture"}, "body": map[string]any{"observation": map[string]any{"idempotency_key": "different"}}, "idempotency_key": "report-1"}})
	if err == nil {
		t.Fatal("conflicting replay key accepted")
	}
}

func TestUnifiedPMDoesNotInventRequestKeysForCASActions(t *testing.T) {
	cat := generatedTestCatalog(t, catalog.DefaultAllowedClassifications())
	for _, id := range []string{"work.patch", "work.refresh.request"} {
		tool, ok := cat.Lookup(catalog.ToolName(id))
		if !ok {
			t.Fatalf("missing %s", id)
		}
		if _, advertised := tool.InputSchema["properties"].(map[string]any)["idempotency_key"]; advertised {
			t.Errorf("unsupported replay key advertised for %s", id)
		}
	}
}

func TestGroupingToolsAdvertiseReplayAndCreateSurface(t *testing.T) {
	cat := generatedTestCatalog(t, catalog.DefaultAllowedClassifications())
	for _, id := range []string{"work.create", "work.move", "work.fold", "work.unfold"} {
		tool, ok := cat.Lookup(catalog.ToolName(id))
		if !ok {
			t.Fatalf("missing %s", id)
		}
		if _, ok = tool.InputSchema["properties"].(map[string]any)["idempotency_key"]; !ok {
			t.Fatalf("replay not advertised: %s", id)
		}
	}
}

func TestGroupingMCPCreateCarriesUnderAndSurface(t *testing.T) {
	cat := generatedTestCatalog(t, catalog.DefaultAllowedClassifications())
	tool, ok := cat.Lookup(catalog.ToolName("work.create"))
	if !ok {
		t.Fatal("missing work.create")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/work" {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["under"] != "card:parent" || body["create_surface"] != "mcp" || body["request_key"] != "create-1" {
			t.Error(body)
		}
		writeJSON(t, w, 201, map[string]any{"work": map[string]any{"ref": "card:child", "parent_ref": "card:parent"}})
	}))
	defer server.Close()
	executor := NewWorkspaceExecutor(server.URL, Options{})
	_, err := executor.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tool, Arguments: map[string]any{"body": map[string]any{"title": "Child", "under": "card:parent"}, "idempotency_key": "create-1"}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAskPresentationToolsUseScopedHTTPAndPreserveRevision(t *testing.T) {
	cat := generatedTestCatalog(t, catalog.DefaultAllowedClassifications())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/asks/event:ask-1/presentation" && r.Method == "GET" {
			fmt.Fprint(w, `{"ask_id":"event:ask-1","presentation_revision":2,"presentation":{"title":"Original?"}}`)
			return
		}
		if r.URL.Path != "/asks/event:ask-1/revise" || r.Method != "POST" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["if_revision"] != float64(2) || body["request_key"] != "stable-key" {
			t.Errorf("lost CAS/replay: %#v", body)
		}
		fmt.Fprint(w, `{"ask_id":"event:ask-1","presentation_revision":3,"presentation":{"title":"Clear?"}}`)
	}))
	defer server.Close()
	exec := NewWorkspaceExecutor(server.URL, Options{})
	for _, test := range []struct {
		id   string
		args map[string]any
	}{
		{"asks.presentation.get", map[string]any{"path": map[string]any{"ask_id": "event:ask-1"}}},
		{"asks.revise", map[string]any{"path": map[string]any{"ask_id": "event:ask-1"}, "body": map[string]any{"if_revision": 2, "request_key": "stable-key", "presentation": map[string]any{"title": "Clear?"}}}},
	} {
		tool, ok := cat.Lookup(catalog.ToolName(test.id))
		if !ok {
			t.Fatalf("MCP tool missing: %s", test.id)
		}
		if _, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tool, Arguments: test.args}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAskRetirementToolPreservesAuditAndUndoFence(t *testing.T) {
	cat := generatedTestCatalog(t, catalog.DefaultAllowedClassifications())
	bodies := []map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/asks/event:ask-1/retire" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"withdrawn_as_stale","retirement_event_ref":"event:retired-1"}`)
	}))
	defer server.Close()
	exec := NewWorkspaceExecutor(server.URL, Options{})
	tool, ok := cat.Lookup(catalog.ToolName("asks.retire"))
	if !ok {
		t.Fatal("missing retirement tool")
	}
	for _, body := range []map[string]any{{"request_key": "retire-key", "reason": "No longer relevant", "evidence": []any{"card:subject"}}, {"request_key": "undo-key", "undo": true, "if_retirement": "event:retired-1"}} {
		if _, err := exec.CallTool(context.Background(), protocol.ToolCallRequest{Tool: tool, Arguments: map[string]any{"path": map[string]any{"ask_id": "event:ask-1"}, "body": body}}); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(body)
		got, _ := json.Marshal(bodies[len(bodies)-1])
		if string(raw) != string(got) {
			t.Fatalf("body changed %s -> %s", raw, got)
		}
	}
}
