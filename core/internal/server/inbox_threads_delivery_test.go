package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func TestInboxDeliveryRuntimeFailuresNeedHuman(t *testing.T) {
	now := time.Now().UTC()
	st := primitives.InboxThreadState{Mailbox: "waiting", OwnerAgentActorID: "agent-1"}
	roster := inboxRoster{byActor: map[string]inboxAgent{"agent-1": {ActorID: "agent-1", Display: "Builder", Host: "build-host", Lifecycle: "active"}}}
	for code, want := range map[string]struct {
		reason    string
		retryable bool
	}{
		"runtime_auth_failed":   {"Builder on build-host needs sign-in", false},
		"runtime_config_failed": {"Builder on build-host could not start: its runtime setup needs fixing (working directory or trust settings)", false},
		"runtime_failed":        {"runtime_failed", true},
	} {
		wake := &primitives.AgentWakeup{WakeupID: "w1", TargetActorID: "agent-1", Status: primitives.AgentWakeupStatusFailed, FailureReason: code, FailedAt: now.Format(time.RFC3339Nano)}
		out, _ := inboxDelivery(st, roster, wake, now).(map[string]any)
		if out["state"] != "failed" || out["reason"] != want.reason || out["retryable"] != want.retryable || out["failure_reason"] != code {
			t.Fatalf("%s: %#v", code, out)
		}
	}
}

type unavailableWakes struct{ inboxThreadStore }

func (unavailableWakes) InboxThreadWakes(context.Context, []string) (map[string]primitives.AgentWakeup, error) {
	return nil, errors.New("read failed")
}

func TestInboxDeliverySharedOwner(t *testing.T) {
	st := primitives.InboxThreadState{ThreadID: "a", Mailbox: "waiting", OwnerAgentActorID: "agent"}
	c := inboxSummaryContext{now: time.Now(), roster: inboxRoster{byActor: map[string]inboxAgent{"agent": {WakeState: "online", ActiveRun: map[string]any{"id": "other", "thread_id": "b"}}}}, wakes: map[string]primitives.AgentWakeup{
		"a": {TargetActorID: "agent", WakeupID: "one", Status: "completed"},
		"b": {TargetActorID: "agent", WakeupID: "two", Status: "claimed", ClaimedAt: time.Now().Format(time.RFC3339Nano)},
	}}
	for id, want := range map[string]string{"a": "idle", "b": "running", "c": "delivered"} {
		st.ThreadID = id
		if d := c.delivery(st).(map[string]any); d["state"] != want || d["run_id"] != "" {
			t.Fatalf("%s: %v", id, d)
		}
	}
	c.wakes, c.wakeErr = loadInboxThreadWakes(context.Background(), unavailableWakes{}, []primitives.InboxThreadState{st})
	if d := c.delivery(st).(map[string]any); d["state"] != "queued" || d["reason"] != "Wake status unavailable" {
		t.Fatal(d)
	}
}
