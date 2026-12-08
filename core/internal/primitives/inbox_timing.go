package primitives

import (
	"agent-nexus-core/internal/requesttiming"
	"context"
	"time"
)

func WithInboxTimings(ctx context.Context) (context.Context, map[string]time.Duration) {
	ctx, p := requesttiming.Start(ctx)
	return ctx, p.Durations
}

func InboxPhase(ctx context.Context, name string) func() { return requesttiming.Phase(ctx, name) }
