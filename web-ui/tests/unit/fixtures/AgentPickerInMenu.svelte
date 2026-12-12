<script>
  // Test fixture: AgentPicker inside InboxMenu, as the composer opens it, so
  // key handling is exercised with the menu's own arrow-key stepping.
  import AgentPicker from "../../../src/lib/components/inbox/AgentPicker.svelte";
  import InboxMenu from "../../../src/lib/components/inbox/InboxMenu.svelte";

  let { agents, onPick } = $props();
  let anchor = $state(null);
</script>

<button bind:this={anchor} type="button">To</button>
{#if anchor}
  <InboxMenu {anchor} onClose={() => {}} keepFocus>
    <AgentPicker {agents} {onPick} />
  </InboxMenu>
{/if}
