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
    {group.label}<span class="font-normal">{group.entries.length}</span>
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
    <span class="text-tertiary">· {hidden} not shown</span></button
  >
{/if}

<style>
  .persona-group {
    display: flex;
    align-items: baseline;
    gap: var(--space-8);
    padding: var(--space-20) var(--space-8) var(--space-6);
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
    color: var(--text-secondary);
  }
  .persona-group:first-of-type {
    padding-top: var(--space-8);
  }
  .persona-group > span {
    color: var(--text-tertiary);
  }
  .persona-more {
    display: flex;
    align-items: center;
    gap: var(--space-6);
    width: 100%;
    min-height: 36px;
    padding: 0 var(--space-8);
    border-radius: var(--radius-sm);
    text-align: left;
    font-size: var(--text-sm);
    color: var(--text-secondary);
  }
  .persona-more:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
</style>
