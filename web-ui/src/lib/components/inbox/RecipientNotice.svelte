<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { inboxContext } from "./inboxContext.js";

  /**
   * One quiet line above the composer when `To:` is not the thread's owner
   * because the owner cannot take a reply (System, or an inactive agent):
   * "System doesn’t take replies · sending to claude". The `To:` pill beside
   * it still changes the recipient in one click. With no active agent at all
   * it says so (and the composer keeps Send off).
   *
   * @type {{ rowKey: string, workspaceKey: string }}
   */
  let { rowKey, workspaceKey } = $props();

  const { store } = inboxContext();

  const plan = $derived(store.recipientPlan(rowKey));
  // A fallback reads the whole roster, not just the agents this page names.
  $effect(() => {
    if ((plan.replaced || plan.none) && workspaceKey)
      void store.ensureAllAgents(workspaceKey);
  });
</script>

{#if plan.notice}
  <p
    class="composer-notice"
    class:is-warn={plan.none}
    role="status"
    data-recipient-notice={plan.reason || "none"}
  >
    <Icon name={plan.none ? "alert" : "info"} /><span>{plan.notice}</span>
  </p>
{/if}
