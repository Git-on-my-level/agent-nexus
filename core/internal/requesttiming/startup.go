package requesttiming

import (
	"context"
	"time"
)

// Startup timing is enabled only for the serving entrypoint.
type startupKey struct{}
type startup struct {
	start time.Time
	print func(string, ...any)
	now   func() time.Time
}

func WithStartup(ctx context.Context, print func(string, ...any)) context.Context {
	return context.WithValue(ctx, startupKey{}, startup{time.Now(), print, time.Now})
}
func StartupPhase(ctx context.Context, name string) func() {
	s, ok := ctx.Value(startupKey{}).(startup)
	if !ok {
		return func() {}
	}
	start := s.now()
	return func() { s.print("startup phase=%s ms=%d", name, s.now().Sub(start).Milliseconds()) }
}
func StartupReady(ctx context.Context) {
	if s, ok := ctx.Value(startupKey{}).(startup); ok {
		s.print("startup ready_ms=%d", s.now().Sub(s.start).Milliseconds())
	}
}

func StartupStep(ctx context.Context, name string, run func() error) error {
	defer StartupPhase(ctx, name)()
	return run()
}
