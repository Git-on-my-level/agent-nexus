<script>
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * Version history for a document without a discussion thread: a quiet
   * elevated sheet beside the reader (sticky from `lg` up), in flow above
   * the body on compact widths, never floating over the document.
   * @type {{ onclose: () => void, children?: import("svelte").Snippet }}
   */
  let { onclose, children } = $props();
</script>

<aside class="doc-history" aria-label="Version history">
  <div class="doc-history-head">
    <h2>Version history</h2>
    <button
      class="doc-history-close"
      onclick={onclose}
      type="button"
      aria-label="Close history"><Icon name="x" /></button
    >
  </div>
  <div class="doc-history-body">{@render children?.()}</div>
</aside>

<style>
  .doc-history {
    flex: none;
    align-self: flex-start;
    width: 18rem;
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    border: 1px solid var(--border-subtle);
    box-shadow: var(--shadow-sheet);
  }
  .doc-history-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: var(--space-10) var(--space-14);
    border-bottom: 1px solid var(--border-subtle);
  }
  .doc-history-head h2 {
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    color: var(--text-primary);
  }
  .doc-history-close {
    padding: var(--space-2);
    border-radius: var(--radius-xs);
    color: var(--text-tertiary);
  }
  .doc-history-close:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .doc-history-body {
    max-height: calc(100vh - 12rem);
    overflow-y: auto;
  }
  @media (min-width: 1024px) {
    .doc-history {
      position: sticky;
      top: var(--space-16);
    }
  }
  @media (max-width: 1023px) {
    .doc-history {
      order: -1;
      width: 100%;
    }
    .doc-history-body {
      max-height: min(58dvh, 28rem);
    }
  }
</style>
