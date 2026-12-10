// Inbox delivery projection: what the owner agent of a waiting thread is
// doing right now, from the roster's live run and the thread's latest wake.

package server

import (
	"context"
	"strings"
	"time"

	"agent-nexus-core/internal/primitives"
)

// inboxWakeStaleAfter is how long a claimed wake reads as running before the
// inbox treats the bridge as gone and offers a retry.
const inboxWakeStaleAfter = 45 * time.Minute

// inboxThreadWakeStore is implemented by stores that can batch-read the latest
// wake per waiting inbox thread.
type inboxThreadWakeStore interface {
	InboxThreadWakes(context.Context, []string) (map[string]primitives.AgentWakeup, error)
}

// loadInboxThreadWakes reads the latest owner wake for the page's waiting
// threads in one query; a store without wakes yields none.
func loadInboxThreadWakes(ctx context.Context, store inboxThreadStore, threads []primitives.InboxThreadState) map[string]primitives.AgentWakeup {
	wakes, ok := store.(inboxThreadWakeStore)
	if !ok {
		return nil
	}
	ids := []string{}
	for _, st := range threads {
		if st.Mailbox == "waiting" && st.OwnerAgentActorID != "" {
			ids = append(ids, st.ThreadID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	out, err := wakes.InboxThreadWakes(ctx, ids)
	if err != nil {
		return nil
	}
	return out
}

func inboxDelivery(st primitives.InboxThreadState, roster inboxRoster, wake *primitives.AgentWakeup, now time.Time) any {
	if st.Mailbox != "waiting" || st.OwnerAgentActorID == "" {
		return nil
	}
	agent, ok := roster.byActor[st.OwnerAgentActorID]
	out := map[string]any{"target_actor_id": st.OwnerAgentActorID, "target_display": st.OwnerAgentActorID, "target_host": "", "started_at": "", "run_id": "", "reason": ""}
	if ok {
		out["target_display"], out["target_host"] = agent.Display, agent.Host
	}
	status := ""
	if wake != nil && wake.TargetActorID == st.OwnerAgentActorID {
		status = wake.Status
		out["wakeup_id"], out["wake_status"] = wake.WakeupID, wake.Status
		if wake.FailureReason != "" {
			out["failure_reason"] = wake.FailureReason
		}
	}
	canRetry := ok && agent.Lifecycle != "revoked"
	retry := func(state, reason, finished string) any {
		out["state"], out["reason"], out["retryable"] = state, reason, canRetry
		if finished != "" {
			out["finished_at"] = finished
		}
		return out
	}
	switch {
	case status == primitives.AgentWakeupStatusFailed:
		if reason, ok := inboxWakeNeedsHuman(wake.FailureReason, anyString(out["target_display"]), anyString(out["target_host"])); ok {
			// A retry cannot succeed until a human signs the runtime in or
			// fixes its setup on that host.
			canRetry = false
			return retry("failed", reason, inboxTime(wake.FailedAt))
		}
		return retry("failed", firstNonEmptyString(wake.FailureReason, "Delivery failed"), inboxTime(wake.FailedAt))
	case ok && agent.ActiveRun != nil:
		out["state"], out["run_id"], out["started_at"] = "running", agent.ActiveRun["id"], agent.ActiveRun["started_at"]
		return out
	case status == primitives.AgentWakeupStatusClaimed:
		claimed, err := time.Parse(time.RFC3339Nano, wake.ClaimedAt)
		if err != nil {
			break
		}
		stale := claimed.Add(inboxWakeStaleAfter)
		out["started_at"], out["stale_at"] = inboxTime(wake.ClaimedAt), stale.UTC().Format(time.RFC3339)
		if now.Before(stale) {
			out["state"] = "running"
			return out
		}
		return retry("stalled", "No result reported by the bridge", "")
	case status == primitives.AgentWakeupStatusCompleted:
		return retry("idle", "Agent finished without replying", inboxTime(wake.CompletedAt))
	}
	switch {
	case !ok:
		out["state"] = "queued"
	case agent.WakeState == "online":
		out["state"] = "delivered"
	case agent.WakeState == "answer_only":
		out["state"], out["reason"] = "queued", "Agent is not wakeable now; it reads the thread on its next run."
	default:
		out["state"], out["reason"] = "offline", "Agent has not been seen for 7 days; reroute to an online agent."
	}
	return out
}

// inboxTime normalizes a stored RFC 3339 timestamp to second precision UTC.
func inboxTime(at string) string {
	at = strings.TrimSpace(at)
	if parsed, err := time.Parse(time.RFC3339Nano, at); err == nil {
		return parsed.UTC().Format(time.RFC3339)
	}
	return at
}

// Wake failure codes a host bridge reports when the runtime ran but cannot
// work until a human acts on that host.
const (
	inboxWakeRuntimeAuthFailed   = "runtime_auth_failed"
	inboxWakeRuntimeConfigFailed = "runtime_config_failed"
)

// inboxWakeNeedsHuman names the human action a wake failure needs, or false
// when a retry may succeed.
func inboxWakeNeedsHuman(code, agent, host string) (string, bool) {
	who := firstNonEmptyString(agent, "The agent")
	if host != "" {
		who += " on " + host
	}
	switch code {
	case inboxWakeRuntimeAuthFailed:
		return who + " needs sign-in", true
	case inboxWakeRuntimeConfigFailed:
		return who + " could not start: its runtime setup needs fixing (working directory or trust settings)", true
	}
	return "", false
}
