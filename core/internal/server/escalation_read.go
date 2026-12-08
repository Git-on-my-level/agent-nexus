package server

import (
	"agent-nexus-core/internal/primitives"
	"context"
	"strings"
)

// NewEscalationReadCheck reports whether a principal may read an ask event,
// using the same relational access policy as every scoped read.
func NewEscalationReadCheck(store *primitives.Store) func(context.Context, string, string) bool {
	if store == nil {
		return nil
	}
	return func(ctx context.Context, principalID, askID string) bool {
		if strings.TrimSpace(principalID) == "" {
			return false
		}
		scoped := primitives.WithRequestAccessScope(ctx, primitives.AccessScope{ActorID: principalID})
		return store.CanAccessResource(scoped, "event", askID)
	}
}
