<script>
  /**
   * List row shell: an unboxed, hairline-divided row (`--bg-hover` on hover)
   * with a right-edge slot that swaps resting metadata (e.g. timestamp) for
   * quick actions on hover/focus, plus a right-click / long-press context
   * menu. Quick-actions stay a sibling of the row link (no nested
   * interactives). Inside a `.pg-list` the last row drops its divider.
   */

  import ContextMenuHost from "$lib/components/ContextMenuHost.svelte";

  /** @type {{
   *   class?: string,
   *   row?: import('svelte').Snippet,
   *   meta?: import('svelte').Snippet | null,
   *   actions?: import('svelte').Snippet | null,
   *   contextMenuItems?: Array<{ key: string, label: string, onSelect: () => void, danger?: boolean, disabled?: boolean }>,
   * }} */
  let {
    class: extraClass = "",
    row,
    meta = null,
    actions = null,
    contextMenuItems = [],
  } = $props();

  let hasContextMenu = $derived(
    Array.isArray(contextMenuItems) && contextMenuItems.length > 0,
  );
</script>

<ContextMenuHost items={contextMenuItems} disabled={!hasContextMenu}>
  <div class="group/row list-row-shell {extraClass}">
    {@render row?.()}
    {#if meta || actions}
      <div class="list-row-edge">
        {#if meta}
          <div class="list-row-meta" class:is-swappable={Boolean(actions)}>
            {@render meta()}
          </div>
        {/if}
        {#if actions}
          <div class="list-row-actions">
            {@render actions()}
          </div>
        {/if}
      </div>
    {/if}
  </div>
</ContextMenuHost>

<style>
  .list-row-shell {
    position: relative;
    display: flex;
    align-items: stretch;
    min-width: 0;
    border-radius: var(--radius-sm);
    transition: background-color var(--dur-1);
  }
  .list-row-shell:hover {
    background: var(--bg-hover);
  }
  .list-row-shell::after {
    content: "";
    position: absolute;
    left: var(--space-12);
    right: var(--space-12);
    bottom: 0;
    border-bottom: 1px solid var(--border-subtle);
    pointer-events: none;
  }
  .list-row-shell:hover::after,
  :global(.pg-list > :last-child) > .list-row-shell::after,
  :global(.pg-list) > .list-row-shell:last-child::after {
    border-bottom-color: transparent;
  }
  .list-row-edge {
    position: relative;
    display: flex;
    flex: none;
    align-items: flex-start;
    justify-content: flex-end;
    padding: var(--space-10) var(--space-12) 0 0;
  }
  .list-row-meta {
    font-size: var(--text-xs);
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
    transition: opacity var(--dur-1);
  }
  .list-row-shell:hover .list-row-meta.is-swappable,
  .list-row-shell:focus-within .list-row-meta.is-swappable {
    opacity: 0;
  }
  .list-row-actions {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: flex-start;
    justify-content: flex-end;
    padding: var(--space-6) var(--space-12) 0 0;
    opacity: 0;
    transition: opacity var(--dur-1);
  }
  .list-row-shell:hover .list-row-actions,
  .list-row-shell:focus-within .list-row-actions {
    opacity: 1;
  }
</style>
