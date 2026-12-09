<script>
  import { STATUS_LABELS } from "$lib/accessDirectory.js";
  import { focusTrap } from "$lib/actions/focusTrap.js";
  import { dismissOnEscape } from "$lib/actions/dismissOnEscape.js";
  import { agentPath } from "$lib/agentPresence.js";
  import { formatAgo } from "$lib/time/format.js";
  import CopyButton from "$lib/components/CopyButton.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import AgentLifecycle from "$lib/components/access/AgentLifecycle.svelte";
  import AgentPermissions from "$lib/components/access/AgentPermissions.svelte";

  /**
   * The panel for exactly one agent: who it is, where it runs, who else can
   * claim its name, what it may do, and archive or restore.
   *
   * It names its one target in the title, under it, in the change list and
   * on the save button, because the failure it exists to prevent is giving
   * a permission to the agent in the next row. It is a side sheet on a
   * laptop and full screen on a phone; focus stays inside while it is open,
   * Escape closes it, and closing keeps an unsaved selection on the device.
   */
  let {
    entry,
    neighbours = { names: [], more: 0, total: 0 },
    canEdit = false,
    canArchive = false,
    workspaceHref = (path) => path,
    now = Date.now(),
    onclose = () => {},
    onsaved = async () => {},
    onarchive = async () => {},
    onrestore = async () => {},
  } = $props();

  let saving = $state(false);
  let headingEl = $state(null);

  let name = $derived(entry.name);
  let host = $derived(entry.hostSlug);
  let used = $derived(
    Number.isFinite(entry.lastUsed)
      ? `used ${formatAgo(entry.lastUsed, now) || "just now"}`
      : "never used",
  );

  function close() {
    if (!saving) onclose();
  }
</script>

<div class="access-panel-backdrop" aria-hidden="true" onclick={close}></div>
<div
  class="access-panel"
  role="dialog"
  aria-modal="true"
  aria-labelledby="access-panel-title"
  aria-describedby="access-panel-target"
  data-access-panel={entry.handle}
  use:focusTrap={{ initialFocus: () => headingEl }}
  use:dismissOnEscape={{ onDismiss: close, enabled: !saving }}
>
  <header class="access-panel__header">
    <div class="min-w-0 flex-1">
      <p class="text-micro font-medium text-fg-muted">Access for</p>
      <h2
        id="access-panel-title"
        class="truncate text-subtitle text-fg focus:outline-none"
        tabindex="-1"
        bind:this={headingEl}
      >
        {name}
      </h2>
      <p id="access-panel-target" class="text-meta text-fg-muted">
        {#if host}
          on <span class="font-medium text-fg">{host}</span>
          <span aria-hidden="true">·</span>
        {:else}
          No host
          <span aria-hidden="true">·</span>
        {/if}
        {STATUS_LABELS[entry.status] ?? entry.status}
        <span aria-hidden="true">·</span>
        {used}
      </p>
      <p class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-micro">
        {#if entry.handle}
          <span class="inline-flex min-w-0 items-center gap-1 text-fg-muted">
            <span class="truncate font-mono">@{entry.handle}</span>
            <CopyButton value={entry.handle} label="Copy handle" iconOnly />
          </span>
        {/if}
        <a
          class="inline-flex items-center gap-1 text-accent-text hover:text-accent-hover"
          href={workspaceHref(agentPath(entry.agent))}
          >Agent page <Icon name="external" class="h-3 w-3" /></a
        >
      </p>
    </div>
    <button
      type="button"
      class="access-panel__close"
      aria-label="Close"
      disabled={saving}
      onclick={close}><Icon name="close" class="h-4 w-4" /></button
    >
  </header>

  <AgentPermissions {entry} {canEdit} bind:saving {onsaved} onclose={close}>
    {#snippet before()}
      <div class="panel-notice" data-shared-key-notice>
        <Icon name="info" class="mt-px h-4 w-4 shrink-0 text-fg-muted" />
        <p>
          Any process on <strong>{host}</strong> that can read its host key can
          claim the name <strong>{name}</strong> and use these permissions.
          {#if neighbours.total}
            {neighbours.total === 1
              ? "1 other agent runs there"
              : `${neighbours.total} other agents run there`}{neighbours.names
              .length
              ? `, including ${neighbours.names.join(", ")}${neighbours.more ? ` and ${neighbours.more} more` : ""}`
              : ""}.
          {/if}
        </p>
      </div>
      {#if entry.adapter}
        <div class="panel-notice" data-adapter-notice>
          <Icon name="info" class="mt-px h-4 w-4 shrink-0 text-fg-muted" />
          <p>
            <strong>{name}</strong> is an adapter name: every {name} session on
            {host} uses it. Adapters can’t be given Manage agent access.
            {#if (entry.grants ?? []).includes("access.admin")}
              It holds it from before that rule; you can remove it here.
            {/if}
          </p>
        </div>
      {/if}
    {/snippet}
    <AgentLifecycle
      {entry}
      {canArchive}
      disabled={saving}
      {onarchive}
      {onrestore}
    />
  </AgentPermissions>
</div>

<style>
  .access-panel-backdrop {
    position: fixed;
    inset: 0;
    z-index: 59;
    background: rgba(5, 7, 10, 0.55);
    animation: panel-fade var(--motion-base) both;
  }
  .access-panel {
    position: fixed;
    z-index: 60;
    top: 0;
    right: 0;
    bottom: 0;
    display: flex;
    width: min(32rem, 100vw);
    flex-direction: column;
    border-left: 1px solid var(--line);
    background: var(--panel);
    box-shadow: var(--shadow-modal);
    animation: panel-in var(--motion-modal) both;
  }
  .access-panel__header {
    display: flex;
    gap: 0.75rem;
    align-items: flex-start;
    padding: 1.25rem 1.25rem 1rem;
    border-bottom: 1px solid var(--line);
  }
  .access-panel__close {
    display: inline-flex;
    width: 2.75rem;
    height: 2.75rem;
    flex: none;
    align-items: center;
    justify-content: center;
    margin: -0.5rem -0.5rem 0 0;
    border-radius: var(--radius);
    color: var(--fg-muted);
  }
  .access-panel__close:hover {
    color: var(--fg);
    background: var(--panel-hover);
  }
  .panel-notice {
    display: flex;
    gap: 0.5rem;
    padding: 0.625rem 0.75rem;
    border-radius: var(--radius-md);
    background: var(--bg-soft);
    font-size: 11px;
    line-height: 16px;
    color: var(--fg-muted);
  }
  .panel-notice strong {
    font-weight: 600;
    color: var(--fg);
    overflow-wrap: anywhere;
  }
  @media (max-width: 639px) {
    .access-panel {
      border-left: 0;
    }
    .access-panel :global(button) {
      min-height: 2.75rem;
    }
  }
  @keyframes panel-in {
    from {
      transform: translateX(1.5rem);
      opacity: 0;
    }
  }
  @keyframes panel-fade {
    from {
      opacity: 0;
    }
  }
</style>
