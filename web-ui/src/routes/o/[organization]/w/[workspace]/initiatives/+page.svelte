<script>
  import { onMount, untrack } from "svelte";
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";
  import { coreClient } from "$lib/coreClient";
  import { initializeAuthSession, isAuthSessionWarm } from "$lib/authSession";
  import { restartSession } from "$lib/workspaceBootstrap";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import WorkspacePageShell from "$lib/components/layout/WorkspacePageShell.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import Icon from "$lib/components/ui/Icon.svelte";
  import KeyboardShortcutsDialog from "$lib/components/KeyboardShortcutsDialog.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import WorkViews from "$lib/components/work/WorkViews.svelte";
  import InitiativeFilterPanel from "$lib/components/initiative/InitiativeFilterPanel.svelte";
  import InitiativeListSkeleton from "$lib/components/initiative/InitiativeListSkeleton.svelte";
  import InitiativeMoves from "$lib/components/initiative/InitiativeMoves.svelte";
  import InitiativeViewToggle from "$lib/components/initiative/InitiativeViewToggle.svelte";
  import SwimlaneBoard from "$lib/components/work/SwimlaneBoard.svelte";
  import DailyDigestSection from "$lib/components/initiative/DailyDigestSection.svelte";
  import {
    liveWorkspaceEvents,
    TASK_LIST_EVENT_TYPES,
  } from "$lib/liveWorkspaceEvents.js";
  import {
    CLOSED_PHASES,
    dedupeWorkBySource,
    errorMessage,
    isNexusOwned,
    isSessionExpired,
    workFreshness,
    workKey,
  } from "$lib/work/presentation.js";
  import {
    actorDirectoryIncomplete,
    actorRegistry,
    principalDirectoryIncomplete,
    principalRegistry,
  } from "$lib/actorSession";
  import { startAgentRoster } from "$lib/agentRoster.js";
  import { humanActorIdSet, isHumanNextActor } from "$lib/humanActors.js";
  import {
    humanLiveRefreshDelay,
    WORK_PAGE_LIMIT,
    WORK_ROW_CAP,
  } from "$lib/workPaging.js";
  import { formatShortcut } from "$lib/keyboardHints.js";
  import { openCommandPalette } from "$lib/stores/commandPalette.js";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import { readerScopeKey } from "$lib/readerScope.js";
  import { createInflightSlot, patchSearchParams } from "$lib/urlState.js";
  import {
    readWorkspaceView,
    writeWorkspaceView,
    onWorkspaceViewsDenied,
  } from "$lib/workspaceViewCache.js";
  import { reliableRead } from "$lib/reliableRead.js";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  let listController;
  let pendingLiveRead = null;
  let listCacheKey = $state("");
  let reconnecting = $state(false);
  let records = $state([]),
    loading = $state(true),
    error = $state(""),
    nextCursor = $state(""),
    loaded = $state(false),
    now = $state(Date.now());
  let boards = $state([]);
  // Board titles are fetched once for layout labels.
  let boardsRequested = false;
  let shortcutsOpen = $state(false);
  let sessionExpired = $state(false);
  let evidenceFor = $state(null);
  let moves = $state();
  function signInAgain() {
    restartSession({
      organizationSlug: $page.params.organization,
      workspaceSlug: $page.params.workspace,
      hostedMode: $page.data?.shellCapabilities?.mode === "hosted",
      workspaceId: $page.data?.workspace?.workspaceId,
      currentAppPath: "/initiatives",
      search: $page.url.search,
    });
  }
  let requestId = 0;
  const LIST_KEYS = [
    ...["q", "source", "project_ref", "owner", "phase", "freshness"],
    ...["human", "initiatives", "closed"],
  ];
  let workspaceHref = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  // Lanes (the swimlane board, read from the brief) is where the page
  // lands. A filtered link with no view (Overview's "blocked", `human=1`)
  // lands on the Table it narrows: the lanes take no filters.
  let view = $derived.by(() => {
    const params = $page.url.searchParams;
    const asked = params.get("view") || "";
    if (["lanes", "board", "table"].includes(asked)) return asked;
    return [...params.keys()].some((key) => LIST_KEYS.includes(key))
      ? "table"
      : "lanes";
  });
  // The lanes read nothing here: no work list, no live re-read.
  let lanes = $derived(view === "lanes");
  let filters = $derived(
    Object.fromEntries(
      ["q", "source", "project_ref", "owner", "phase", "freshness"].map(
        (key) => [key, $page.url.searchParams.get(key) || ""],
      ),
    ),
  );
  let filterKey = $derived(JSON.stringify(filters));
  // `human=1` is not a core filter. Overview links here for tasks whose
  // next actor is a person; this page reads enough rows to apply it locally.
  let humanOnly = $derived($page.url.searchParams.get("human") === "1");
  // Neither is a core filter: both narrow the rows this page read.
  let initiativesOnly = $derived(
    $page.url.searchParams.get("initiatives") === "1",
  );
  let humanIds = $derived(humanActorIdSet($actorRegistry, $principalRegistry));
  let peopleIncomplete = $derived(
    $actorDirectoryIncomplete || $principalDirectoryIncomplete,
  );
  // One row per source item: a GitHub issue read through two connections is
  // one task to the operator. The folded rows stay reachable from the kept
  // task page.
  /** Initiative identity comes from core, independent of board loading. */
  const initiativesPending = false;
  let visible = $derived.by(() => {
    if (initiativesPending) return [];
    let rows = dedupeWorkBySource(records).records;
    if (humanOnly)
      rows = rows.filter((work) => isHumanNextActor(work, humanIds));
    if (initiativesOnly) {
      rows = rows.filter((work) => work.is_initiative === true);
    }
    return rows;
  });
  // Done and Cancelled fold under a toggle unless the operator asked for them.
  let showClosed = $derived(
    $page.url.searchParams.get("closed") === "1" ||
      CLOSED_PHASES.has(filters.phase),
  );
  let activeFilters = $derived(
    humanOnly || initiativesOnly || Object.values(filters).some(Boolean),
  );
  /*
   * "N blocked" counts the stored phase, matching the Blocked column label.
   * The link opens `?phase=blocked`, which core filters by that same phase,
   * so the count describes exactly the rows the filter will return.
   */
  let blockedCount = $derived(
    visible.filter((work) => work.phase === "blocked").length,
  );
  // Three separate facts, three separate filters. They used to be blended into
  // one "without fresh evidence" number, which merged "we have never looked"
  // with "the source is down" — two problems with different fixes.
  let neverCheckedCount = $derived(
    visible.filter(
      (work) =>
        !isNexusOwned(work) && workFreshness(work, now).key === "unknown",
    ).length,
  );
  // A failed read whose last good read is still within its window has not
  // cost the reader anything yet; it is not "failing" from the table's view.
  let unreachableCount = $derived(
    visible.filter((work) => {
      const read = workFreshness(work, now);
      return read.key === "error" && !read.kept;
    }).length,
  );
  let boardTitles = $derived(
    Object.fromEntries(
      boards
        .map((entry) => entry?.board ?? entry)
        .filter((board) => board && (board.ref || board.handle || board.id))
        .map((board) => [
          board.ref || board.handle || board.id,
          board.title || board.name || board.handle || board.id,
        ]),
    ),
  );
  let filterCount = $derived(
    ["source", "phase", "freshness", "project_ref", "owner"].filter(
      (key) => filters[key],
    ).length +
      (humanOnly ? 1 : 0) +
      (initiativesOnly ? 1 : 0),
  );
  let search = $state("");
  $effect(() => {
    search = filters.q;
  });
  $effect(() => {
    const key = filterKey;
    // Re-read when a local filter is toggled; neither is part of `filters`,
    // and both need more than the first page to narrow honestly.
    const local = humanOnly || initiativesOnly;
    if (loaded && !lanes)
      void untrack(() => load(false, JSON.parse(key), { scanAll: local }));
  });

  /*
   * Each live control navigates on its own. Leaving a text field to click a
   * select fires two `goto`s before `$page` updates; the second must patch
   * the in-flight query, not the still-stale URL snapshot.
   */
  const inflightSearch = createInflightSlot();
  $effect(() => {
    void $page.url.search;
    inflightSearch.clear();
  });
  function filterParams(changes) {
    return patchSearchParams(
      inflightSearch.get($page.url.searchParams),
      changes,
    );
  }
  function queryHref(changes) {
    return `${workspaceHref("/initiatives")}?${filterParams(changes)}`;
  }
  function navigateFilters(changes) {
    const params = filterParams(changes);
    inflightSearch.set(params);
    void goto(`${workspaceHref("/initiatives")}?${params}`, {
      keepFocus: true,
      noScroll: true,
    });
  }
  function setFilter(key, value) {
    navigateFilters({ [key]: value });
  }
  const PAGE_SIZE = 50;
  /*
   * Core computes `work_summary` only when asked. Without this every row
   * would fall back to reading plan health out of the separate legacy
   * fields, which is exactly the disagreement with the Overview that one
   * shared summary exists to end. The enrichment is bounded per page by
   * core, not by workspace size.
   */
  const SUMMARY_READ = { summary: 1 };
  async function load(
    append = false,
    query = filters,
    { live = false, scanAll = false } = {},
  ) {
    if (live && loading) {
      pendingLiveRead = { query, scanAll };
      return;
    }
    if (!live) pendingLiveRead = null;
    const scope = readerScopeKey();
    const key = `${scope}:tasks:${JSON.stringify(query)}:${scanAll}`;
    if (!append && listCacheKey !== key) {
      const cached = readWorkspaceView(key);
      records = cached?.records || [];
      nextCursor = cached?.nextCursor || "";
      listCacheKey = key;
    }
    listController?.abort();
    listController = new AbortController();
    const signal = listController.signal;
    const read = (params) =>
      reliableRead(() => coreClient.listWork({ ...params, summary: 1 }), {
        signal,
        cacheScope: scope,
        onRetry: () => {
          reconnecting = true;
        },
      });
    const id = ++requestId;
    loading = true;
    if (!live) error = "";
    // Board labels can load alongside the rows.
    if (!boardsRequested) void loadBoards();
    try {
      if (scanAll && !append) {
        const rows = [];
        let cursor = "";
        while (rows.length < WORK_ROW_CAP) {
          const result = await read({
            ...query,
            ...SUMMARY_READ,
            limit: Math.min(WORK_PAGE_LIMIT, WORK_ROW_CAP - rows.length),
            cursor: cursor || undefined,
          });
          if (id !== requestId || scope !== readerScopeKey()) return;
          if (!Array.isArray(result.work))
            throw new Error(
              "The workspace returned an invalid work list. Reload to try again.",
            );
          rows.push(...result.work);
          cursor = result.next_cursor || "";
          if (!cursor) break;
        }
        if (id !== requestId || scope !== readerScopeKey()) return;
        const capped = rows.slice(0, WORK_ROW_CAP);
        records = [
          ...new Map(capped.map((work) => [workKey(work), work])).values(),
        ];
        nextCursor = cursor && rows.length >= WORK_ROW_CAP ? cursor : "";
        error = "";
        reconnecting = false;
        writeWorkspaceView(key, { records, nextCursor });
        return;
      }
      const result = await read({
        ...query,
        ...SUMMARY_READ,
        // A live re-read keeps as many rows as the operator already paged in.
        limit: live
          ? Math.min(200, Math.max(PAGE_SIZE, records.length))
          : PAGE_SIZE,
        cursor: append ? nextCursor : undefined,
      });
      if (id !== requestId || scope !== readerScopeKey()) return;
      if (!Array.isArray(result.work))
        throw new Error(
          "The workspace returned an invalid work list. Reload to try again.",
        );
      const rows = append ? [...records, ...result.work] : result.work;
      records = [
        ...new Map(rows.map((work) => [workKey(work), work])).values(),
      ];
      nextCursor = result.next_cursor || "";
      error = "";
      reconnecting = false;
      writeWorkspaceView(key, { records, nextCursor });
    } catch (err) {
      if (id === requestId && scope === readerScopeKey() && !signal.aborted) {
        // Re-arm the side reads so a retry reads them again too.
        boardsRequested = false;
        reconnecting = false;
        error = errorMessage(err);
        sessionExpired = isSessionExpired(err);
      }
    } finally {
      if (id === requestId) {
        loading = false;
        if (pendingLiveRead && !signal.aborted) {
          const pending = pendingLiveRead;
          pendingLiveRead = null;
          void load(false, pending.query, {
            live: true,
            scanAll: pending.scanAll,
          });
        }
      }
    }
  }
  let boardsRead = 0;
  async function loadBoards() {
    const ticket = ++boardsRead;
    const scope = $localWorkScope;
    boardsRequested = true;
    try {
      const result = await coreClient.listBoards({ limit: 200 });
      if (ticket === boardsRead && scope === $localWorkScope)
        boards = Array.isArray(result?.boards) ? result.boards : [];
    } catch {
      // Fail soft: the Board column falls back to the board_ref slug.
    }
  }
  function isTextEntryTarget(target) {
    return (
      target instanceof HTMLElement &&
      (target.isContentEditable ||
        ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName))
    );
  }
  function taskFocusTargets() {
    if (lanes)
      return [
        ...document.querySelectorAll("[data-swimlane-board] a[data-work-ref]"),
      ];
    return view === "board"
      ? [...document.querySelectorAll('[data-work-ref][tabindex="0"]')]
      : [...document.querySelectorAll("[data-work-row] a[href]")];
  }
  function moveTaskFocus(delta) {
    const targets = taskFocusTargets();
    if (!targets.length) return;
    const active = document.activeElement;
    const currentIndex = targets.findIndex(
      (target) => target === active || target.contains(active),
    );
    const nextIndex =
      currentIndex < 0
        ? 0
        : Math.min(targets.length - 1, Math.max(0, currentIndex + delta));
    targets[nextIndex].focus();
  }
  function setViewFromKeyboard(next) {
    if (view === next) return;
    void goto(queryHref({ view: next }), { keepFocus: true, noScroll: true });
  }
  function handleShortcutKeydown(event) {
    if (event.key === "Escape") {
      if (shortcutsOpen) {
        event.preventDefault();
        shortcutsOpen = false;
      }
      return;
    }
    if (
      event.defaultPrevented ||
      event.metaKey ||
      event.ctrlKey ||
      event.altKey ||
      isTextEntryTarget(event.target) ||
      (!shortcutsOpen && document.querySelector('[aria-modal="true"]'))
    )
      return;
    if (shortcutsOpen) {
      if (event.key === "?") {
        event.preventDefault();
        shortcutsOpen = false;
      }
      return;
    }
    if (event.key === "?") {
      event.preventDefault();
      shortcutsOpen = true;
    } else if (event.key === "j") {
      event.preventDefault();
      moveTaskFocus(1);
    } else if (event.key === "k") {
      event.preventDefault();
      moveTaskFocus(-1);
    } else if (event.key === "b") {
      setViewFromKeyboard("board");
    } else if (event.key === "t") {
      setViewFromKeyboard("table");
    } else if (event.key === "l") {
      setViewFromKeyboard("lanes");
    }
  }
  onMount(() => {
    const scope = readerScopeKey();
    const stopDenied = onWorkspaceViewsDenied(scope, (denial) => {
      if (scope !== readerScopeKey()) return;
      requestId++;
      listController?.abort();
      records = [];
      nextCursor = "";
      pendingLiveRead = null;
      loading = false;
      reconnecting = false;
      error = errorMessage(denial);
      sessionExpired = isSessionExpired(denial);
    });
    let disposed = false;
    // A session the shell already hydrated reads now; the refresh lands
    // behind it (as on the initiative page). Only a cold page waits.
    const sessionWarm = isAuthSessionWarm();
    if (sessionWarm) loaded = true;
    initializeAuthSession({
      fetchFn: globalThis.fetch.bind(globalThis),
      workspaceSlug: $page.params.workspace,
      authDriver: "task-portfolio",
    })
      .then(() => {
        if (!disposed) loaded = true;
      })
      .catch((err) => {
        if (sessionWarm) return;
        error = errorMessage(err);
        sessionExpired = isSessionExpired(err);
        loading = false;
      });
    const timer = setInterval(() => {
      now = Date.now();
    }, 30_000);
    // Tasks change under the operator (agents move cards, readers report);
    // the list follows the event stream instead of offering a Reload button.
    let lastHumanLiveRefresh = 0;
    let humanLiveTimer = 0;
    /**
     * Filters applied to rows after they arrive, so a re-read must page to
     * the row cap for them to stay honest.
     *
     * Read from the URL rather than from `humanOnly`/`initiativesOnly`: this
     * runs from a live-event callback and a timer, outside the component's
     * reactive scope.
     */
    function localFiltersActive() {
      const params = $page.url.searchParams;
      return params.get("human") === "1" || params.get("initiatives") === "1";
    }
    function refreshFromLiveEvent() {
      // A drag or an evidence prompt in progress keeps its rows still.
      if (!loaded || evidenceFor || lanes) return;
      /*
       * A local filter narrows rows this page read rather than rows core
       * selected, so a live re-read has to page as widely as the first read
       * did. Without this the Initiatives filter re-read only the newest 200
       * tasks on every workspace event and silently dropped every initiative
       * further down the list.
       */
      const scanAll = localFiltersActive();
      if (!scanAll) {
        void load(false, filters, { live: true });
        return;
      }
      const delay = humanLiveRefreshDelay(Date.now(), lastHumanLiveRefresh);
      if (delay === 0) {
        if (humanLiveTimer) {
          clearTimeout(humanLiveTimer);
          humanLiveTimer = 0;
        }
        lastHumanLiveRefresh = Date.now();
        void load(false, filters, { live: true, scanAll: true });
        return;
      }
      if (humanLiveTimer) return;
      humanLiveTimer = setTimeout(() => {
        humanLiveTimer = 0;
        lastHumanLiveRefresh = Date.now();
        if (!loaded || evidenceFor) return;
        if (!localFiltersActive()) return;
        void load(false, filters, { live: true, scanAll: true });
      }, delay);
    }
    const stopLive = liveWorkspaceEvents({
      client: coreClient,
      types: TASK_LIST_EVENT_TYPES,
      onChange: refreshFromLiveEvent,
    });
    /*
     * The Owner column names agents from the roster, so this page holds a
     * reference to the shared roster loader instead of waiting on the nav
     * badge's delayed start. One read per workspace either way — the loader
     * is reference-counted and the shell asks for the same roster — and it
     * is what lets an owner cell stop holding a placeholder: a roster read
     * that answers, even with an error, is an answer.
     */
    const releaseRoster = startAgentRoster($page.params.workspace);
    return () => {
      disposed = true;
      stopDenied();
      listController?.abort();
      requestId++;
      clearInterval(timer);
      clearTimeout(humanLiveTimer);
      stopLive();
      releaseRoster();
    };
  });
  const SHORTCUTS = [
    ["Next initiative", ["J"]],
    ["Previous initiative", ["K"]],
    ["Open focused initiative", ["Enter"]],
    ["Move focused initiative to the previous or next placement", ["←", "→"]],
    ["Placement view", ["B"]],
    ["Table view", ["T"]],
    ["Lanes view", ["L"]],
    ["Go to Decide, Watch, Initiatives or Ask", ["G", "D W I A"]],
    ["Commands and search", [formatShortcut("K")]],
    ["Shortcut help", ["?"]],
    ["Close this help", ["Esc"]],
  ];
  usePageTitle(() => "Initiatives · Agent Nexus");
</script>

<svelte:window onkeydown={handleShortcutKeydown} />
<WorkspacePageShell>
  <PageHeader title="Initiatives">
    {#snippet subtitle()}
      {#if lanes}
        <!-- The board prints its own inventory beside the budget. -->
      {:else if !visible.length && loading && !records.length}
        <!-- Holds the counts line so the page does not shift when it lands. -->
        <span
          class="ui-skeleton-reveal inline-block h-2.5 w-32 rounded bg-hover align-middle"
          aria-hidden="true"
        ></span>
      {:else if visible.length}
        <span>{visible.length}{nextCursor ? "+" : ""} tracked</span
        >{#if blockedCount}<span class="list-sep">·</span><a
            class="list-meta-link is-warn"
            href={queryHref({ phase: "blocked" })}
            >{blockedCount}{nextCursor ? "+" : ""} blocked</a
          >{/if}{#if neverCheckedCount}<span class="list-sep">·</span><a
            class="list-meta-link"
            href={queryHref({ freshness: "unknown" })}
            >{neverCheckedCount}{nextCursor ? "+" : ""} never checked</a
          >{/if}{#if unreachableCount}<span class="list-sep">·</span><a
            class="list-meta-link is-warn"
            href={workspaceHref("/integrations")}
            >{unreachableCount}{nextCursor ? "+" : ""} failing to read</a
          >{/if}
      {/if}
    {/snippet}
    {#snippet actions()}
      <button
        class="ui-icon-btn"
        onclick={openCommandPalette}
        aria-label="Search workspace"
        aria-keyshortcuts="Meta+K"
        title="Search workspace (⌘K)"
        type="button"
      >
        <Icon name="search" />
      </button>
      <a class="ui-btn-primary" href={workspaceHref("/initiatives/new")}
        >New initiative</a
      >
    {/snippet}
  </PageHeader>

  <div class="flex flex-wrap items-center gap-2">
    {#if !lanes}<form
        class="pg-search"
        onsubmit={(event) => {
          event.preventDefault();
          setFilter("q", search);
        }}
      >
        <Icon name="search" />
        <label class="sr-only" for="task-search">Search initiatives</label>
        <input
          id="task-search"
          type="search"
          bind:value={search}
          placeholder="Search title, source ID or next action…"
        />
      </form>{/if}
    <InitiativeViewToggle {view} href={(next) => queryHref({ view: next })} />
  </div>

  {#if lanes}
    <SwimlaneBoard
      {workspaceHref}
      {now}
      boardHref={workspaceHref("/initiatives?view=lanes")}
    />
    <DailyDigestSection
      href={(row) =>
        workspaceHref(`/initiatives/${encodeURIComponent(row.id)}`)}
    />
  {:else}
    {#if initiativesOnly && !initiativesPending}
      <p class="text-xs text-secondary" data-task-initiatives-filter>
        Showing top-level initiatives outside Unsorted.
        <a class="ui-prose-link" href={queryHref({ initiatives: "" })}>Clear</a>
      </p>
    {/if}

    {#if humanOnly}
      <p class="text-xs text-secondary" data-task-human-filter>
        Showing tasks whose next actor is a person.
        {#if peopleIncomplete}
          <span class="text-warn-text" data-task-human-partial
            >Next-actor count may be incomplete.</span
          >
        {/if}
        <a class="ui-prose-link" href={queryHref({ human: "" })}>Clear</a>
      </p>
    {/if}

    <InitiativeFilterPanel
      {filters}
      {initiativesOnly}
      activeCount={filterCount}
      openWhenFiltered={activeFilters}
      onSet={setFilter}
      onSetMany={navigateFilters}
      onClear={() => void goto(workspaceHref(`/initiatives?view=${view}`))}
    />

    <InitiativeMoves
      bind:this={moves}
      bind:evidenceFor
      {records}
      {boards}
      {workspaceHref}
      {loadBoards}
      onConfirmed={() => {
        void load(false, filters, { live: true });
        void loadBoards();
      }}
      onSignIn={signInAgain}
    />

    {#if reconnecting}
      <p class="text-xs text-secondary" role="status">Reconnecting…</p>
    {/if}
    {#if error}
      <StateError
        title="Initiatives could not be refreshed"
        message={error}
        onretry={sessionExpired ? signInAgain : () => load()}
        retryLabel={sessionExpired ? "Sign in again" : "Retry"}
        retrying={loading}
      />
    {/if}
    {#if records.length && (error || reconnecting)}
      <p class="text-xs text-warn-text">
        Showing the previously loaded records. They may no longer match current
        filters or source state.
      </p>
    {/if}

    {#if (loading && !records.length) || initiativesPending}
      <InitiativeListSkeleton
        {view}
        pendingLabel={initiativesPending && !loading
          ? "Reading initiatives…"
          : "Loading initiatives…"}
      />
    {:else if !error && !visible.length}
      <EmptyState
        centered
        icon="layers"
        text={activeFilters ? "No matching initiatives" : "Nothing tracked yet"}
      >
        {#snippet action()}
          <p class="text-sm text-tertiary">
            {activeFilters
              ? "Change or clear the filters."
              : "Create an initiative here, or connect a source so its issues show up."}
          </p>
          <a
            class="ui-prose-link text-sm"
            href={activeFilters
              ? workspaceHref("/initiatives")
              : workspaceHref("/initiatives/new")}
            >{activeFilters ? "Clear filters" : "Create initiative"}</a
          >
        {/snippet}
      </EmptyState>
    {:else if visible.length}
      <WorkViews
        records={visible}
        {view}
        {showClosed}
        closedHref={queryHref({ closed: showClosed ? "" : "1" })}
        {workspaceHref}
        {now}
        {boardTitles}
        truncated={Boolean(nextCursor)}
        onMove={(...args) => moves?.moveTask(...args)}
      />
    {/if}

    {#if nextCursor}
      <button
        class="ui-btn-secondary mx-auto"
        onclick={() => load(true)}
        disabled={loading}>{loading ? "Loading…" : "Load more"}</button
      >
    {/if}
  {/if}
  <KeyboardShortcutsDialog bind:open={shortcutsOpen} shortcuts={SHORTCUTS} />
</WorkspacePageShell>

<style>
  .list-sep {
    margin: 0 var(--space-6);
    color: var(--text-tertiary);
  }
  .list-meta-link {
    color: inherit;
    text-decoration: underline;
    text-decoration-color: var(--border-default);
    text-underline-offset: 3px;
  }
  .list-meta-link.is-warn {
    color: var(--status-warn);
  }
  .list-meta-link:hover {
    text-decoration-color: currentColor;
  }
</style>
