package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestCompactCardListPagesAndFilters(t *testing.T) {
	env := newAuthIntegrationEnv(t, authIntegrationOptions{})
	raw := env.workspace.DB()
	reader := seedMachinePrincipalForLockoutTest(t, context.Background(), raw, "compact-reader", "compact-reader", "compact.reader", "compact-token")
	insertCards(t, raw, "compact-public", `{}`, "compact-public", 3)
	insertCards(t, raw, "compact-private", `{"pm_actor_id":"compact-other-owner"}`, "compact-private", 1)
	if _, err := raw.Exec(`UPDATE cards SET summary='  summary prose  ',assignee='agent:worker',archived_at='2026-01-02T00:00:00Z' WHERE id='compact-public-0000'`); err != nil {
		t.Fatal(err)
	}

	get := func(query string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/cards?"+query, nil)
		r.Header.Set("Authorization", "Bearer "+reader.AccessToken)
		w := httptest.NewRecorder()
		env.server.Config.Handler.ServeHTTP(w, r)
		if w.Code != wantStatus {
			t.Fatalf("%s: status=%d want=%d body=%s", query, w.Code, wantStatus, w.Body)
		}
		return w
	}
	decode := func(w *httptest.ResponseRecorder) (string, []map[string]any) {
		t.Helper()
		var response struct {
			View   string           `json:"view"`
			Cursor *string          `json:"next_cursor"`
			Cards  []map[string]any `json:"cards"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.View != "compact" || response.Cursor == nil || response.Cards == nil {
			t.Fatalf("invalid compact response: %v %s", err, w.Body)
		}
		timing := strings.Join(w.Header().Values("Server-Timing"), ",")
		if !strings.Contains(timing, "card_select;") || !strings.Contains(timing, "serialize;") || strings.Contains(timing, "card_enrich;") {
			t.Fatalf("unexpected compact timings %q", timing)
		}
		return *response.Cursor, response.Cards
	}
	query := "view=compact&limit=1&state=active&state=archived"
	cursor, first := decode(get(query, http.StatusOK))
	want := []map[string]any{{
		"ref": "card:compact-public-0000", "title": "Card", "summary": "summary prose",
		"column_key": "ready", "assignee_refs": []any{"agent:worker"}, "archived_at": "2026-01-02T00:00:00Z",
	}}
	if cursor == "" || !reflect.DeepEqual(first, want) {
		t.Fatalf("first page = %#v, cursor = %q", first, cursor)
	}
	get("view=compact&state=active&cursor="+url.QueryEscape(cursor), http.StatusBadRequest)
	lastCursor, last := decode(get("view=compact&state=active&state=archived&cursor="+url.QueryEscape(cursor), http.StatusOK))
	if lastCursor != "" || len(last) != 2 || last[0]["ref"] != "card:compact-public-0001" || last[1]["ref"] != "card:compact-public-0002" {
		t.Fatalf("last page = %#v, cursor = %q", last, lastCursor)
	}
	if _, empty := decode(get("view=compact&state=trashed", http.StatusOK)); len(empty) != 0 {
		t.Fatalf("expected empty trash, got %#v", empty)
	}
	get("view=compact&summary=1", http.StatusBadRequest)
	get("view=unknown", http.StatusBadRequest)
	full := get("limit=1", http.StatusOK)
	timing := strings.Join(full.Header().Values("Server-Timing"), ",")
	if !strings.Contains(timing, "card_enrich;") || !strings.Contains(timing, "serialize;") {
		t.Fatalf("missing full-view timings %q", timing)
	}
}
