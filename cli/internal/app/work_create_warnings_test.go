package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func workCreateServer(t *testing.T, rows string, boards ...string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/work" && r.Method == http.MethodGet:
			if r.URL.Query().Get("limit") != "200" {
				t.Errorf("scan must be one bounded page of 200, got %s", r.URL.RawQuery)
			}
			fmt.Fprintf(w, `{"work":[%s]}`, rows)
		case r.URL.Path == "/boards" && len(boards) > 0:
			fmt.Fprintf(w, `{"boards":[%s]}`, boards[0])
		case r.URL.Path == "/work" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"work":{"ref":"card:new","title":"New"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
}

func runWorkCreateForTest(t *testing.T, rows, title string, boards ...string) map[string]any {
	t.Helper()
	server := workCreateServer(t, rows, boards...)
	t.Cleanup(server.Close)
	a, out := dailyTestApp(t, server.URL)
	file := filepath.Join(t.TempDir(), "work.json")
	if err := os.WriteFile(file, []byte(fmt.Sprintf(`{"title":%q}`, title)), 0o600); err != nil {
		t.Fatal(err)
	}
	if exit := a.Run([]string{"--json", "--as", "worker", "work", "create", "--from-file", file}); exit != 0 {
		t.Fatalf("a warning must never reject the write: exit=%d %s", exit, out.String())
	}
	return commandDoc(t, a, out)
}

func TestWorkCreateWarningNearDuplicate(t *testing.T) {
	doc := runWorkCreateForTest(t, `{"ref":"card:ble-reliability","title":"Fix flaky BLE tests","phase":"in_progress","is_initiative":true},{"ref":"card:done-one","title":"Fix flaky BLE test","phase":"done"}`, "Fix flaky BLE test")
	msg := warningCodes(doc)["work_near_duplicate"]
	if !strings.Contains(msg, "matches an open initiative") || !strings.Contains(msg, "card:ble-reliability") || !strings.Contains(msg, "anx where card:ble-reliability") {
		t.Fatalf("warnings=%#v", doc["warnings"])
	}
}

func TestWorkCreateWarningOverTarget(t *testing.T) {
	rows := make([]string, 0, 16)
	for i := 0; i < 16; i++ {
		rows = append(rows, fmt.Sprintf(`{"ref":"card:w%d","title":"Initiative %c","phase":"ready","is_initiative":true}`, i, 'a'+i))
	}
	doc := runWorkCreateForTest(t, strings.Join(rows, ","), "Something unrelated entirely")
	codes := warningCodes(doc)
	if msg := codes["work_over_target"]; !strings.Contains(msg, "16 open initiatives (target 15)") {
		t.Fatalf("warnings=%#v", doc["warnings"])
	}
	if _, dup := codes["work_near_duplicate"]; dup {
		t.Fatalf("unrelated title must not match: %#v", doc["warnings"])
	}
}

// P7: the warning uses the workspace's configured initiative target from the
// oldest active initiatives board, not a hardcoded 15.
func TestWorkCreateWarningUsesConfiguredTarget(t *testing.T) {
	rows := make([]string, 0, 6)
	for i := 0; i < 6; i++ {
		rows = append(rows, fmt.Sprintf(`{"ref":"card:w%d","title":"Initiative %c","phase":"ready","is_initiative":true}`, i, 'a'+i))
	}
	boards := `{"board":{"id":"b2","role":"initiatives","initiative_target":40,"created_at":"2026-02-01T00:00:00Z"}},` +
		`{"board":{"id":"b1","role":"initiatives","initiative_target":5,"created_at":"2026-01-01T00:00:00Z"}},` +
		`{"board":{"id":"b0","role":"initiatives","initiative_target":1,"created_at":"2025-01-01T00:00:00Z","archived_at":"2025-06-01T00:00:00Z"}}`
	doc := runWorkCreateForTest(t, strings.Join(rows, ","), "Something unrelated entirely", boards)
	if msg := warningCodes(doc)["work_over_target"]; !strings.Contains(msg, "6 open initiatives (target 5)") {
		t.Fatalf("warnings=%#v", doc["warnings"])
	}
	// An unset target keeps the default of 15.
	doc = runWorkCreateForTest(t, strings.Join(rows, ","), "Something unrelated entirely", `{"board":{"id":"b1","role":"initiatives","initiative_target":null,"created_at":"2026-01-01T00:00:00Z"}}`)
	if _, over := warningCodes(doc)["work_over_target"]; over {
		t.Fatalf("unset target must fall back to 15: %#v", doc["warnings"])
	}
}

func TestTitleSimilarity(t *testing.T) {
	if s := titleSimilarity("Fix flaky BLE test", "fix flaky ble tests"); s < 0.8 {
		t.Fatalf("near duplicate scored %.2f", s)
	}
	if s := titleSimilarity("Fix flaky BLE test", "Battery measurement"); s >= 0.8 {
		t.Fatalf("unrelated scored %.2f", s)
	}
}
