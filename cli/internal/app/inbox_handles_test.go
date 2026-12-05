package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInboxGetSendsStoredHandleAndLegacyIDDirectly(t *testing.T) {
	const legacy = "inbox:ask:thread:request:request"
	const ref = "inbox:ix-abcdef-ghjkmn"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || (r.URL.Path != "/inbox/"+legacy && r.URL.Path != "/inbox/"+ref) {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"item":{"id":%q,"ref":%q,"kind":"ask"}}`, legacy, ref)
	}))
	defer server.Close()

	home := t.TempDir()
	for _, input := range []string{ref, legacy} {
		raw := runCLIForTest(t, home, nil, nil, []string{
			"--json", "--base-url", server.URL, "debug", "inbox", "get", input,
		})
		assertEnvelopeOK(t, raw)
	}
}
