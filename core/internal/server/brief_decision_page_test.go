package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

// An open ask past the 50-item brief cap still has a permalink, and Decide can
// page to it. A genuinely closed ask does not.
func TestBriefDecisionPastCapPermalinkAndPage(t *testing.T) {
	requireIntegrationTest(t)
	t.Parallel()

	h := newPrimitivesTestServerWithHumanPrincipal(t)
	ctx := context.Background()
	store := h.primitiveStore.(*primitives.Store)
	board, err := store.CreateBoard(ctx, "actor-1", map[string]any{"title": "Portfolio", "role": "initiatives"})
	if err != nil {
		t.Fatal(err)
	}
	card, err := store.CreateWork(ctx, "actor-1", anyString(board["id"]), map[string]any{"title": "Battery"})
	if err != nil {
		t.Fatal(err)
	}
	threadID := anyString(card["thread_id"])
	const past = "Cap ask 50"
	for i := 0; i <= primitives.BriefSectionLimit; i++ {
		title := fmt.Sprintf("Cap ask %02d", i)
		if _, err := store.AppendEvent(ctx, "agent-1", map[string]any{
			"type": "human_attention_requested", "thread_id": threadID, "summary": title,
			"refs": []string{"thread:" + threadID},
			"payload": map[string]any{
				"kind": "ask", "title": title, "requester_actor_id": "agent-1",
				"subject_ref": card["ref"], "response_proposals": []any{"Proceed", "Wait"},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err = h.maintainer.Step(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i <= primitives.BriefSectionLimit; i++ {
		title := fmt.Sprintf("Cap ask %02d", i)
		created := base.Add(time.Duration(i) * time.Second).Format(time.RFC3339Nano)
		res, err := h.workspace.DB().Exec(`UPDATE brief_asks SET created_at=? WHERE title=?`, created, title)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			t.Fatalf("updated %d rows for %s", n, title)
		}
	}
	var askID, inboxID string
	if err = h.workspace.DB().QueryRow(`SELECT ask_id, inbox_item_id FROM brief_asks WHERE title=?`, past).Scan(&askID, &inboxID); err != nil {
		t.Fatal(err)
	}

	brief := readAuthed(t, h.baseURL+"/brief", h.humanAccessToken, http.StatusOK)
	titles := titlesOf(t, brief, "decisions")
	if len(titles) != primitives.BriefSectionLimit {
		t.Fatalf("brief decisions = %d, want %d (%v)", len(titles), primitives.BriefSectionLimit, titles)
	}
	if containsTitle(titles, past) {
		t.Fatalf("brief included the past-cap ask: %v", titles)
	}
	truncated, _ := brief["truncated"].(map[string]any)
	if truncated["decisions"] != true {
		t.Fatalf("truncated = %#v", brief["truncated"])
	}

	for _, id := range []string{inboxID, "event:" + askID} {
		body := readAuthed(t, h.baseURL+"/brief/decisions/"+url.PathEscape(id), h.humanAccessToken, http.StatusOK)
		decision, _ := body["decision"].(map[string]any)
		if decision["title"] != past {
			t.Fatalf("decision %s = %#v", id, decision)
		}
		proposals, _ := decision["proposals"].([]any)
		if len(proposals) == 0 || proposals[0] != "Proceed" {
			t.Fatalf("proposals = %#v", decision["proposals"])
		}
	}

	first := readAuthed(t, h.baseURL+"/brief/decisions?limit=50", h.humanAccessToken, http.StatusOK)
	if first["total"] != float64(primitives.BriefSectionLimit+1) {
		t.Fatalf("total = %#v", first["total"])
	}
	if containsTitle(titlesOf(t, first, "decisions"), past) {
		t.Fatalf("first page included the past-cap ask")
	}
	cursor := anyString(first["next_cursor"])
	if cursor == "" {
		t.Fatal("first page has no next cursor")
	}
	second := readAuthed(t, h.baseURL+"/brief/decisions?"+url.Values{"limit": []string{"50"}, "cursor": []string{cursor}}.Encode(), h.humanAccessToken, http.StatusOK)
	if !containsTitle(titlesOf(t, second, "decisions"), past) {
		t.Fatalf("second page = %#v", second["decisions"])
	}
	if second["next_cursor"] != nil && anyString(second["next_cursor"]) != "" {
		t.Fatalf("second page still has a cursor: %#v", second["next_cursor"])
	}
	countOnly := readAuthed(t, h.baseURL+"/brief/decisions?limit=0", h.humanAccessToken, http.StatusOK)
	if countOnly["total"] != float64(primitives.BriefSectionLimit+1) || len(titlesOf(t, countOnly, "decisions")) != 0 {
		t.Fatalf("count page = %#v", countOnly)
	}

	missing := readAuthed(t, h.baseURL+"/brief/decisions/does-not-exist", h.humanAccessToken, http.StatusNotFound)
	if codeOf(missing) != "not_found" {
		t.Fatalf("missing = %#v", missing)
	}
	bad := readAuthed(t, h.baseURL+"/brief/decisions?cursor=!!!", h.humanAccessToken, http.StatusBadRequest)
	if codeOf(bad) != "invalid_request" {
		t.Fatalf("cursor = %#v", bad)
	}

	postJSONExpectStatusWithHeaders(t, h.baseURL+"/inbox/"+url.PathEscape(inboxID)+"/respond", map[string]any{
		"actor_id": "human-purge-principal-actor", "response_text": "Proceed", "outcome": "answered", "notify_mode": "none",
	}, map[string]string{"Authorization": "Bearer " + h.humanAccessToken}, http.StatusCreated).Body.Close()
	closed := readAuthed(t, h.baseURL+"/brief/decisions/"+url.PathEscape(inboxID), h.humanAccessToken, http.StatusConflict)
	if codeOf(closed) != "not_open" {
		t.Fatalf("closed = %#v", closed)
	}
}

func readAuthed(t *testing.T, rawURL, token string, status int) map[string]any {
	t.Helper()
	resp := getJSONExpectStatusWithAuth(t, rawURL, token, status)
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func titlesOf(t *testing.T, body map[string]any, key string) []string {
	t.Helper()
	raw, _ := body[key].([]any)
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		out = append(out, anyString(item.(map[string]any)["title"]))
	}
	return out
}

func containsTitle(titles []string, want string) bool {
	for _, title := range titles {
		if title == want {
			return true
		}
	}
	return false
}

func codeOf(body map[string]any) string {
	errBody, _ := body["error"].(map[string]any)
	return anyString(errBody["code"])
}

func TestBriefDecisionOperatingRulingPermalink(t *testing.T) {
	requireIntegrationTest(t)
	t.Parallel()

	h := newPrimitivesTestServerWithHumanPrincipal(t)
	ctx := context.Background()
	store := h.primitiveStore.(*primitives.Store)
	now := time.Now().UTC()
	const id = "R-20261130-02"
	ref := "ruling:" + id
	if _, err := store.ProposeOperatingRuling(ctx, "author", primitives.OperatingRulingProposal{
		RulingID: id, Scope: "workspace", Topic: "review",
		Title: "Omi: review, deploy, routing and hosts", Body: "One ruling.",
		SourceQuote: "Can you give me one ruling instead?",
	}, now); err != nil {
		t.Fatal(err)
	}

	for _, raw := range []string{ref, id} {
		body := readAuthed(t, h.baseURL+"/brief/decisions/"+url.PathEscape(raw), h.humanAccessToken, http.StatusOK)
		decision, _ := body["decision"].(map[string]any)
		if anyString(decision["ref"]) != ref || anyString(decision["kind"]) != "ruling_proposal" {
			t.Fatalf("%s decision = %#v", raw, body)
		}
		proposal, _ := decision["ruling_proposal"].(map[string]any)
		if anyString(proposal["status"]) != "proposed" {
			t.Fatalf("%s status = %#v", raw, proposal)
		}
	}

	if _, err := store.ConfirmOperatingRuling(ctx, "human", id, primitives.OperatingRulingDecision{}, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	confirmed := readAuthed(t, h.baseURL+"/brief/decisions/"+url.PathEscape(ref), h.humanAccessToken, http.StatusOK)
	proposal, _ := confirmed["decision"].(map[string]any)["ruling_proposal"].(map[string]any)
	if anyString(proposal["status"]) != "active" {
		t.Fatalf("confirmed = %#v", confirmed)
	}

	missing := readAuthed(t, h.baseURL+"/brief/decisions/"+url.PathEscape("ruling:R-20261130-99"), h.humanAccessToken, http.StatusNotFound)
	if codeOf(missing) != "not_found" {
		t.Fatalf("missing = %#v", missing)
	}
}
