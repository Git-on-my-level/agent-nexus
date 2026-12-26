package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

func TestCollectPagedCardsMarksTruncationWithoutBrokenCursor(t *testing.T) {
	t.Parallel()
	var pagesServed int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pagesServed++
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"cards":[{"id":"card-%d"}],"next_cursor":"cur-%d"}`, pagesServed, pagesServed)
	}))
	defer server.Close()

	a := newTestApp(t)
	cfg := config.Resolved{BaseURL: server.URL, Timeout: 10 * time.Second, AccessToken: "tok"}
	res, err := a.collectPagedCards(context.Background(), cfg, "cards list", "cards.list", nil, nil, cardPage{})
	if err != nil {
		t.Fatalf("collectPagedCards: %v", err)
	}
	if pagesServed != cardListPageCap {
		t.Fatalf("pagesServed = %d, want %d", pagesServed, cardListPageCap)
	}
	body := commandResultBody(res)
	if want := fmt.Sprintf("cur-%d", cardListPageCap); body["next_cursor"] != want {
		t.Fatalf("next_cursor = %#v, want the last page's %q", body["next_cursor"], want)
	}
	if body["list_truncated"] != true {
		t.Fatalf("list_truncated = %#v, want true", body["list_truncated"])
	}
	if len(asSlice(body["cards"])) != cardListPageCap {
		t.Fatalf("cards = %d, want %d", len(asSlice(body["cards"])), cardListPageCap)
	}
	foundWarn := false
	for _, w := range res.Warnings {
		if w.Code == "list_truncated" {
			foundWarn = true
			break
		}
	}
	if !foundWarn {
		t.Fatalf("missing list_truncated warning: %#v", res.Warnings)
	}
}

func TestCollectPagedCardsCompleteLastPageIsNotTruncated(t *testing.T) {
	t.Parallel()
	var pagesServed int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pagesServed++
		w.Header().Set("Content-Type", "application/json")
		if pagesServed < 3 {
			fmt.Fprintf(w, `{"cards":[{"id":"card-%s"}],"next_cursor":"cur-%d"}`, strconv.Itoa(pagesServed), pagesServed)
			return
		}
		fmt.Fprintf(w, `{"cards":[{"id":"card-%s"}]}`, strconv.Itoa(pagesServed))
	}))
	defer server.Close()

	a := newTestApp(t)
	cfg := config.Resolved{BaseURL: server.URL, Timeout: 10 * time.Second, AccessToken: "tok"}
	res, err := a.collectPagedCards(context.Background(), cfg, "cards list", "cards.list", nil, nil, cardPage{})
	if err != nil {
		t.Fatalf("collectPagedCards: %v", err)
	}
	body := commandResultBody(res)
	if _, hasCursor := body["next_cursor"]; hasCursor {
		t.Fatalf("unexpected next_cursor: %#v", body["next_cursor"])
	}
	if _, hasTrunc := body["list_truncated"]; hasTrunc {
		t.Fatalf("unexpected list_truncated: %#v", body["list_truncated"])
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %#v", res.Warnings)
	}
	if len(asSlice(body["cards"])) != 3 {
		t.Fatalf("cards = %d, want 3", len(asSlice(body["cards"])))
	}
}

func TestCardsListCompactUsesCompactViewOnEveryPage(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/cards" || query.Get("limit") != "50" || query.Get("view") != "compact" || query.Get("state") != "archived" {
			t.Errorf("unexpected compact card request %s", r.URL.RequestURI())
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch query.Get("cursor") {
		case "":
			fmt.Fprint(w, `{"view":"compact","cards":[{"ref":"card:first","summary":"first summary"}],"next_cursor":"first-page"}`)
		case "first-page":
			fmt.Fprint(w, `{"view":"compact","cards":[{"ref":"card:second","summary":"second summary"}],"next_cursor":""}`)
		default:
			t.Errorf("unexpected cursor %q", query.Get("cursor"))
			http.Error(w, "unexpected cursor", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	payload := assertEnvelopeOK(t, runCLIForTest(t, t.TempDir(), nil, nil, []string{
		"--json", "--base-url", server.URL, "cards", "list", "--compact", "--archived-only", "--all",
	}))
	body := asMap(payload["result"])
	cards := asSlice(body["cards"])
	if len(cards) != 2 || asMap(cards[0])["summary"] != "first summary" || asMap(cards[1])["summary"] != "second summary" {
		t.Fatalf("unexpected cards %#v", cards)
	}
	if _, hasCursor := body["next_cursor"]; hasCursor || body["view"] != "compact" {
		t.Fatalf("unexpected compact inventory fields %#v", body)
	}
}

func TestCardsListCompactRejectsCoreWithoutCompactView(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") != "" {
			t.Error("followed a cursor from a full card response")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"cards":[{"ref":"card:first","plan":{}}],"next_cursor":"first-page"}`)
	}))
	defer server.Close()

	a := newTestApp(t)
	cfg := config.Resolved{BaseURL: server.URL, Timeout: time.Second, AccessToken: "tok"}
	result, err := a.collectPagedCards(context.Background(), cfg, "cards list", "cards.list", nil, withQueryValue(nil, "view", "compact"), cardPage{})
	var normalized *errnorm.Error
	if result != nil || !errors.As(err, &normalized) || normalized.Code != "card_view_unsupported" {
		t.Fatalf("result=%v err=%v", result, err)
	}
}

func TestCardsListCompactPreflight(t *testing.T) {
	t.Parallel()
	for _, flags := range [][]string{
		{"--compact", "--board", "board:work"},
		{"--board-id=work", "--compact=true"},
	} {
		name, err := preflightConfigIndependentUsage(append([]string{"cards", "list"}, flags...))
		var normalized *errnorm.Error
		if name != "cards list" || !errors.As(err, &normalized) || normalized.Code != "invalid_flags" {
			t.Fatalf("%v: name=%q err=%v", flags, name, err)
		}
	}
	if _, err := preflightConfigIndependentUsage([]string{"cards", "list", "--compact=false", "--board", "work"}); err != nil {
		t.Fatal(err)
	}
}
