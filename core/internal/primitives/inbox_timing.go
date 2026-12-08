package primitives

import (
	"context"
	"time"
)

type inboxTimingKey struct{}

// Inbox timings are request-local. The finite inbox handlers record phases
// sequentially; repeated phases (for example two fork events) accumulate.
func WithInboxTimings(ctx context.Context) (context.Context, map[string]time.Duration) {
	phases := make(map[string]time.Duration)
	return context.WithValue(ctx, inboxTimingKey{}, phases), phases
}

func InboxPhase(ctx context.Context, name string) func() {
	phases, _ := ctx.Value(inboxTimingKey{}).(map[string]time.Duration)
	if phases == nil {
		return func() {}
	}
	start := time.Now()
	return func() { phases[name] += time.Since(start) }
}
