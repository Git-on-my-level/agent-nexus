package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agent-nexus-cli/internal/workspaceconfig"
)

func TestParseANXLink(t *testing.T) {
	const origin = "https://anx.example"
	for _, tc := range []struct {
		path, kind, id, ref, board, event string
	}{
		{"/hosted/inbox?thread=acme%2Fmain%7Cev_123", "inbox_thread", "ev_123", "", "", ""},
		{"/hosted/inbox?thread=acme/main|ev_123", "inbox_thread", "ev_123", "", "", ""},
		{"/o/acme/w/main/inbox?thread=ev_123", "inbox_thread", "ev_123", "", "", ""},
		{"/o/acme/w/main/inbox/ev_123?box=waiting", "inbox_thread", "ev_123", "", "", ""},
		{"/ws/acme/main/inbox/threads/ev_123", "inbox_thread", "ev_123", "", "", ""},
		{"/o/acme/w/main/inbox/ruling%3Ar", "inbox_thread", "ruling:r", "", "", ""},
		{"/o/acme/w/main/r/card:ship-fix", "card", "ship-fix", "card:ship-fix", "", ""},
		{"/o/acme/w/main/r/thread:ev_123", "thread", "ev_123", "thread:ev_123", "", ""},
		{"/o/acme/w/main/r/event:ev_123", "event", "ev_123", "event:ev_123", "", ""},
		{"/ws/acme/main/r/doc:runbook", "document", "runbook", "doc:runbook", "", ""},
		{"/ws/acme/main/r/document%3Arunbook", "document", "runbook", "document:runbook", "", ""},
		{"/o/acme/w/main/boards/b?card=c", "card", "c", "", "b", ""},
		{"/o/acme/w/main/boards/b", "board", "b", "", "", ""},
		{"/o/acme/w/main/topics/t#event-e", "topic", "t", "", "", "e"},
		{"/o/acme/w/main/docs/d#event-e", "document", "d", "", "", "e"},
		{"/o/acme/w/main/docs/d/edit", "document", "d", "", "", ""},
		{"/o/acme/w/main/docs/revisions/rev_2", "document_revision", "rev_2", "document_revision:rev_2", "", ""},
		{"/o/acme/w/main/r/document:notes%2Fq3%20plan", "document", "notes/q3 plan", "document:notes/q3 plan", "", ""},
		{"/o/acme/w/main/r/card:a%3Fb%23c", "card", "a?b#c", "card:a?b#c", "", ""},
		{"/o/acme/w/main/artifacts/a", "artifact", "a", "", "", ""},
		{"/o/acme/w/main/threads/t", "thread", "t", "", "", ""},
		{"/o/acme/w/main/initiatives/card%3Alaunch", "card", "launch", "", "", ""},
		{"/o/acme/w/main/agents/x", "actor", "x", "", "", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			got, err := ParseANXLink(origin + tc.path)
			want := resourceLocator{Origin: origin, OrgSlug: "acme", WorkspaceSlug: "main", Kind: tc.kind, ID: tc.id, Ref: tc.ref, BoardID: tc.board, EventID: tc.event}
			if err != nil || got != want {
				t.Fatalf("got %+v, %v; want %+v", got, err, want)
			}
		})
	}
	for _, prefix := range []string{"topic", "board", "actor", "agent", "artifact", "document_revision", "ruling", "card_revision", "host", "run", "inbox", "series"} {
		ref := prefix + ":x"
		got, err := ParseANXLink(origin + "/o/boards/w/docs/r/" + ref)
		kind := prefix
		if prefix == "agent" {
			kind = "actor"
		}
		if err != nil || got.Kind != kind || got.ID != "x" || got.Ref != ref || got.OrgSlug != "boards" || got.WorkspaceSlug != "docs" {
			t.Errorf("%s: %+v, %v", ref, got, err)
		}
	}
	for _, raw := range []string{"/inbox?thread=ev_123", origin + "/inbox?thread=ev_123"} {
		got, err := ParseANXLink(raw)
		if err != nil || got.Kind != "inbox_thread" || got.ID != "ev_123" || got.WorkspaceSlug != "" {
			t.Errorf("%s: %+v %v", raw, got, err)
		}
	}
}

func TestANXLinkRejectsAmbiguousTargets(t *testing.T) {
	for _, path := range []string{
		"/hosted/inbox?thread=ev_1", "/hosted/inbox?thread=a/b/c|ev_1", "/hosted/inbox?thread=a/b|",
		"/o/a/w/b/inbox", "/o/a/w/b/inbox?thread=one&thread=two", "/o/a/w/b/docs/d/extra",
		"/o/a/w/b/r/thread:", "/o/a/w/b/r/thread:t/extra", "/o/a/w/b/r/nope:x", "/o/a/w/b/inbox?thread=..",
		"/o/a/w/b/inbox?thread=https%3A%2F%2Fexample.com", "/ws/a/b/r/thread%253Aev_1",
	} {
		if got, err := ParseANXLink("https://anx.example" + path); err == nil {
			t.Errorf("accepted %s: %+v", path, got)
		}
	}
	for _, target := range []string{"https://anx.example/r/card:launch", "https://anx.example/unknown", "card:x"} {
		if _, _, _, _, err := parseInboxReplyArgs([]string{target, "hello"}); err == nil {
			t.Errorf("accepted reply to %q", target)
		}
	}
	const legacyInboxID = "inbox:ask:thread_42:none:event_42"
	if got, err := parseInboxThreadShowArgs([]string{legacyInboxID}); err != nil || got.ID != legacyInboxID {
		t.Errorf("legacy inbox id show: %+v, %v", got, err)
	}
	if got, _, _, _, err := parseInboxReplyArgs([]string{legacyInboxID, "hello"}); err != nil || got.ID != legacyInboxID {
		t.Errorf("legacy inbox id reply: %+v, %v", got, err)
	}
}

func TestANXLinkRoutesBeforeIdentity(t *testing.T) {
	for _, basePath := range []string{"/ws/acme/main", "/o/acme/w/main", "/anx/o/acme/w/main"} {
		t.Run(basePath, func(t *testing.T) {
			home := t.TempDir()
			dir := filepath.Join(home, ".config", "anx")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == basePath+"/auth/token" {
					fmt.Fprint(w, `{"agent":{"id":"agent-a","actor_id":"agent-a"},"tokens":{"access_token":"selected-token","expires_in":3600}}`)
					return
				}
				if r.Header.Get("Authorization") != "Bearer selected-token" {
					t.Error("wrong workspace identity")
				}
				switch r.Method + " " + r.URL.Path {
				case "GET " + basePath + "/cards/ship-fix":
					fmt.Fprint(w, `{"card":{"id":"ship-fix"}}`)
					return
				case "GET " + basePath + "/inbox/threads/ev_123":
				case "POST " + basePath + "/inbox/threads/ev_123/reply":
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["body"] != "https://example.com/r/thread:other" || body["disposition"] != "ask" {
						t.Errorf("reply: %#v, %v", body, err)
					}
				case "POST " + basePath + "/inbox/threads/ev_123/resolve":
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, `{"thread":{"thread_id":"ev_123","subject":"Ship now"},"entries":[{"kind":"message","body":"Ready."}]}`)
			}))
			defer server.Close()
			saveIntegrationTestHost(t, home, server.URL+basePath)
			writeWorkspaceHost(t, dir, "ws_other", server.URL+"/ws/acme/other")
			unified := server.URL + "/hosted/inbox?thread=acme%2Fmain%7Cev_123"
			web := server.URL + "/o/acme/w/main/"
			for _, args := range [][]string{
				{"read", unified}, {"read", web + "r/thread:ev_123"}, {"read", web + "r/event:ev_123"},
				{"read", web + "r/card:ship-fix"}, {"thread", web + "inbox?thread=ev_123"}, {"thread", unified},
				{"reply", web + "r/event:ev_123", "https://example.com/r/thread:other", "--ask"},
				{"reply", "--resolve", unified},
			} {
				a, out := workspaceTestApp(t, home, home, map[string]string{"ANX_AS": "worker", "ANX_ACCESS_TOKEN": "unrelated"})
				if exit := a.Run(append([]string{"--json"}, args...)); exit != 0 {
					t.Fatalf("%v exit=%d: %s", args, exit, out)
				}
				payload := assertEnvelopeOK(t, out.String())
				if payload["command"] != args[0] {
					t.Errorf("command: %v", payload)
				}
			}
			a, out := workspaceTestApp(t, home, home, map[string]string{"ANX_AS": "worker", "ANX_WORKSPACE": "other", "ANX_BASE_URL": server.URL + "/ws/acme/other"})
			if exit := a.Run([]string{"read", unified}); exit != 0 || !strings.Contains(out.String(), "Ready.") {
				t.Fatalf("text exit=%d: %s", exit, out)
			}
		})
	}
}

func TestANXLinkUnenrolledFailsClosedAndExplicitFlagsWin(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "anx")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/inbox/threads/ev_123" || r.Method != "GET" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, `{"thread":{"thread_id":"ev_123"}}`)
	}))
	defer server.Close()
	writeWorkspaceHost(t, dir, "ws_wrong", "https://other.example/ws/acme/main")
	if err := workspaceconfig.Update(dir, func(c *workspaceconfig.Catalog) error {
		c.File.Aliases["default"] = server.URL
		c.File.Aliases["unenrolled"] = "https://anx.example/ws/acme/main"
		c.File.Default = "default"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	link := "https://anx.example/o/acme/w/main/inbox?thread=ev_123"
	for _, args := range [][]string{{"read", link}, {"thread", link}, {"reply", link, "hello"}} {
		payload := assertEnvelopeError(t, runCLIForTest(t, home, nil, nil, append([]string{"--json"}, args...)))
		e := asMap(payload["error"])
		if e["code"] != "workspace_not_enrolled" || !strings.Contains(anyString(e["message"]), "acme/main") || !strings.Contains(anyString(e["message"]), "anx host enroll") {
			t.Fatalf("%v", e)
		}
	}
	for _, flags := range [][]string{{"--workspace", "default"}, {"--base-url", server.URL}} {
		assertEnvelopeOK(t, runCLIForTest(t, home, nil, nil, append(flags, "--json", "thread", link)))
	}
}

func TestReadANXLinkHandlersAndLegacyFallback(t *testing.T) {
	for _, tc := range []struct {
		input    string
		requests []string
	}{
		{"thread:ev_123", []string{"/inbox/threads/ev_123"}},
		{"thread:legacy", []string{"/inbox/threads/legacy", "/threads/legacy/context", "/inbox"}},
		{"https://anx.example/threads/legacy", []string{"/threads/legacy/context", "/inbox"}},
		{"event:ev_other", []string{"/inbox/threads/ev_other", "/events/ev_other"}},
		{"https://anx.example/r/actor:worker", []string{"/agents/worker"}},
		{"https://anx.example/r/agent:worker", []string{"/agents/worker"}},
		{"https://anx.example/r/ruling:R-20261215-01", []string{"/rulings"}},
		{"https://anx.example/r/document_revision:rev", []string{"/refs/resolve", "/docs/runbook/revisions/rev"}},
		{"https://anx.example/o/acme/w/main/docs/revisions/rev", []string{"/refs/resolve", "/docs/runbook/revisions/rev"}},
		{"https://anx.example/o/acme/w/main/docs/runbook/edit", []string{"/docs/runbook"}},
		{"https://anx.example/docs/runbook?revision=runbook-r2", []string{"/docs/runbook/revisions/runbook-r2"}},
		{"https://anx.example/r/doc:runbook", []string{"/docs/runbook"}},
		{"https://anx.example/initiatives/card%3Alaunch", []string{"/cards/launch"}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var paths []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				paths = append(paths, r.URL.Path)
				switch r.URL.Path {
				case "/inbox/threads/legacy", "/inbox/threads/ev_other":
					w.WriteHeader(http.StatusNotFound)
					fmt.Fprint(w, `{"code":"not_found"}`)
				case "/refs/resolve":
					fmt.Fprint(w, `{"items":[{"ref":"document_revision:rev","parent_ref":"document:runbook","resolvable":true}]}`)
				case "/rulings":
					fmt.Fprint(w, `{"rulings":[{"ruling_id":"R-20261215-01","kind":"operating","status":"active","active":true,"question":"Use canonical links","decision":"Use ParseANXLink"}],"source_revision":"fixture"}`)
				default:
					fmt.Fprint(w, `{"thread":{"id":"legacy"},"items":[]}`)
				}
			}))
			defer server.Close()
			assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "read", tc.input}))
			if strings.Join(paths, ",") != strings.Join(tc.requests, ",") {
				t.Errorf("got %v, want %v", paths, tc.requests)
			}
		})
	}
}

func TestReadANXLinkDoesNotFallbackOnDeniedInbox(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/inbox/threads/ev_denied" {
			t.Errorf("unexpected fallback %s", r.URL)
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"code":"forbidden"}`)
	}))
	defer server.Close()
	assertEnvelopeError(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{"--json", "--base-url", server.URL, "read", "thread:ev_denied"}))
}
