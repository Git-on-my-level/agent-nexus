package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"agent-nexus-cli/internal/config"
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
	res, err := a.collectPagedCards(context.Background(), cfg, "cards list", "cards.list", nil, nil)
	if err != nil {
		t.Fatalf("collectPagedCards: %v", err)
	}
	if pagesServed != cardListPageCap {
		t.Fatalf("pagesServed = %d, want %d", pagesServed, cardListPageCap)
	}
	body := commandResultBody(res)
	if _, hasCursor := body["next_cursor"]; hasCursor {
		t.Fatalf("capped card list must not emit next_cursor: %#v", body["next_cursor"])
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
	res, err := a.collectPagedCards(context.Background(), cfg, "cards list", "cards.list", nil, nil)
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
