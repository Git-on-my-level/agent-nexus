package app

import (
	"strings"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
)

// bridgeStatusFreshness matches the doctor's fresh_local_status check.
const bridgeStatusFreshness = 10 * time.Second

// bridgeRuntimeAdapter names a registered wake runtime: the preset name, or
// "custom" for an exact --runtime file. An agent without a runtime has none.
func bridgeRuntimeAdapter(r *hostbridge.Runtime) string {
	if r == nil {
		return ""
	}
	if r.Adapter != "" {
		return r.Adapter
	}
	return "custom"
}

// bridgeAgentSummaries is one row per registered agent so an operator sees
// at a glance which jobs run and why wake is off. Ready means the running
// service reported every enabled job ready within the freshness window.
func bridgeAgentSummaries(r hostbridge.Registry, running bool, state *localBridgeState, now time.Time) []map[string]any {
	fresh := running && state != nil && now.Sub(state.At) < bridgeStatusFreshness
	presets := strings.Join(hostbridge.AdapterPresetNames(), "|")
	out := []map[string]any{}
	for _, w := range r.Workspaces {
		for _, agent := range w.Agents {
			key := hostbridge.AgentKey(w, agent)
			ready := fresh
			for kind, enabled := range agent.Jobs {
				if enabled && fresh && !state.Ready[key+"\x00"+kind] {
					ready = false
				}
			}
			row := map[string]any{
				"workspace_id": w.ID, "agent": agent.Name, "actor_id": agent.ActorID,
				"answers": agent.Jobs["answers"], "wake": agent.Jobs["wake"],
				"adapter": bridgeRuntimeAdapter(agent.Runtime), "ready": ready,
			}
			switch {
			case !agent.Jobs["wake"] && agent.Runtime == nil:
				row["reason"] = "wake_off: no runtime; run anx bridge add --as " + agent.Name + " --adapter <" + presets + ">"
			case !agent.Jobs["wake"]:
				row["reason"] = "wake_off: disabled; run anx bridge add --as " + agent.Name + " --wake"
			case !running:
				row["reason"] = "service_stopped: run anx bridge start"
			case !fresh:
				row["reason"] = "status_stale: the service has not reported recently; run anx bridge doctor"
			case !ready:
				row["reason"] = "job_not_ready: run anx bridge doctor; settle stuck wake receipts with anx bridge reconcile --as " + agent.Name + " --workspace " + w.ID + " --dry-run"
			}
			out = append(out, row)
		}
	}
	return out
}
