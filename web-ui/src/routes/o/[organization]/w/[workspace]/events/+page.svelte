<script>
  import { browser } from "$app/environment";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";

  import EventRow from "$lib/components/EventRow.svelte";
  import AuditFilterBar from "$lib/components/settings/AuditFilterBar.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import SettingsLayout from "$lib/components/page/SettingsLayout.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import { coreClient } from "$lib/coreClient";
  import { initializeAuthSession } from "$lib/authSession";
  import {
    DEFAULT_EVENT_LIST_FILTERS,
    buildEventListApiQuery,
    buildEventListSearchString,
    EVENT_GROUP_ORDER,
    hasEventListFilters,
    parseEventListSearchParams,
  } from "$lib/eventFilters";
  import { normalizeEventRow } from "$lib/events/eventRows";
  import { datetimeLocalToIso, isoToDatetimeLocal } from "$lib/time/format.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";

  let events = $state([]);
  let pageInfo = $state({ has_more: false, next_cursor: "" });
  let loading = $state(true);
  let loadingMore = $state(false);
  let error = $state("");
  let filters = $state({ ...DEFAULT_EVENT_LIST_FILTERS });
  let eventDateInputs = $state({ since: "", until: "" });
  let urlCursor = $state("");

  /** @type {string | null} */
  let prevFilterSig = null;
  /** @type {string | null} */
  let prevUrlCursor = null;

  let organizationSlug = $derived($page.params.organization);
  let workspaceSlug = $derived($page.params.workspace);
  let hasActiveFilters = $derived(hasEventListFilters(filters));

  let workspaceHref = $derived(
    bindWorkspaceHref(organizationSlug, workspaceSlug),
  );

  function rowFor(event) {
    return normalizeEventRow(event, { workspaceHref });
  }

  async function loadEvents({ append = false } = {}) {
    if (append) {
      loadingMore = true;
    } else {
      loading = true;
      events = [];
    }
    error = "";
    try {
      if (browser && workspaceSlug) {
        await initializeAuthSession({
          fetchFn: globalThis.fetch.bind(globalThis),
          workspaceSlug,
          authDriver: "events-page",
        });
      }
      const cursorForQuery = append ? pageInfo.next_cursor : urlCursor;
      const result = await coreClient.listEvents(
        buildEventListApiQuery(filters, {
          cursor: cursorForQuery,
          limit: 50,
        }),
      );
      events = append
        ? [...events, ...(result.events ?? [])]
        : (result.events ?? []);
      pageInfo = result.page_info ?? { has_more: false, next_cursor: "" };
    } catch (err) {
      error =
        err instanceof Error
          ? err.message
          : String(err ?? "Failed to load Events.");
    } finally {
      loading = false;
      loadingMore = false;
    }
  }

  $effect(() => {
    const sp = $page.url.searchParams;
    $page.url.search;

    const parsed = parseEventListSearchParams(sp);
    const cur = sp.get("cursor") ?? "";
    const sig = buildEventListSearchString(parsed);

    filters = { ...DEFAULT_EVENT_LIST_FILTERS, ...parsed };
    eventDateInputs = {
      since: isoToDatetimeLocal(parsed.since),
      until: isoToDatetimeLocal(parsed.until),
    };
    urlCursor = cur;

    const isFirst = prevFilterSig === null;
    const filtersChanged = isFirst || sig !== prevFilterSig;
    const cursorOnly = !filtersChanged && cur !== prevUrlCursor;

    if (filtersChanged) {
      prevFilterSig = sig;
      prevUrlCursor = cur;
      void loadEvents();
      return;
    }
    if (cursorOnly && cur) {
      prevUrlCursor = cur;
      void loadEvents({ append: true });
      return;
    }
    if (cursorOnly && !cur) {
      prevUrlCursor = cur;
      void loadEvents();
    }
  });

  async function applyFilters() {
    const base = workspaceHref("/events");
    const qs = buildEventListSearchString(filters);
    await goto(`${base}${qs ? `?${qs}` : ""}`, {
      noScroll: true,
      keepFocus: true,
    });
  }

  async function clearFilters() {
    filters = { ...DEFAULT_EVENT_LIST_FILTERS };
    eventDateInputs = { since: "", until: "" };
    const base = workspaceHref("/events");
    await goto(base, { noScroll: true, keepFocus: true });
  }

  async function showOlder() {
    const nextCursor = pageInfo?.next_cursor ?? "";
    if (!nextCursor) return;
    const base = workspaceHref("/events");
    const qs = buildEventListSearchString(filters);
    const params = new URLSearchParams(qs);
    params.set("cursor", nextCursor);
    const query = params.toString();
    await goto(`${base}${query ? `?${query}` : ""}`, {
      noScroll: true,
      keepFocus: true,
    });
  }

  /** @param {"since" | "until"} field */
  function updateEventDateFilter(field, value) {
    eventDateInputs = { ...eventDateInputs, [field]: value };
    filters = {
      ...filters,
      [field]: value ? datetimeLocalToIso(value) : "",
    };
  }

  function toggleEventGroup(group) {
    const current = new Set(filters.event_group ?? []);
    if (current.has(group)) {
      current.delete(group);
    } else {
      current.add(group);
    }
    filters.event_group = EVENT_GROUP_ORDER.filter((value) =>
      current.has(value),
    );
  }

  usePageTitle(() => "Audit · Agent Nexus");
</script>

<SettingsLayout>
  <PageHeader title="Audit">
    {#snippet subtitle()}
      <span class="hidden sm:inline">Full workspace event history.</span>
    {/snippet}
  </PageHeader>

  <AuditFilterBar
    bind:filters
    dateInputs={eventDateInputs}
    onApply={() => void applyFilters()}
    onClear={() => void clearFilters()}
    onDateChange={updateEventDateFilter}
    onToggleGroup={toggleEventGroup}
  />

  {#if error}
    <div class="mb-4"><StateError message={error} /></div>
  {/if}

  {#if loading}
    <p class="py-5 text-sm text-tertiary" role="status">Loading events…</p>
  {:else if events.length === 0}
    <EmptyState icon="audit" centered text="No events match these filters.">
      {#snippet action()}
        {#if hasActiveFilters}
          <button
            class="pg-chip"
            type="button"
            onclick={() => void clearFilters()}>Clear filters</button
          >
        {/if}
      {/snippet}
    </EmptyState>
  {:else}
    <div class="audit-list">
      {#each events as event (event.id)}
        <EventRow row={rowFor(event)} />
      {/each}
    </div>
  {/if}

  {#if pageInfo?.has_more}
    <button
      class="pg-chip mt-4"
      onclick={() => void showOlder()}
      disabled={loadingMore}
      type="button"
    >
      Show older
    </button>
  {/if}
</SettingsLayout>

<style>
  .audit-list > :global(a) {
    border-radius: var(--radius-sm);
  }
  .audit-list > :global(a + a) {
    box-shadow: inset 0 1px 0 var(--border-subtle);
  }
</style>
