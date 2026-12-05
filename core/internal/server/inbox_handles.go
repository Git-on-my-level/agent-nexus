package server

import (
	"context"
	"net/http"

	"agent-nexus-core/internal/primitives"
)

func resolveInboxHandle(w http.ResponseWriter, r *http.Request, store PrimitiveStore, ref string) (string, bool) {
	if canonical, ok := store.(*primitives.Store); ok {
		id, err := canonical.InboxLookupID(r.Context(), ref)
		if err != nil {
			writeReadInternalError(w, r, err, "failed to resolve inbox item")
			return "", false
		}
		return id, true
	}
	return ref, true
}

func addInboxRefs(ctx context.Context, store PrimitiveStore, items []map[string]any) error {
	if canonical, ok := store.(*primitives.Store); ok {
		return canonical.AddInboxRefs(ctx, items, "id", "ref")
	}
	return nil
}
