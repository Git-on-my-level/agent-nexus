package desk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func historyBody(generation int) string {
	return fmt.Sprintf(`{"generation":%d,"observed_at":"2026-12-27T00:00:00Z","valid_until":"2026-12-28T00:00:00Z","report":{"kind":"anx.visual-report","schema_version":1,"title":"Ops","summary":"Run %d","generated_at":"2026-12-27T00:00:00Z","projects":[{"id":"p","title":"P","summary":"P","outcome":"P"}],"sources":[],"panels":[{"id":"n","project_id":"p","type":"callout","title":"Note","author":"a","provenance":"reported","observed_at":null,"freshness":"unknown","source_ids":[],"data":{"tone":"info","text":"Hi"}}]}}`, generation, generation)
}

func TestDashboardHistory(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	const dash = "/v2/w/dashboards/ops"
	generations := func(token, query string) []int64 {
		t.Helper()
		var page struct {
			Slug    string
			Entries []DashboardSnapshot
		}
		if err := json.Unmarshal([]byte(call(token, "GET", dash+"/history"+query, "", 200)), &page); err != nil || page.Slug != "ops" {
			t.Fatal(err, page.Slug)
		}
		out := []int64{}
		for _, d := range page.Entries {
			if d.Slug != "ops" || d.ObservedAt.IsZero() || d.ValidUntil.IsZero() || len(d.Report) == 0 {
				t.Fatalf("%+v", d)
			}
			out = append(out, d.Generation)
		}
		return out
	}
	check := func(got []int64, first int64, n int) {
		t.Helper()
		if len(got) != n || got[0] != first || got[n-1] != first-int64(n)+1 {
			t.Fatal(got)
		}
	}
	call("h", "GET", dash+"/history", "", 404)
	call("a", "PUT", "/v2/w/dashboards/other", historyBody(1), 200)
	for i := 1; i <= 25; i++ {
		call("a", "PUT", dash, historyBody(i), 200)
	}
	// A rejected generation leaves no trace.
	call("a", "PUT", dash, historyBody(25), 409)
	call("a", "PUT", dash, historyBody(3), 409)
	check(generations("a", ""), 25, 10)
	check(generations("h", "?limit=2"), 25, 2)
	check(generations("h", "?limit=500"), 25, 20)
	for _, limit := range []string{"0", "-1", "x"} {
		call("h", "GET", dash+"/history?limit="+limit, "", 400)
	}
	call("a", "GET", "/v2/other/dashboards/ops/history", "", 403)
	call("h", "GET", "/v2/outside/dashboards/ops/history", "", 403)
	call("h", "GET", "/v2/other/dashboards/ops/history", "", 404)
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM dashboard_history WHERE workspace='w' AND slug='ops'").Scan(&n); err != nil || n != 20 {
		t.Fatal(n, err)
	}
	call("a", "DELETE", dash, "", 200)
	call("h", "GET", dash+"/history", "", 404)
	call("h", "GET", "/v2/w/dashboards/other/history", "", 200)
	call("a", "PUT", dash, historyBody(1), 200)
	check(generations("h", ""), 1, 1)

	if _, err := s.ForHuman("h", []WorkspaceID{"w", "other"}).DashboardHistory(context.Background(), "ops", 1); !errors.Is(err, Forbidden) {
		t.Fatal("a multi-workspace scope has no single dashboard", err)
	}
}

func TestDashboardHistoryUpgrade(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "old.db")
	s, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	var d DashboardSnapshot
	if err := json.Unmarshal([]byte(historyBody(7)), &d); err != nil {
		t.Fatal(err)
	}
	d.Slug = "ops"
	if err := s.In("w").Put(ctx, d); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("DROP TABLE dashboard_history; DELETE FROM desk_migrations WHERE name='dashboard-history'"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(file); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d.Generation = 8
	if err := s.In("w").Put(ctx, d); err != nil {
		t.Fatal(err)
	}
	got, err := s.In("w").DashboardHistory(ctx, "ops", 10)
	if err != nil || len(got) != 2 || got[0].Generation != 8 || got[1].Generation != 7 || string(got[1].Report) != string(d.Report) {
		t.Fatal(got, err)
	}
}
