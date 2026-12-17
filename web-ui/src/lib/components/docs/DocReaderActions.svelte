<script>
  import { dismissOnEscape } from "$lib/actions/dismissOnEscape.js";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import ResourceShareMenu from "$lib/components/ResourceShareMenu.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";

  /**
   * Document header actions: Share, the agent CLI command, Edit (or a note
   * that the content type is CLI-only), and one "More actions" menu for
   * Settings, Version history, Archive and Move to trash, so Edit is the
   * only competing primary.
   * @type {{
   *   document: any,
   *   shareId: string,
   *   cliHandle?: string,
   *   editable: boolean,
   *   contentType?: string,
   *   busy?: boolean,
   *   settingsHref: string,
   *   onEdit: () => void,
   *   onHistory: () => void,
   *   onArchive: () => void,
   *   onTrash: () => void,
   *   onExportPdf?: () => void,
   *   onExportHtml?: (() => void) | null,
   *   exporting?: boolean,
   * }}
   */
  let {
    document,
    shareId,
    cliHandle = "",
    editable,
    contentType = "text",
    busy = false,
    settingsHref,
    onEdit,
    onHistory,
    onArchive,
    onTrash,
    onExportPdf,
    onExportHtml = null,
    exporting = false,
  } = $props();

  let open = $state(false);
  let rootEl = $state(/** @type {HTMLElement | null} */ (null));

  $effect(() => {
    if (!open) return;
    function onPointerDown(e) {
      if (rootEl && e.target instanceof Node && !rootEl.contains(e.target)) {
        open = false;
      }
    }
    window.document.addEventListener("pointerdown", onPointerDown, true);
    return () =>
      window.document.removeEventListener("pointerdown", onPointerDown, true);
  });

  function run(action) {
    open = false;
    action();
  }
</script>

{#if !document.trashed_at}
  <ResourceShareMenu resourceId={shareId} resourceLabel="document ref" />
  {#if cliHandle}
    <!-- Agent affordance; below `sm` the action row is already full. -->
    <span class="hidden sm:contents">
      <CopyButton
        value={`anx docs get ${cliHandle}`}
        label="Copy CLI command"
        size="sm"
        title="Command for agents to fetch this doc via the anx CLI"
      />
    </span>
  {/if}
  {#if editable}
    <button class="ui-btn-primary" onclick={onEdit} type="button">
      <Icon name="compose" />
      Edit
    </button>
  {:else}
    <span
      class="doc-cli-only"
      title="Content type '{contentType}' can only be updated via the CLI or API"
    >
      {contentType} — edit via CLI
    </span>
  {/if}
  <div
    bind:this={rootEl}
    class="relative"
    use:dismissOnEscape={{ enabled: open, onDismiss: () => (open = false) }}
  >
    <button
      type="button"
      class="ui-icon-btn"
      aria-label="More actions"
      aria-haspopup="menu"
      aria-expanded={open}
      disabled={busy}
      onclick={() => (open = !open)}
    >
      <Icon name="more" />
    </button>
    {#if open}
      <div class="doc-menu" role="menu">
        {#if onExportPdf}
          <button
            type="button"
            role="menuitem"
            class="doc-menu-item"
            disabled={exporting}
            onclick={() => run(onExportPdf)}
          >
            Export PDF
          </button>
        {/if}
        {#if onExportHtml}
          <button
            type="button"
            role="menuitem"
            class="doc-menu-item"
            disabled={exporting}
            onclick={() => run(onExportHtml)}
          >
            Export HTML
          </button>
        {/if}
        {#if onExportPdf || onExportHtml}
          <div class="doc-menu-sep"></div>
        {/if}
        <a
          role="menuitem"
          class="doc-menu-item"
          href={settingsHref}
          onclick={() => (open = false)}
        >
          Settings
        </a>
        {#if !document.thread_id}
          <button
            type="button"
            role="menuitem"
            class="doc-menu-item"
            onclick={() => run(onHistory)}
          >
            Version history
          </button>
        {/if}
        {#if !document.archived_at}
          <button
            type="button"
            role="menuitem"
            class="doc-menu-item"
            disabled={busy}
            onclick={() => run(onArchive)}
          >
            Archive
          </button>
        {/if}
        <div class="doc-menu-sep"></div>
        <button
          type="button"
          role="menuitem"
          class="doc-menu-item is-danger"
          disabled={busy}
          onclick={() => run(onTrash)}
        >
          Move to trash
        </button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .doc-cli-only {
    display: inline-flex;
    align-items: center;
    max-width: 12rem;
    height: 22px;
    padding: 0 var(--space-6);
    border-radius: var(--radius-xs);
    background: var(--bg-sunken);
    color: var(--text-tertiary);
    font-size: var(--text-xs);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .doc-menu {
    position: absolute;
    right: 0;
    top: calc(100% + var(--space-4));
    z-index: var(--z-popover);
    min-width: 11rem;
    padding: var(--space-4);
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    border: 1px solid var(--border-subtle);
    box-shadow: var(--shadow-overlay);
  }
  .doc-menu-item {
    display: block;
    width: 100%;
    padding: var(--space-6) var(--space-10);
    border-radius: var(--radius-sm);
    text-align: left;
    font-size: var(--text-sm);
    color: var(--text-primary);
  }
  .doc-menu-item:hover {
    background: var(--bg-hover);
  }
  .doc-menu-item:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  .doc-menu-item.is-danger {
    color: var(--status-danger);
  }
  .doc-menu-sep {
    height: 1px;
    margin: var(--space-4) var(--space-6);
    background: var(--border-subtle);
  }
</style>
