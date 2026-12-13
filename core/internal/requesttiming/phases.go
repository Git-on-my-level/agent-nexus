// Package requesttiming collects phases on the sequential path of a single request.
package requesttiming

import (
	"context"
	"time"
)

type key struct{}
type Phases struct {
	Durations map[string]time.Duration
	Counts    map[string]int
	Rows      map[string]int
	Marks     map[string]time.Time
}

func Start(ctx context.Context) (context.Context, *Phases) {
	p := &Phases{Durations: make(map[string]time.Duration), Counts: make(map[string]int)}
	return context.WithValue(ctx, key{}, p), p
}

// Phase returns an idempotent stop function so an early return and the normal
// commit path can both finish a timer at the end of its actual lifetime.
func Phase(ctx context.Context, name string) func() {
	p, _ := ctx.Value(key{}).(*Phases)
	if p == nil {
		return func() {}
	}
	start := time.Now()
	return func() {
		if !start.IsZero() {
			p.Durations[name] += time.Since(start)
			p.Counts[name]++
			start = time.Time{}
		}
	}
}

// Mark records an instant for comparing two boundaries on a timed request.
func Mark(ctx context.Context, name string) {
	if p, _ := ctx.Value(key{}).(*Phases); p != nil {
		if p.Marks == nil {
			p.Marks = make(map[string]time.Time)
		}
		p.Marks[name] = time.Now()
	}
}
