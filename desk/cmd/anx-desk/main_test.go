package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUIHandlerServesDeepLinkRoutes(t *testing.T) {
	dir := t.TempDir()
	const html = "<!doctype html><title>Desk</title>"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}
	h := uiHandler(dir, http.NotFoundHandler())
	for _, path := range []string{
		"/",
		"/inbox?open=local/th_1",
		"/hosted/inbox?open=local/th_1",
		"/hosted/o/acme/w/local/inbox/th_1",
		"/dashboards/local/company",
		"/hosted/dashboards/local/company?entity=core",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), html) {
			t.Errorf("GET %s: status=%d body=%q", path, rec.Code, rec.Body.String())
		}
	}
	// Unknown paths must not fall back to index.html.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/unknown/path", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /unknown/path: got %d, want 404", rec.Code)
	}
}
