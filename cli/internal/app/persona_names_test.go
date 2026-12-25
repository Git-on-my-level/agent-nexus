package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func personaTestApp(t *testing.T, handler http.HandlerFunc) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	a, out := dailyTestApp(t, server.URL)
	stderr := &bytes.Buffer{}
	a.Stderr = errorsTo(out, stderr)
	home, err := a.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	// A name this configuration already used on the host.
	raw, _ := json.Marshal(tokenCache{Token: "cached", ExpiresAt: time.Now().Add(time.Hour), Agent: map[string]any{"id": "agent-0"}})
	if err := os.WriteFile(filepath.Join(home, ".config", "anx", "hosts", "ws_test", "token-codex-spkfinal.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	return a, out, stderr
}

func TestNewPersonaNearDuplicateWarnsWithoutBlocking(t *testing.T) {
	grants := 0
	a, out, stderr := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			grants++
			fmt.Fprint(w, `{"agent":{"id":"agent-3","actor_id":"actor-3","handle":"codex-spkfinal-r3.host"},"registered":true,"similar_names":["codex-spkfinal","codex-spkfinal-r2"],"tokens":{"access_token":"new","expires_in":900}}`)
		case "/agents/me":
			fmt.Fprint(w, `{"agent":{"id":"agent-3"}}`)
		default:
			http.NotFound(w, r)
		}
	})
	if exit := a.Run([]string{"--json", "--as", "codex-spkfinal-r3", "auth", "whoami"}); exit != 0 {
		t.Fatalf("registration must not be blocked: exit %d: %s %s", exit, out.String(), stderr.String())
	}
	want := "! codex-spkfinal, codex-spkfinal-r2 exist on this host. Reuse one, or name this persona for its purpose."
	if !strings.Contains(stderr.String(), want) {
		t.Fatalf("stderr warning missing: %q", stderr.String())
	}
	payload := dailyJSON(t, out)
	found := false
	for _, raw := range asSlice(payload["warnings"]) {
		warning := asMap(raw)
		if anyString(warning["code"]) == personaNameSimilarCode {
			found = true
			if anyString(asMap(warning["details"])["name"]) != "codex-spkfinal-r3" {
				t.Fatalf("warning details: %#v", warning)
			}
		}
	}
	if !found || grants != 1 {
		t.Fatalf("JSON warning missing or extra grants (%d): %s", grants, out.String())
	}
}

func TestSingleNearDuplicateWarningAndTextMode(t *testing.T) {
	a, out, stderr := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			fmt.Fprint(w, `{"agent":{"id":"agent-3"},"registered":true,"similar_names":["codex-spkfinal"],"tokens":{"access_token":"new","expires_in":900}}`)
		case "/agents/me":
			fmt.Fprint(w, `{"agent":{"id":"agent-3"}}`)
		default:
			http.NotFound(w, r)
		}
	})
	if exit := a.Run([]string{"--text", "--as", "codex-spkfinal-r3", "auth", "whoami"}); exit != 0 {
		t.Fatalf("exit %d: %s", exit, out.String())
	}
	if !strings.Contains(stderr.String(), "! codex-spkfinal exists on this host. Reuse it, or name this persona for its purpose.") {
		t.Fatalf("stderr warning missing: %q", stderr.String())
	}
	if strings.Contains(out.String(), personaNameSimilarCode) {
		t.Fatalf("text stdout repeated the stderr warning: %s", out.String())
	}
}

func TestRegisteredWithoutSimilarNamesIsQuiet(t *testing.T) {
	a, out, stderr := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			fmt.Fprint(w, `{"agent":{"id":"agent-3"},"registered":true,"similar_names":[],"tokens":{"access_token":"new","expires_in":900}}`)
		case "/agents/me":
			fmt.Fprint(w, `{"agent":{"id":"agent-3"}}`)
		default:
			http.NotFound(w, r)
		}
	})
	if exit := a.Run([]string{"--json", "--as", "release-notes", "auth", "whoami"}); exit != 0 {
		t.Fatalf("exit %d: %s", exit, out.String())
	}
	if strings.Contains(stderr.String(), "exists on this host") || strings.Contains(out.String(), personaNameSimilarCode) {
		t.Fatalf("unexpected warning: %s %s", stderr.String(), out.String())
	}
}

func TestArchivedNameErrorNamesItAndTheHostsOtherNames(t *testing.T) {
	a, out, _ := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/token" {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":{"code":"agent_archived","message":"this agent name is archived on this host"}}`)
			return
		}
		http.NotFound(w, r)
	})
	if exit := a.Run([]string{"--json", "--verbose", "--as", "codex-spkfinal-r2", "auth", "whoami"}); exit == 0 {
		t.Fatalf("archived name succeeded: %s", out.String())
	}
	failure := asMap(dailyJSON(t, out)["error"])
	message := anyString(failure["message"])
	if anyString(failure["code"]) != "agent_archived" || !strings.Contains(message, `"codex-spkfinal-r2" was archived by a human`) || !strings.Contains(message, "names known on this machine: codex-spkfinal") || !strings.Contains(message, "restore it on the Access page") {
		t.Fatalf("archived error: %#v", failure)
	}
}

func TestSingleConfiguredPersonaInfersIdentity(t *testing.T) {
	grants := 0
	a, out, _ := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			grants++
			http.NotFound(w, r)
		case "/agents/me":
			fmt.Fprint(w, `{"agent":{"id":"agent-0","handle":"codex-spkfinal.host"}}`)
		default:
			http.NotFound(w, r)
		}
	})
	a.runtimeIdentity = nil
	home, err := a.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, ".config", "anx", "hosts", "ws_test", "token-worker.json")); err != nil {
		t.Fatal(err)
	}
	if exit := a.Run([]string{"--json", "auth", "whoami"}); exit != 0 {
		t.Fatalf("single persona should infer: %s", out.String())
	}
	result := asMap(dailyJSON(t, out)["result"])
	if anyString(result["resolution"]) != "config:host-persona" || grants != 0 {
		t.Fatalf("resolution=%#v grants=%d", result, grants)
	}
}

func TestExplicitUnknownPersonaRequiresCreateFlag(t *testing.T) {
	var create *bool
	a, out, _ := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if value, ok := body["create"].(bool); ok {
				create = &value
			} else {
				create = nil
			}
			if create != nil && !*create {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"error":{"code":"persona_unknown","message":"agent name \"brand-new\" is not a persona on this host; pass --create-persona to register it"}}`)
				return
			}
			fmt.Fprint(w, `{"agent":{"id":"agent-9","actor_id":"actor-9","handle":"brand-new.host"},"registered":true,"tokens":{"access_token":"new","expires_in":900}}`)
		case "/agents/me":
			fmt.Fprint(w, `{"agent":{"id":"agent-9","handle":"brand-new.host"}}`)
		case "/topics":
			fmt.Fprint(w, `{"topics":[]}`)
		default:
			http.NotFound(w, r)
		}
	})
	a.runtimeIdentity = nil
	// This host already has personas. An ordinary command must not mint a typo.
	if exit := a.Run([]string{"--json", "--as", "brand-new", "topics", "list"}); exit == 0 {
		t.Fatalf("unknown persona was created: %s", out.String())
	}
	failure := asMap(dailyJSON(t, out)["error"])
	if create == nil || *create || anyString(failure["code"]) != "persona_unknown" || !strings.Contains(anyString(failure["message"]), "--create-persona") {
		t.Fatalf("create=%v failure=%#v", create, failure)
	}
	// auth whoami is registration. It establishes an explicit name, including
	// the first one after enroll, and does not send create:false.
	out.Reset()
	create = nil
	if exit := a.Run([]string{"--json", "--as", "brand-new", "auth", "whoami"}); exit != 0 {
		t.Fatalf("auth whoami rejected a name: %s", out.String())
	}
	if create != nil {
		t.Fatalf("auth whoami sent create=%v", *create)
	}
	if anyString(asMap(dailyJSON(t, out)["result"])["resolution"]) != "flag:--as" {
		t.Fatalf("whoami persona: %s", out.String())
	}
	out.Reset()
	create = nil
	if exit := a.Run([]string{"--json", "--as", "another-name", "topics", "list", "--create-persona"}); exit != 0 {
		t.Fatalf("create-persona rejected: %s", out.String())
	}
	if create != nil {
		t.Fatalf("create-persona sent create=%v", *create)
	}
}

func TestHostTokenRegistersExplicitNameWhenPersonaExists(t *testing.T) {
	var create *bool
	var agentName string
	a, out, _ := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			agentName = anyString(body["agent_name"])
			if value, ok := body["create"].(bool); ok {
				create = &value
			} else {
				create = nil
			}
			if create != nil && !*create {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprintf(w, `{"error":{"code":"persona_unknown","message":"agent name \"%s\" is not a persona on this host; pass --create-persona to register it"}}`, agentName)
				return
			}
			fmt.Fprintf(w, `{"agent":{"id":"agent-3","actor_id":"actor-3","handle":"%s.host"},"registered":true,"tokens":{"access_token":"minted-token","expires_in":900}}`, agentName)
		case "/topics":
			fmt.Fprint(w, `{"topics":[]}`)
		default:
			http.NotFound(w, r)
		}
	})
	a.runtimeIdentity = nil
	// The fixture host already has a persona. host token --as still mints one.
	if exit := a.Run([]string{"--json", "host", "token", "--as", "hosted-agent-3"}); exit != 0 {
		t.Fatalf("host token rejected a new name: %s", out.String())
	}
	if create != nil || agentName != "hosted-agent-3" {
		t.Fatalf("host token create=%v agent=%q body=%s", create, agentName, out.String())
	}
	result := asMap(dailyJSON(t, out)["result"])
	if anyString(result["token"]) != "minted-token" || anyString(asMap(result["agent"])["handle"]) != "hosted-agent-3.host" {
		t.Fatalf("host token result: %s", out.String())
	}
	// The guard stays on ordinary commands, including after that registration.
	out.Reset()
	create = nil
	agentName = ""
	if exit := a.Run([]string{"--json", "--as", "hosted-agent-9", "topics", "list"}); exit == 0 {
		t.Fatalf("ordinary command registered an unknown persona: %s", out.String())
	}
	failure := asMap(dailyJSON(t, out)["error"])
	if create == nil || *create || anyString(failure["code"]) != "persona_unknown" || !strings.Contains(anyString(failure["message"]), "--create-persona") {
		t.Fatalf("ordinary create=%v failure=%#v", create, failure)
	}
}

func TestFirstExplicitNameOnEmptyHostRegisters(t *testing.T) {
	var create *bool
	a, out, _ := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/token":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if value, ok := body["create"].(bool); ok {
				create = &value
			} else {
				create = nil
			}
			fmt.Fprint(w, `{"agent":{"id":"agent-1","actor_id":"actor-1","handle":"smoke-agent.host"},"registered":true,"tokens":{"access_token":"new","expires_in":900}}`)
		case "/topics":
			fmt.Fprint(w, `{"topics":[]}`)
		default:
			http.NotFound(w, r)
		}
	})
	a.runtimeIdentity = nil
	home, err := a.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".config", "anx", "hosts", "ws_test")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "token-") && strings.HasSuffix(entry.Name(), ".json") {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	if exit := a.Run([]string{"--json", "--as", "smoke-agent", "topics", "list"}); exit != 0 {
		t.Fatalf("first persona on an empty host should register: %s", out.String())
	}
	if create != nil {
		t.Fatalf("empty host sent create=%v", *create)
	}
}

func TestUnresolvedIdentityRepairListsNamesOnThisHost(t *testing.T) {
	a, out, _ := personaTestApp(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	a.runtimeIdentity = nil
	if exit := a.Run([]string{"--json", "--verbose", "auth", "whoami"}); exit == 0 {
		t.Fatalf("expected unresolved identity: %s", out.String())
	}
	failure := asMap(dailyJSON(t, out)["error"])
	message := anyString(failure["message"])
	if anyString(failure["code"]) != "identity_unresolved" || !strings.Contains(message, "reuse a name already used on this host (names known on this machine: codex-spkfinal") || !strings.Contains(message, "never invent one per task") {
		t.Fatalf("repair does not point at existing names: %#v", failure)
	}
}
