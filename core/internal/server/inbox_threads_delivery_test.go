package server

import (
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
