package server

import (
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/primitives"
	"context"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseBriefRollup(t *testing.T) {
	summary, ok := parseBriefRollup([]string{"summary"})
	if !ok || !summary {
		t.Fatalf("summary: %v %v", summary, ok)
	}
	summary, ok = parseBriefRollup([]string{"full"})
	if !ok || summary {
		t.Fatalf("full: %v %v", summary, ok)
	}
	for _, values := range [][]string{nil, {}, {"other"}, {"full", "summary"}, {""}} {
		if _, ok := parseBriefRollup(values); ok {
			t.Fatalf("accepted %q", values)
		}
	}
}

type briefResponseProbe struct {
	*httptest.ResponseRecorder
	onHeaders func()
}

func (p briefResponseProbe) WriteHeader(status int) {
	p.onHeaders()
	p.ResponseRecorder.WriteHeader(status)
}

func TestBriefReleasesReaderBeforeResponse(t *testing.T) {
	h := newPrimitivesTestServer(t)
	db := h.workspace.DB()
	db.SetMaxOpenConns(1)
	opts := handlerOptions{primitiveStore: h.primitiveStore, authStore: auth.NewStore(db)}
	r := httptest.NewRequest("GET", "/brief", nil)
	cacheAuthenticatedPrincipal(r, &auth.Principal{ActorID: "reader", PrincipalKind: "human"})
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	r = r.WithContext(primitives.WithRequestAccessScope(ctx, primitives.AccessScope{ActorID: "reader"}))
	w := briefResponseProbe{httptest.NewRecorder(), func() {
		if n := db.Stats().InUse; n != 0 {
			t.Fatalf("HTTP headers written with %d active readers", n)
		}
	}}
	// A human with lapsed asks reads workspace grant status on the same
	// connection before its response can be sent.
	result, err := readBriefResponse(r, opts, lapsedBriefFixture{}, primitives.BriefReader{Kind: "human", ActorID: "reader"})
	if err != nil || result["has_agent_grants"] != false {
		t.Fatalf("grant probe: %v, %v", result, err)
	}
	handleGetBriefV1(w, r, opts)
	if w.Code != 200 {
		t.Fatal(w.Result().Status)
	}
}

type lapsedBriefFixture struct{}

func (lapsedBriefFixture) Brief(context.Context, primitives.BriefReader, time.Time) (map[string]any, error) {
	return map[string]any{"lapsed_asks": []map[string]any{{"title": "expired"}}}, nil
}
