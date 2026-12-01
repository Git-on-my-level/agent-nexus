<script>
  import { untrack } from "svelte";

  import { PAGE_SIZE } from "$lib/accessDirectory.js";
  import AgentRow from "$lib/components/access/AgentRow.svelte";

  /**
   * One group of the agent directory: a heading with its count, the first
   * page of rows, and a "Show more" that adds the next page. A long tail of
   * idle personas costs one button, not hundreds of rows.
   */
  let {
    group,
    fallbackLabel = "",
    now = Date.now(),
    canRestore = false,
    restoring = "",
    selectedId = "",
    onopen = () => {},
    onrestore = () => {},
  } = $props();

  let step = $derived(group.pageSize ?? PAGE_SIZE);
  let limit = $state(untrack(() => group.pageSize ?? PAGE_SIZE));
  let rows = $derived(group.entries.slice(0, limit));
  let hidden = $derived(Math.max(0, group.entries.length - limit));
</script>

{#if group.label}
  <h3 class="persona-group" data-directory-group={group.key}>
    {group.label}<span class="font-normal text-fg-muted"
      >{group.entries.length}</span
    >
  </h3>
{/if}
<ul aria-label={group.label || fallbackLabel}>
  {#each rows as entry (entry.id)}
    <AgentRow
      {entry}
      {now}
      {canRestore}
      restoring={restoring === entry.id}
      selected={selectedId === entry.id}
      {onopen}
      {onrestore}
    />
  {/each}
</ul>
{#if hidden}
  <button
    type="button"
    class="persona-more"
    data-directory-more={group.key}
    onclick={() => (limit += step)}
    >Show {Math.min(step, hidden)} more
    <span class="font-normal text-fg-muted">· {hidden} not shown</span></button
  >
{/if}

<style>
  .persona-group {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
    padding: 0.75rem 1rem 0.375rem;
    border-top: 1px solid var(--line);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--fg);
  }
  .persona-group:first-of-type {
    border-top: 0;
  }
  .persona-more {
    display: block;
    width: 100%;
    min-height: 2.75rem;
    padding: 0 1rem;
    border-top: 1px solid var(--line-subtle);
    text-align: left;
    font-size: 11px;
    font-weight: 500;
    color: var(--fg);
  }
  .persona-more:hover {
    background: var(--panel-hover);
  }
</style>
