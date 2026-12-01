package server

import (
	"context"
	"net/http"
	"time"

	"agent-nexus-core/internal/primitives"
)

type overviewVisitStore interface {
	OverviewVisible(context.Context, map[string]bool, map[string]bool, func(string, string) bool, time.Time) (map[string]any, error)
	OverviewChanges(context.Context, string, []map[string]any, bool, func(string, string) bool, time.Time) (primitives.OverviewChanges, error)
	LoadOverviewChanges(context.Context, string, func(string, string) bool, time.Time) (primitives.OverviewChanges, error)
	RecordOverviewVisit(context.Context, string, []map[string]any, time.Time) error
}

func overviewPrincipal(r *http.Request) string {
	p, ok := cachedAuthenticatedPrincipal(r)
	if !ok || p == nil || p.AgentID == "" {
		return ""
	}
	return p.PrincipalKind + ":" + p.AgentID
}

func handleOverviewChanges(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	store, ok := opts.primitiveStore.(overviewVisitStore)
	if !ok {
		writeError(w, 503, "overview_unavailable", "overview store is not configured")
		return
	}
	closeRead := func() {}
	if canonical, ok := opts.primitiveStore.(*primitives.Store); ok {
		ctx, close, err := canonical.BeginResourceRead(r.Context())
		if err != nil {
			writeError(w, 500, "internal_error", "overview changes could not be loaded")
			return
		}
		closeRead = close
		defer closeRead()
		r = r.WithContext(ctx)
	}
	now := time.Now().UTC()
	d, err := store.LoadOverviewChanges(r.Context(), overviewPrincipal(r), planVisibility(r, opts), now)
	closeRead()
	if err != nil {
		writeError(w, 500, "internal_error", "overview changes could not be loaded")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"since": d.Since, "generated_at": d.GeneratedAt, "items": d.Items, "truncated": d.Truncated})
}
