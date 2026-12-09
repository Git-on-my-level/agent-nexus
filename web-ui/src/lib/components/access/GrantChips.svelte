<script>
  import { tooltip } from "$lib/actions/tooltip.js";
  import { requestedGrants } from "$lib/accessGrant.js";
  import { grantInfo } from "$lib/authAdminModel.js";
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * An agent's permissions as chips, highest risk first. `grants` is null
   * when neither the roster nor the principal inventory said what it holds:
   * that reads "Couldn't load", never as holding nothing. A pending request
   * adds dashed "Asked" chips for what it does not hold yet.
   */
  let { grants = [], request = null } = $props();

  let asked = $derived(
    request
      ? requestedGrants(request).filter((id) => !(grants ?? []).includes(id))
      : [],
  );
</script>

{#if grants === null}
  <span
    class="grants-unknown inline-flex items-center rounded-xs px-1.5 py-0.5 text-micro font-medium text-danger-text"
    data-grants-unknown
    use:tooltip={"The roster and the principal list both failed to say what this agent holds."}
    >Couldn’t load</span
  >
{:else}
  <span class="inline-flex flex-wrap items-center gap-1" data-grant-chips>
    {#each grants as id (id)}
      {@const info = grantInfo(id)}
      {#if info.risk === "high"}
        <span
          class="inline-flex items-center gap-1 whitespace-nowrap rounded-xs bg-warn-soft px-1.5 py-0.5 text-micro font-medium text-warn-text"
          data-grant-chip={id}
          use:tooltip={`${info.label}: highest risk. ${info.description}`}
          ><Icon name="shield" class="h-3 w-3" />{info.short}</span
        >
      {:else}
        <span
          class="inline-flex items-center whitespace-nowrap rounded-xs bg-sunken px-1.5 py-0.5 text-micro text-secondary"
          data-grant-chip={id}
          use:tooltip={`${info.label}. ${info.description}`}>{info.short}</span
        >
      {/if}
    {/each}
    {#if asked.length}
      <span
        class="inline-flex items-center whitespace-nowrap rounded-xs border border-dashed border-edge px-1.5 py-px text-micro text-secondary"
        data-grant-asked={asked.join(" ")}
        use:tooltip={`Asked for ${asked.map((id) => grantInfo(id).label).join(" and ")}; waiting for you at the top of this page.`}
        >{asked.length === 1
          ? `Asked: ${grantInfo(asked[0]).short}`
          : `Asked for ${asked.length}`}</span
      >
    {/if}
    {#if !grants.length && !asked.length}
      <span class="text-micro text-tertiary" aria-hidden="true">—</span>
      <span class="sr-only">No permissions</span>
    {/if}
  </span>
{/if}

<style>
  .grants-unknown {
    box-shadow: inset 0 0 0 1px
      color-mix(in srgb, var(--danger) 45%, transparent);
  }
</style>
