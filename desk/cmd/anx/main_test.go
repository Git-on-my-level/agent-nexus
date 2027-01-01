package main

import (
	"bytes"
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
