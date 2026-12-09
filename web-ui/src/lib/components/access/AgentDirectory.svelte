<script>
  import {
    PERMISSION_FILTERS,
    TABS,
    directoryGroups,
    tabCounts,
    unknownGrantCount,
  } from "$lib/accessDirectory.js";
  import Icon from "$lib/components/ui/Icon.svelte";
  import HostPersonaList from "$lib/components/access/HostPersonaList.svelte";

  /**
   * Every agent on every live host in one list, with the ones that matter
   * first: Overview holds the agents with permissions and the ones busy
   * today; Active, Idle and Archived hold the long tail behind a count.
   * Search and the two filters narrow every tab at once, and each tab's
   * count follows them, so a search that finds nothing here says where it
   * would find something.
   */
  let {
    entries = [],
    hosts = [],
    now = Date.now(),
    filters = $bindable({
      tab: "overview",
      query: "",
      hostId: "",
      permission: "",
    }),
    canRestore = false,
    restoring = "",
    restoreError = "",
    selectedId = "",
    grantsIncomplete = false,
    onopen = () => {},
    onrestore = () => {},
    onretry = () => {},
  } = $props();

  let criteria = $derived({
    query: filters.query,
    hostId: filters.hostId,
    permission: filters.permission,
  });
  let counts = $derived(tabCounts(entries, criteria, now));
  let groups = $derived(directoryGroups(entries, filters.tab, criteria, now));
  let total = $derived(groups.reduce((sum, g) => sum + g.entries.length, 0));
  let unknown = $derived(unknownGrantCount(entries));
  let filtering = $derived(
    Boolean(filters.query.trim() || filters.hostId || filters.permission),
  );
  let elsewhere = $derived(
    TABS.filter((tab) => tab.key !== filters.tab && counts[tab.key] > 0),
  );
  let hostOptions = $derived(
    hosts
      .filter((host) => !host.revoked_at)
      .map((host) => ({
        id: host.id,
        slug: host.slug,
        count: entries.filter(
          (entry) => entry.hostId === host.id && !entry.archived,
        ).length,
      })),
  );

  // A new search, filter or tab starts each list at its first page again.
  let signature = $derived(
    [filters.tab, filters.query, filters.hostId, filters.permission].join("\n"),
  );

  function set(key, value) {
    filters = { ...filters, [key]: value };
  }

  function clearFilters() {
    filters = { ...filters, query: "", hostId: "", permission: "" };
  }
</script>

<section
  id="agents"
  class="agent-directory scroll-mt-20"
  aria-labelledby="agents-title"
  data-agent-directory
>
  <h2 id="agents-title" class="sr-only">Agents</h2>

  <div class="pg-filterbar" role="search">
    <label class="pg-search directory-search">
      <Icon name="search" class="h-3.5 w-3.5 shrink-0" />
      <span class="sr-only">Search agents</span>
      <input
        value={filters.query}
        oninput={(event) => set("query", event.currentTarget.value)}
        type="search"
        placeholder="Search by agent, host or permission"
        autocomplete="off"
        spellcheck="false"
        data-anx-no-submit-shortcut
        data-directory-search
      />
    </label>
    <select
      value={filters.hostId}
      onchange={(event) => set("hostId", event.currentTarget.value)}
      class="pg-chip directory-select"
      class:is-active={filters.hostId}
      aria-label="Filter by host"
      data-directory-host
    >
      <option value="">All hosts</option>
      {#each hostOptions as option (option.id)}
        <option value={option.id}>{option.slug} ({option.count})</option>
      {/each}
    </select>
    <select
      value={filters.permission}
      onchange={(event) => set("permission", event.currentTarget.value)}
      class="pg-chip directory-select"
      class:is-active={filters.permission}
      aria-label="Filter by permission"
      data-directory-permission
    >
      {#each PERMISSION_FILTERS as option (option.key)}
        <option value={option.key}>{option.label}</option>
      {/each}
    </select>
  </div>

  <div
    class="pg-segmented directory-tabs"
    role="group"
    aria-label="Which agents to show"
  >
    {#each TABS as tab (tab.key)}
      <button
        type="button"
        class="directory-tab"
        aria-pressed={filters.tab === tab.key}
        data-directory-tab={tab.key}
        onclick={() => (filters = { ...filters, tab: tab.key })}
        >{tab.label}<span class="directory-tab__count">{counts[tab.key]}</span
        ></button
      >
    {/each}
  </div>

  {#if unknown || grantsIncomplete}
    <div
      class="mb-3 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md bg-danger-soft px-3 py-2 text-micro text-danger-text"
      role="alert"
      data-grants-load-error
    >
      <span class="min-w-0 flex-1"
        >{unknown
          ? `Couldn’t load permissions for ${unknown === 1 ? "1 agent" : `${unknown} agents`}. Those rows say “Couldn’t load” instead of showing none.`
          : "Couldn’t load every principal, so some permissions may be missing from this list."}</span
      >
      <button
        type="button"
        class="shrink-0 font-medium underline-offset-2 hover:underline"
        onclick={onretry}>Try again</button
      >
    </div>
  {/if}

  <div class="directory-panel" data-directory-list={filters.tab}>
    {#if total}
      <div class="directory-head" aria-hidden="true">
        <span></span><span>Agent</span><span>Host</span><span>State</span><span
          >Last used</span
        ><span>Permissions</span><span></span>
      </div>
      {#key signature}
        {#each groups as group (group.key)}
          <HostPersonaList
            {group}
            fallbackLabel={TABS.find((t) => t.key === filters.tab)?.label}
            {now}
            {canRestore}
            {restoring}
            {selectedId}
            {onopen}
            {onrestore}
          />
        {/each}
      {/key}
    {:else}
      <div class="px-2 py-4 text-meta text-tertiary" data-directory-empty>
        {#if filtering}
          <p>
            No {filters.tab === "overview"
              ? "agent in Overview"
              : `${TABS.find((t) => t.key === filters.tab)?.label.toLowerCase()} agent`}
            matches.
            {#if elsewhere.length}
              {#each elsewhere as tab, index (tab.key)}{index
                  ? ", "
                  : " "}<button
                  type="button"
                  class="font-medium text-accent-text hover:underline"
                  onclick={() => (filters = { ...filters, tab: tab.key })}
                  >{counts[tab.key]} in {tab.label}</button
                >{/each}.
            {/if}
          </p>
          <button
            type="button"
            class="mt-2 text-micro text-secondary underline-offset-2 hover:text-primary hover:underline"
            onclick={clearFilters}>Clear search and filters</button
          >
        {:else if filters.tab === "overview"}
          <p>
            No agent holds a permission, is waiting on you, or was used today.
            {#if counts.active}
              <button
                type="button"
                class="font-medium text-accent-text hover:underline"
                onclick={() => (filters = { ...filters, tab: "active" })}
                >See the {counts.active} used this week</button
              >.
            {/if}
          </p>
        {:else if filters.tab === "archived"}
          <p>No archived agents.</p>
        {:else}
          <p>No {filters.tab} agents.</p>
        {/if}
      </div>
    {/if}
    {#if filters.tab === "archived"}
      <p class="mt-3 px-2 text-micro text-tertiary" data-archived-note>
        Auto-archived agents come back when they are used again. Names a person
        archived stay reserved and cannot act until restored, and restoring
        never brings back their permissions. Revoked agents are permanent.
      </p>
    {/if}
    {#if restoreError}
      <p class="mt-2 px-2 text-micro text-danger-text" role="alert">
        {restoreError}
      </p>
    {/if}
  </div>
</section>

<style>
  .agent-directory {
    container: directory / inline-size;
  }
  .directory-search {
    max-width: none;
    flex: 1 1 18rem;
  }
  .directory-select {
    flex: 0 1 auto;
    max-width: 14rem;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .directory-tabs {
    max-width: 100%;
    margin-bottom: var(--space-12);
    overflow-x: auto;
    scrollbar-width: none;
  }
  .directory-tab {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: var(--space-6);
  }
  .directory-tab__count {
    font-size: var(--text-xs);
    color: var(--text-tertiary);
  }
  .directory-head {
    display: none;
  }
  @media (max-width: 639px) {
    .directory-search {
      flex-basis: 100%;
      height: 2.75rem;
    }
    .directory-select {
      flex: 1 1 0;
      max-width: none;
      height: 2.75rem;
    }
    .directory-tabs > :global(button) {
      height: 2.5rem;
    }
  }
  @container directory (min-width: 46rem) {
    .directory-head {
      display: grid;
      grid-template-columns:
        0.5rem minmax(0, 1fr) minmax(0, 11rem) 6.5rem 5rem minmax(0, 13rem)
        4.5rem;
      column-gap: 0.75rem;
      padding: 0 var(--space-8) var(--space-6);
      border-bottom: 1px solid var(--border-subtle);
      font-size: var(--text-xs);
      color: var(--text-tertiary);
    }
  }
</style>
