package server

import (
	"testing"
	"time"

	"agent-nexus-core/internal/series"
)

func TestSeriesIngressConcurrencyRejectionDoesNotConsumeMinuteQuota(t *testing.T) {
	t.Parallel()

	g := newSeriesIngress()
	now := time.Date(2026, 12, 26, 12, 0, 10, 0, time.UTC)

	releases := make([]func(), 0, series.MaxAdapterConcurrentRequests)
	for i := 0; i < series.MaxAdapterConcurrentRequests; i++ {
		release, retryAfter := g.admit("adapter-a", now)
		if retryAfter != 0 || release == nil {
			t.Fatalf("admit %d failed unexpectedly: retryAfter=%d", i, retryAfter)
		}
		releases = append(releases, release)
	}

	// Excess concurrent requests must be rejected with Retry-After: 1 without
	// consuming the adapter or workspace per-minute request budget.
	for i := 0; i < series.MaxAdapterRequestsPerMinute+5; i++ {
		release, retryAfter := g.admit("adapter-a", now)
		if retryAfter != 1 || release != nil {
			t.Fatalf("expected concurrency rejection (retryAfter=1, release=nil), got retryAfter=%d releaseNonNil=%t", retryAfter, release != nil)
		}
	}

	// Releasing all active slots (and calling release twice to verify idempotence)
	// must allow the remaining per-minute budget to be admitted.
	for _, release := range releases {
		release()
		release()
	}

	release, retryAfter := g.admit("adapter-a", now)
	if retryAfter != 0 || release == nil {
		t.Fatalf("expected admit after concurrency release to succeed, got retryAfter=%d", retryAfter)
	}
	release()

	g.mu.Lock()
	gotAdapterRequests := g.adapters["adapter-a"].requests
	gotWorkspaceRequests := g.workspace.requests
	gotAdapterActive := g.adapters["adapter-a"].active
	gotWorkspaceActive := g.workspace.active
	g.mu.Unlock()

	wantRequests := series.MaxAdapterConcurrentRequests + 1
	if gotAdapterRequests != wantRequests || gotWorkspaceRequests != wantRequests {
		t.Fatalf("requests counted = (adapter=%d, workspace=%d), want %d", gotAdapterRequests, gotWorkspaceRequests, wantRequests)
	}
	if gotAdapterActive != 0 || gotWorkspaceActive != 0 {
		t.Fatalf("active slots leaked: adapter=%d workspace=%d", gotAdapterActive, gotWorkspaceActive)
	}
}
