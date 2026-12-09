<script>
  import { tooltip } from "$lib/actions/tooltip.js";
  import { STATUS_LABELS } from "$lib/accessDirectory.js";
  import { formatAbsoluteDateTime } from "$lib/time/format.js";
  import { formatAgo } from "$lib/time/format.js";
  import GrantChips from "$lib/components/access/GrantChips.svelte";

  /**
   * One agent in the directory: name, host, state, last use and what it may
   * do, with one way in (Edit) that opens the panel for exactly this agent.
   * The raw handle is the name's tooltip; the panel copies it.
   */
  let {
    entry,
    now = Date.now(),
    canRestore = false,
    restoring = false,
    selected = false,
    onopen = () => {},
    onrestore = () => {},
  } = $props();

  let status = $derived(entry.status);
  let used = $derived(
    Number.isFinite(entry.lastUsed)
      ? formatAgo(entry.lastUsed, now) || "just now"
      : "Never",
  );
  let usedExact = $derived(
    Number.isFinite(entry.lastUsed)
      ? `Last used ${formatAbsoluteDateTime(new Date(entry.lastUsed).toISOString())}`
      : "Never used",
  );
  let target = $derived(
    entry.hostSlug ? `${entry.name} on ${entry.hostSlug}` : entry.name,
  );
  // On a phone an empty permissions line is a row of dashes; the column
  // header that makes "—" readable only exists on wider screens.
  let noGrants = $derived(
    Array.isArray(entry.grants) && !entry.grants.length && !entry.request,
  );
  let editable = $derived(status !== "revoked");
</script>

<li
  class="agent-row"
  class:agent-row--muted={entry.archived}
  class:agent-row--selected={selected}
  aria-current={selected ? "true" : undefined}
  data-directory-agent={entry.handle}
  data-agent-state={status}
>
  <span class="agent-row__dot agent-dot--{status}" aria-hidden="true"></span>
  <div class="agent-row__name">
    <span
      class="min-w-0 truncate text-meta font-medium text-primary"
      use:tooltip={entry.handle ? `@${entry.handle}` : ""}>{entry.name}</span
    >
    {#if entry.adapter}
      <span
        class="pg-tag"
        use:tooltip={"Adapter name: every session of this tool on the machine shares it."}
        ><span class="pg-tag-text">adapter</span></span
      >
    {/if}
  </div>
  <div class="agent-row__meta">
    <span class="agent-row__host min-w-0"
      ><span class="pg-tag" title={entry.hostSlug || "No host"}
        ><span class="sr-only">Host </span><span
          class="pg-tag-text"
          translate="no">{entry.hostSlug || "No host"}</span
        ></span
      ></span
    >
    <span
      class="agent-row__state text-micro {status === 'waiting'
        ? 'text-warn-text'
        : status === 'working'
          ? 'text-accent-text'
          : status === 'revoked' || status === 'excluded'
            ? 'text-danger-text'
            : 'text-secondary'}"
      ><span class="sr-only">State </span>{STATUS_LABELS[status] ??
        status}</span
    >
    <span
      class="agent-row__used text-micro tabular-nums text-tertiary"
      use:tooltip={usedExact}
      ><span class="sr-only">Last used </span>{used}</span
    >
  </div>
  <div class="agent-row__grants" class:agent-row__grants--none={noGrants}>
    <span class="sr-only">Permissions: </span>
    <GrantChips grants={entry.grants} request={entry.request} />
  </div>
  <div class="agent-row__actions">
    {#if canRestore && status === "archived"}
      <button
        class="agent-row__button text-accent-text"
        type="button"
        disabled={restoring}
        aria-label={`Restore ${entry.name} on ${entry.hostSlug}`}
        data-persona-restore={entry.name}
        onclick={() => onrestore(entry)}
        >{restoring ? "Restoring…" : "Restore"}</button
      >
    {/if}
    {#if editable && (!entry.archived || entry.grants?.length)}
      <button
        class="agent-row__button text-primary"
        type="button"
        aria-label={`Edit access for ${target}`}
        aria-haspopup="dialog"
        data-grant-open={entry.handle}
        onclick={(event) => onopen(entry, event.currentTarget)}>Edit</button
      >
    {/if}
  </div>
</li>

<style>
  .agent-row {
    display: grid;
    grid-template-columns: 0.5rem minmax(0, 1fr) auto;
    grid-template-areas:
      "dot name actions"
      ". meta actions"
      ". grants actions";
    column-gap: 0.75rem;
    row-gap: 0.25rem;
    align-items: center;
    padding: var(--space-8);
    border-top: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  .agent-row:first-child {
    border-top: 0;
  }
  .agent-row:hover {
    background: var(--bg-hover);
  }
  /* The agent whose panel is open stays marked behind the sheet. */
  .agent-row--selected,
  .agent-row--selected:hover {
    background: var(--bg-selected);
    box-shadow: inset 2px 0 0 var(--accent);
  }
  .agent-row--muted .agent-row__name {
    opacity: 0.75;
  }
  .agent-row__dot {
    grid-area: dot;
    width: var(--dot);
    height: var(--dot);
    border-radius: 9999px;
    box-shadow: inset 0 0 0 1.5px var(--text-tertiary);
  }
  .agent-dot--working {
    background: var(--accent);
    box-shadow: none;
  }
  .agent-dot--waiting {
    background: var(--status-warn-solid);
    box-shadow: none;
  }
  .agent-dot--active {
    background: var(--text-secondary);
    box-shadow: none;
  }
  .agent-dot--excluded,
  .agent-dot--revoked {
    box-shadow: inset 0 0 0 1.5px var(--danger-text);
  }
  .agent-row__name {
    grid-area: name;
    display: flex;
    min-width: 0;
    overflow: hidden;
    align-items: center;
    gap: 0.5rem;
  }
  .agent-row__meta {
    grid-area: meta;
    display: flex;
    min-width: 0;
    flex-wrap: wrap;
    align-items: center;
    column-gap: 0.375rem;
  }
  .agent-row__meta > * + *::before {
    content: "·";
    margin-right: 0.375rem;
    color: var(--text-tertiary);
  }
  .agent-row__host {
    display: inline-flex;
    min-width: 0;
    max-width: 100%;
    overflow: hidden;
  }
  .agent-row__grants {
    grid-area: grants;
    min-width: 0;
  }
  .agent-row__grants--none {
    display: none;
  }
  .agent-row__actions {
    grid-area: actions;
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.25rem;
  }
  .agent-row__button {
    min-height: 2.75rem;
    min-width: 2.75rem;
    padding: 0 var(--space-10);
    border-radius: var(--radius-sm);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    background: transparent;
    transition: background-color var(--motion-fast);
  }
  .agent-row__button:hover {
    background: var(--bg-sunken);
  }
  .agent-row__button:disabled {
    opacity: 0.6;
  }

  /* Laptop: one line per agent, in the columns the header names. */
  @container directory (min-width: 46rem) {
    .agent-row {
      grid-template-columns:
        0.5rem minmax(0, 1fr) minmax(0, 11rem) 6.5rem 5rem minmax(0, 13rem)
        4.5rem;
      grid-template-areas: "dot name host state used grants actions";
      padding-block: var(--space-6);
    }
    .agent-row__meta {
      display: contents;
    }
    .agent-row__meta > * + *::before {
      content: none;
    }
    .agent-row__host {
      grid-area: host;
    }
    .agent-row__state {
      grid-area: state;
    }
    .agent-row__used {
      grid-area: used;
    }
    .agent-row__grants--none {
      display: block;
    }
    .agent-row__button {
      min-height: 1.75rem;
      padding: 0 0.625rem;
    }
  }
</style>
