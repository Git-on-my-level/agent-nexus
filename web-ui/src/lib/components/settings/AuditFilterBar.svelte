<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import {
    EVENT_BACKING_SCOPE_VALUES,
    EVENT_GROUP_ORDER,
  } from "$lib/eventFilters";
  import { HOME_FEED_PRESET } from "$lib/events/eventRows";

  /**
   * One compact filter row for the Audit log: search, two dropdown chips
   * (preset, backing) that apply on change, and a "More filters" popover for
   * the rest (type, project, actor, time range, event groups). The URL stays
   * the filter state; this component only edits `filters` and calls
   * `onApply` / `onClear`.
   * @type {{
   *   filters: Record<string, any>,
   *   dateInputs: { since: string, until: string },
   *   onApply: () => void,
   *   onClear: () => void,
   *   onDateChange: (field: "since" | "until", value: string) => void,
   *   onToggleGroup: (group: string) => void,
   * }}
   */
  let {
    filters = $bindable(),
    dateInputs,
    onApply,
    onClear,
    onDateChange,
    onToggleGroup,
  } = $props();

  const GROUP_LABELS = {
    messages: "Messages",
    topics: "Projects",
    documents: "Documents",
    boards: "Groups",
    cards: "Cards",
    attention: "Attention",
    notifications: "Notifications",
    reviews: "Reviews",
    exceptions: "Exceptions",
  };
  const BACKING_LABELS = {
    all: "All sources",
    standalone: "Standalone",
    backing_only: "Backing only",
  };

  let moreOpen = $state(false);
  /** @type {HTMLElement | null} */
  let root = $state(null);

  // Filters behind the popover, counted on its chip so a narrowed log is
  // visible with the popover closed.
  const moreCount = $derived(
    [
      filters.type,
      filters.topic_id,
      filters.actor_id,
      filters.since,
      filters.until,
    ].filter((value) => String(value ?? "").trim()).length +
      (filters.event_group?.length ?? 0),
  );

  function apply() {
    moreOpen = false;
    onApply();
  }

  function clear() {
    moreOpen = false;
    onClear();
  }

  function onWindowPointer(event) {
    if (moreOpen && root && !root.contains(/** @type {Node} */ (event.target)))
      moreOpen = false;
  }
</script>

<svelte:window
  onpointerdown={onWindowPointer}
  onkeydown={(event) => {
    if (event.key === "Escape" && moreOpen) moreOpen = false;
  }}
/>

<form
  class="pg-filterbar audit-filterbar"
  bind:this={root}
  onsubmit={(event) => {
    event.preventDefault();
    apply();
  }}
>
  <label class="pg-search">
    <Icon name="search" />
    <span class="sr-only">Search</span>
    <input bind:value={filters.q} type="search" placeholder="Search events" />
  </label>
  <label>
    <span class="sr-only">Preset</span>
    <select
      class="pg-chip"
      class:is-active={filters.preset}
      bind:value={filters.preset}
      onchange={apply}
    >
      <option value="">All events</option>
      <option value={HOME_FEED_PRESET}>Watching</option>
    </select>
  </label>
  <label>
    <span class="sr-only">Backing</span>
    <select
      class="pg-chip"
      class:is-active={filters.backing_scope !== "all"}
      bind:value={filters.backing_scope}
      onchange={apply}
    >
      {#each EVENT_BACKING_SCOPE_VALUES as scope (scope)}
        <option value={scope}>{BACKING_LABELS[scope] ?? scope}</option>
      {/each}
    </select>
  </label>
  <div class="audit-more">
    <button
      class="pg-chip"
      class:is-active={moreCount > 0}
      type="button"
      aria-expanded={moreOpen}
      aria-controls="audit-more-filters"
      onclick={() => (moreOpen = !moreOpen)}
    >
      <Icon name="filter" />
      More filters{#if moreCount}<span class="tabular-nums">· {moreCount}</span
        >{/if}
    </button>
    {#if moreOpen}
      <div
        class="pg-popover audit-popover"
        id="audit-more-filters"
        role="dialog"
        aria-label="More filters"
        data-testid="events-filter-panel"
      >
        <div class="audit-fields">
          <label>
            Type
            <input bind:value={filters.type} placeholder="Type" />
          </label>
          <label>
            Project
            <input bind:value={filters.topic_id} placeholder="Project ref" />
          </label>
          <label>
            Actor
            <input bind:value={filters.actor_id} placeholder="Actor ID" />
          </label>
          <label>
            Since
            <input
              value={dateInputs.since}
              type="datetime-local"
              oninput={(event) =>
                onDateChange("since", event.currentTarget.value)}
            />
          </label>
          <label>
            Until
            <input
              value={dateInputs.until}
              type="datetime-local"
              oninput={(event) =>
                onDateChange("until", event.currentTarget.value)}
            />
          </label>
        </div>
        <fieldset class="audit-groups">
          <legend>Event groups</legend>
          {#each EVENT_GROUP_ORDER as group (group)}
            <label>
              <input
                checked={(filters.event_group ?? []).includes(group)}
                type="checkbox"
                onchange={() => onToggleGroup(group)}
              />
              {GROUP_LABELS[group] ?? group}
            </label>
          {/each}
        </fieldset>
        <div class="audit-actions">
          <button class="ui-btn-secondary" type="button" onclick={clear}
            >Clear filters</button
          >
          <button class="ui-btn-primary" type="submit">Apply</button>
        </div>
      </div>
    {/if}
  </div>
</form>

<style>
  /* The popover anchors to the whole bar, so it never runs past a phone's
     edge the way a chip-anchored panel would. */
  .audit-filterbar {
    position: relative;
  }
  .audit-popover {
    top: calc(100% + var(--space-6));
    right: 0;
    width: min(360px, 100%);
    max-width: 100%;
  }
  .audit-fields {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-8);
  }
  .audit-fields label {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    font-size: var(--text-xs);
    color: var(--text-secondary);
    min-width: 0;
  }
  .audit-fields input {
    height: var(--control-md);
    min-width: 0;
    padding: 0 var(--space-8);
    border: 0;
    border-radius: var(--radius-sm);
    background: var(--bg-sunken);
    color: var(--text-primary);
    font-size: var(--text-sm);
  }
  .audit-fields input:focus {
    outline: 2px solid var(--accent);
    outline-offset: 0;
  }
  .audit-groups {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-6) var(--space-12);
    margin: var(--space-12) 0 0;
    padding: 0;
    border: 0;
    font-size: var(--text-sm);
    color: var(--text-primary);
  }
  .audit-groups legend {
    margin-bottom: var(--space-6);
    font-size: var(--text-xs);
    color: var(--text-secondary);
  }
  .audit-groups label {
    display: inline-flex;
    align-items: center;
    gap: var(--space-6);
    cursor: pointer;
  }
  .audit-actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-8);
    margin-top: var(--space-12);
  }
</style>
