<script>
  import { agentRoster, startAgentRoster } from "$lib/agentRoster.js";
  import { workingAgentCount } from "$lib/agentPresence.js";

  /**
   * How many agents are working right now, beside Agents in the rail: a
   * live dot and the number. Reads the shared roster loader the Agents
   * page uses (one loader per workspace, stream-driven), started after
   * first paint so the page's own reads go first. Zero renders nothing.
   */
  let { workspace = "", enabled = false } = $props();

  $effect(() => {
    if (!enabled || !workspace) return;
    const key = workspace;
    let release = () => {};
    const timer = setTimeout(() => {
      release = startAgentRoster(key);
    }, 2000);
    return () => {
      clearTimeout(timer);
      release();
    };
  });

  const count = $derived(
    enabled && $agentRoster.workspace === workspace
      ? workingAgentCount($agentRoster.agents)
      : 0,
  );
  const label = $derived(
    `${count} ${count === 1 ? "agent" : "agents"} working`,
  );
</script>

{#if count > 0}
  <span
    class="rail-working"
    aria-label={label}
    title={label}
    data-agents-working-count
    ><i class="dot is-live" aria-hidden="true"></i>{count}</span
  >
{/if}
