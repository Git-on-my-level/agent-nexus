<script>
  import Icon from "$lib/components/ui/Icon.svelte";
  import { MAILBOX_META, filtersOn } from "$lib/inboxThreadModel.js";
  import {
    SKELETON_ROWS,
    listViewState,
    showListCount,
  } from "$lib/inboxListView.js";
  import { inboxContext } from "./inboxContext.js";
  import ThreadRow from "./ThreadRow.svelte";
  import InboxZero from "./InboxZero.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import { ambiguousNames } from "$lib/agentIdentity.js";

  /** @type {{ now: number, searchInput?: HTMLInputElement | null }} */
  let { now, searchInput = $bindable(null) } = $props();

  const { store, openMenu, ui } = inboxContext();

  const rows = $derived(store.visibleRows);
  // Repeated agent names, once per workspace on screen rather than per row.
  const ambiguous = $derived(
    new Map(
      [...new Set(rows.map((r) => r.workspaceKey))].map((key) => [
        key,
        ambiguousNames(store.agentsFor(key)),
      ]),
    ),
  );
  const scopeLabel = $derived(
    store.workspaces.length < 2
      ? ""
      : store.scope === "all"
        ? "All workspaces"
        : (store.workspace(store.scope)?.label ?? ""),
  );
  const count = $derived(
    store.mailbox === "done" ? 0 : store.countFor(store.mailbox),
  );
  const view = $derived(
    listViewState({
      loaded: store.loaded,
      loading: store.loading,
      error: store.error,
      rowCount: rows.length,
      hasFilters: store.hasFilters,
    }),
  );
  const countShown = $derived(
    showListCount({ loaded: store.loaded, loading: store.loading, count }),
  );
  const banners = $derived(
    store.workspaces
      .map((ws) => ({ ws, info: store.perWorkspace[ws.key] }))
      .filter(
        ({ ws, info }) =>
          info?.banner && (store.scope === "all" || store.scope === ws.key),
      ),
  );
  const pendingComposes = $derived(
    Object.entries(store.pending)
      .filter(([key]) => key.endsWith("|new"))
      .flatMap(([key, list]) =>
        (list ?? [])
          .filter((p) => p.state === "failed")
          .map((item) => ({ key, item })),
      ),
  );

  let searchTimer;
  function onSearch(event) {
    store.setQuery(event.currentTarget.value);
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void store.refresh({ quiet: true }), 250);
  }

  function clearAll() {
    store.clearFilters();
    if (searchInput) searchInput.value = "";
    void store.refresh();
  }
</script>

<section class="thread-list" data-component="ThreadList" aria-label="Threads">
  <header class="thread-list-head">
    <button
      class="icon-btn mobile-only"
      type="button"
      aria-label="Open sidebar"
      onclick={() => (store.railOpen = true)}
    >
      <Icon name="menu" />
    </button>
    <div class="thread-list-title">
      <h2>{MAILBOX_META[store.mailbox].label}</h2>
      <span class="thread-list-scope">
        {scopeLabel}{#if scopeLabel && countShown}<span class="sep">·</span
          >{/if}{#if countShown}<span class="tnum">{count}</span>{/if}
      </span>
    </div>
    <button
      class="icon-btn"
      class:is-on={filtersOn(store.filters)}
      type="button"
      aria-label="Filter threads"
      aria-haspopup="menu"
      aria-expanded="false"
      onclick={(event) =>
        openMenu("filter", event.currentTarget, { align: "right" })}
    >
      <Icon name="filter" />
    </button>
    <button
      class="icon-btn mobile-only"
      type="button"
      aria-label="New thread"
      onclick={() => (store.modal = "compose")}
    >
      <Icon name="compose" />
    </button>
  </header>

  <label class="search">
    <Icon name="search" />
    <span class="sr-only">Search threads</span>
    <input
      bind:this={searchInput}
      type="search"
      name="q"
      placeholder="Search threads…"
      autocomplete="off"
      spellcheck="false"
      value={store.q}
      oninput={onSearch}
    />
  </label>

  {#if banners.length || pendingComposes.length}
    <div class="ws-banners" role="status">
      {#each banners as { ws, info } (ws.key)}
        <p class="ws-banner">
          <Icon name="moon" />
          <span><b translate="no">{ws.label}</b> {info.banner}</span>
        </p>
      {/each}
      {#each pendingComposes as { key, item } (item.id)}
        <div class="ws-banner">
          <span>
            <b>Unsent thread:</b>
            {item.subject || item.body}
          </span>
          <button
            class="btn btn-sm"
            type="button"
            title={item.expired
              ? "Confirmation window expired; sending again uses a new key and may duplicate."
              : undefined}
            onclick={() =>
              void store.actions.retryPending(key, item.id, {
                asNew: Boolean(item.expired),
              })}>{item.expired ? "Retry as new" : "Retry"}</button
          >
          <button
            class="btn btn-sm btn-ghost"
            type="button"
            onclick={() => void store.actions.discardPending(key, item.id)}
            >Discard</button
          >
        </div>
      {/each}
    </div>
  {/if}

  <!-- A list only while it holds rows: an ARIA list whose only child is a
       skeleton, error or empty note is invalid and reads as "list, 0 items". -->
  <div
    class="thread-list-rows"
    role={view === "rows" ? "list" : undefined}
    aria-label={view === "rows" ? "Thread list" : undefined}
    aria-busy={store.loading}
  >
    {#if view === "skeleton"}
      <span class="sr-only">Loading threads…</span>
      {#each SKELETON_ROWS as shape, i (i)}
        <div
          class="skeleton-row"
          aria-hidden="true"
          style:--sk-subject="{shape.subject}%"
          style:--sk-meta="{shape.meta}%"
        >
          <i></i><i></i>
        </div>
      {/each}
    {:else if view === "error"}
      <div class="thread-list-error">
        <StateError
          title="Threads didn’t load"
          message={store.error}
          onretry={() => void store.refresh()}
          retrying={store.loading}
          retryLabel="Try again"
        />
      </div>
    {:else if view === "rows"}
      {#each rows as row (row.key)}
        <ThreadRow {row} {now} {ambiguous} />
      {/each}
    {:else if view === "no-match"}
      <div class="thread-list-empty">
        No threads match{store.q ? ` “${store.q}”` : " these filters"}.<br />
        <button class="btn btn-sm" type="button" onclick={clearAll}
          >Clear search and filters</button
        >
      </div>
    {:else if store.mailbox === "inbox" && ui.mobile}
      <InboxZero {now} />
    {:else}
      <div class="thread-list-empty">{MAILBOX_META[store.mailbox].empty}</div>
    {/if}
  </div>
</section>
