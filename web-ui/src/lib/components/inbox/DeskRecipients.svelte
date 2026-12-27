<script>
  import { agentLabel } from "$lib/inboxThreadModel.js";
  import { isActiveAgent } from "$lib/inboxRecipientFallback.js";
  let { agents, ids, onPick, onConfirm, onCancel, footer } = $props();
  const choices = $derived(
    ids
      ? ids.map((id) => agents.find((a) => a.id === id)).filter(Boolean)
      : agents.filter((agent) => isActiveAgent(agent)),
  );
</script>

{#each choices as agent (agent.id)}
  <button
    type="button"
    class="menu-item"
    onclick={() =>
      onConfirm ? onConfirm(agent.id, agentLabel(agent)) : onPick(agent.id)}
  >
    {agentLabel(agent)}
  </button>
{:else}
  <span>No recipients available</span>
{/each}
{#if onCancel}<button type="button" onclick={onCancel}>Cancel</button>{/if}
{@render footer?.()}
