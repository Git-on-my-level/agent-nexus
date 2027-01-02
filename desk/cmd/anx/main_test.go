package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHelpNeverLeaksEnvToken(t *testing.T) {
	const secret = "anxd_SUPER_SECRET_DO_NOT_LEAK_12345"
	var out, errOut bytes.Buffer
	getenv := func(k string) string {
		if k == "ANX_DESK_TOKEN" {
			return secret
		}
		return ""
	}
	if err := run([]string{"--help"}, getenv, strings.NewReader(""), &out, &errOut); err != nil {
		t.Fatalf("unexpected error on --help: %v", err)
	}
	if strings.Contains(out.String(), secret) || strings.Contains(errOut.String(), secret) {
		t.Fatalf("--help leaked ANX_DESK_TOKEN! stdout=%q stderr=%q", out.String(), errOut.String())
	}
}

func TestVersionFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run([]string{"--version"}, func(string) string { return "" }, strings.NewReader(""), &out, &errOut); err != nil {
		t.Fatalf("unexpected error on --version: %v", err)
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Fatalf("expected non-empty version output")
	}
}

func TestNon2xxIncludesServerBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Bad Request","details":["panels[0].role: must be one of primary, secondary"]}`))
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	getenv := func(k string) string {
		switch k {
		case "ANX_DESK_URL":
			return srv.URL
		case "ANX_DESK_WORKSPACE":
			return "ws_1"
		case "ANX_DESK_TOKEN":
			return "anxd_test"
		}
		return ""
	}
	err := run([]string{"dash", "push", "ops", "-"}, getenv, strings.NewReader(`{"generation":1,"report":{}}`), &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "panels[0].role") {
		t.Fatalf("expected validation detail in error, got: %v", err)
	}
}

func TestDashDelete(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_, _ = w.Write([]byte(`{"slug":"old-dash","deleted":true}`))
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	getenv := func(k string) string {
		switch k {
		case "ANX_DESK_URL":
			return srv.URL
		case "ANX_DESK_WORKSPACE":
			return "ws_1"
		case "ANX_DESK_TOKEN":
			return "anxd_test"
		}
		return ""
	}
	if err := run([]string{"dash", "delete", "old-dash"}, getenv, strings.NewReader(""), &out, &errOut); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotMethod != "DELETE" || gotPath != "/v2/ws_1/dashboards/old-dash" || !strings.Contains(out.String(), `"deleted": true`) {
		t.Fatalf("got method=%q path=%q out=%q", gotMethod, gotPath, out.String())
	}
}

func TestCLIIdempotencyKeyEchoExitCodesAndMCP(t *testing.T) {
	var seenKeys []string
	nextStatus := http.StatusInternalServerError
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if k, _ := body["idempotency_key"].(string); k != "" {
			seenKeys = append(seenKeys, k)
		}
		if nextStatus != http.StatusOK {
			w.WriteHeader(nextStatus)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		_, _ = w.Write([]byte(`{"thread_id":"t1","ask_id":"t1"}`))
	}))
	defer srv.Close()

	getenv := func(k string) string {
		switch k {
		case "ANX_DESK_URL":
			return srv.URL
		case "ANX_DESK_WORKSPACE":
			return "ws_1"
		case "ANX_DESK_TOKEN":
			return "anxd_test"
		}
		return ""
	}

	// 1. ask without --key against 500 prints idempotency_key=<uuid> on stderr and exits 1.
	var out, errOut bytes.Buffer
	err := run([]string{"ask", "Deploy now?"}, getenv, strings.NewReader(""), &out, &errOut)
	if err == nil || exitCode(err) != 1 {
		t.Fatalf("expected 500 exit code 1, got err=%v code=%d", err, exitCode(err))
	}
	var minted string
	for _, line := range strings.Split(errOut.String(), "\n") {
		if strings.HasPrefix(line, "idempotency_key=") {
			minted = strings.TrimPrefix(line, "idempotency_key=")
		}
	}
	if minted == "" {
		t.Fatalf("expected idempotency_key= on stderr, got %q", errOut.String())
	}

	// 2. Retry with --key sends the exact same key and succeeds.
	nextStatus = http.StatusOK
	out.Reset()
	errOut.Reset()
	if err := run([]string{"--key", minted, "ask", "Deploy now?"}, getenv, strings.NewReader(""), &out, &errOut); err != nil {
		t.Fatalf("replay with --key failed: %v", err)
	}
	if len(seenKeys) != 2 || seenKeys[0] != minted || seenKeys[1] != minted {
		t.Fatalf("expected identical replayed key %q, saw %v", minted, seenKeys)
	}

	// 3. Distinct exit codes: 409->3, 422->4, 401->5, usage->2.
	for _, tc := range []struct {
		status   int
		wantExit int
	}{
		{http.StatusConflict, 3},
		{http.StatusUnprocessableEntity, 4},
		{http.StatusUnauthorized, 5},
	} {
		nextStatus = tc.status
		err := run([]string{"--key", "fixed", "ask", "Check"}, getenv, strings.NewReader(""), &out, &errOut)
		if got := exitCode(err); got != tc.wantExit {
			t.Fatalf("HTTP %d: exitCode=%d want %d (err=%v)", tc.status, got, tc.wantExit, err)
		}
	}
	if got := exitCode(run([]string{"ask"}, getenv, strings.NewReader(""), &out, &errOut)); got != 2 {
		t.Fatalf("usage error: exitCode=%d want 2", got)
	}

	// 4. MCP desk_ask echoes minted idempotency_key on error; second call reuses it.
	seenKeys = nil
	nextStatus = http.StatusInternalServerError
	client := deskClient{base: srv.URL + "/v2/ws_1", token: "anxd_test"}
	resp := client.rpc([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"desk_ask","arguments":{"title":"MCP ask"}}}`))
	resMap := resp["result"].(object)
	if resMap["isError"] != true {
		t.Fatalf("expected MCP isError=true, got %+v", resMap)
	}
	errText := resMap["content"].([]object)[0]["text"].(string)
	var mcpKey string
	for _, line := range strings.Split(errText, "\n") {
		if strings.HasPrefix(line, "idempotency_key=") {
			mcpKey = strings.TrimPrefix(line, "idempotency_key=")
		}
	}
	if mcpKey == "" {
		t.Fatalf("expected idempotency_key= in MCP error text, got %q", errText)
	}
	nextStatus = http.StatusOK
	resp2 := client.rpc([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"desk_ask","arguments":{"title":"MCP ask","idempotency_key":"` + mcpKey + `"}}}`))
	if resp2["result"].(object)["isError"] != false {
		t.Fatalf("expected MCP replay success, got %+v", resp2)
	}
	if len(seenKeys) != 2 || seenKeys[0] != mcpKey || seenKeys[1] != mcpKey {
		t.Fatalf("MCP keys mismatch: %v", seenKeys)
	}

	// 5. listen against 401 returns statusError(401) immediately instead of looping.
	nextStatus = http.StatusUnauthorized
	err = run([]string{"listen", "--after", "0"}, getenv, strings.NewReader(""), &out, &errOut)
	var se *statusError
	if !errors.As(err, &se) || se.code != http.StatusUnauthorized || exitCode(err) != 5 {
		t.Fatalf("listen 401: err=%v code=%d", err, exitCode(err))
	}
}
