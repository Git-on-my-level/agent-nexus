<script>
  import { get } from "svelte/store";
  import { enqueueAuthoring, mutationOutbox } from "$lib/mutationOutbox.js";
  import { localWorkScope } from "$lib/localWorkScope.js";
  import DocumentLifecycleWork from "$lib/components/DocumentLifecycleWork.svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import { coreClient } from "$lib/coreClient";
  import { filterTopLevelDocuments } from "$lib/documentVisibility";
  import {
    actorDirectoryLoaded,
    actorRegistry,
    agentDirectoryLoaded,
    agentRegistry,
    principalRegistry,
  } from "$lib/actorSession";
  import { buildOwnerDisplay } from "$lib/ownerDisplay.js";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { openCommandPalette } from "$lib/stores/commandPalette.js";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import { TOPIC_STATUSES } from "$lib/topicFilters";
  import ConfirmModal from "$lib/components/ConfirmModal.svelte";
  import LifecycleStateFilter from "$lib/components/LifecycleStateFilter.svelte";
  import WorkspaceListFilters from "$lib/components/WorkspaceListFilters.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import WorkspacePageShell from "$lib/components/layout/WorkspacePageShell.svelte";
  import SkeletonList from "$lib/components/state/SkeletonList.svelte";
  import StateError from "$lib/components/state/StateError.svelte";
  import RefLink from "$lib/components/RefLink.svelte";
  import WorkspaceListBulkToolbar from "$lib/components/WorkspaceListBulkToolbar.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import DocListRow from "$lib/components/docs/DocListRow.svelte";
  import NewDocModal from "$lib/components/docs/NewDocModal.svelte";
  import { createWorkspaceResourceLifecycleController } from "$lib/workspaceResourceLifecycle.svelte.js";
  import { createWorkspaceListSelection } from "$lib/workspaceListSelection.svelte.js";
  import {
    DOC_LIST_EVENT_TYPES,
    liveWorkspaceEvents,
  } from "$lib/liveWorkspaceEvents.js";
  import { onMount } from "svelte";

  import { absoluteUrl } from "$lib/absoluteUrl.js";
  import { resourceRouteSegment } from "$lib/resourceIdentity.js";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import { readerScopeKey } from "$lib/readerScope.js";
  import {
    purgeWorkspaceViews,
    readWorkspaceView,
    writeWorkspaceView,
  } from "$lib/workspaceViewCache.js";

  let documents = $state([]);
  // Search pages followed beyond the first before the list says "more".
  const SEARCH_PAGE_CEILING = 5;
  let searchTruncated = $state(false);
  let loading = $state(false);
  let error = $state("");
  let retrying = $state(false);
  let activeDocumentListLoadToken = 0;
  // Which list view `documents` belongs to. Bookkeeping only, never rendered.
  let listViewKey = null;
  let lifecycle = $state();
  let lifecycleWork = $state();

  const docSel = createWorkspaceListSelection({
    bulkBusy: () => lifecycle?.bulkBusy ?? false,
  });

  let organizationSlug = $derived($page.params.organization);
  let workspaceSlug = $derived($page.params.workspace);
  let scopedThreadId = $derived(
    String($page.url.searchParams.get("thread_id") ?? "").trim(),
  );
  let createOpen = $state(false);
  let creating = $state(false);
  const createTarget = "document:new";
  let savedCreate = $derived(
    $mutationOutbox.find((entry) => entry.target === createTarget),
  );
  function restoreCreate(value) {
    draft = {
      title: value?.title ?? "",
      summary: value?.summary ?? "",
      content: value?.content ?? "",
    };
  }
  onMount(() => {
    const confirmed = async (event) => {
      const entry = event.detail;
      if (entry.scope !== get(localWorkScope) || entry.target !== createTarget)
        return;
      const id = resourceRouteSegment(entry.result?.document, "document");
      if (
        !Object.values(draft).some(Boolean) ||
        JSON.stringify({ ...draft }) === JSON.stringify(entry.draft)
      ) {
        createOpen = false;
        if (id) await goto(workspaceHref(`/docs/${id}`));
        else await loadDocuments();
      }
    };
    window.addEventListener("anx:mutation-confirmed", confirmed);
    return () =>
      window.removeEventListener("anx:mutation-confirmed", confirmed);
  });
  let createError = $state("");
  // The search lives in the URL (?q=) so a result page can be shared and
  // the back button restores it; the input holds the draft until submit.
  let searchQueryTrimmed = $derived(
    String($page.url.searchParams.get("q") ?? "").trim(),
  );
  let searchDraft = $state("");
  $effect(() => {
    searchDraft = searchQueryTrimmed;
  });
  /*
   * The lifecycle filter lives in the URL too (repeated `state=`, the same
   * shape `/threads` uses), so a list showing archived docs is shareable and
   * the back button restores it. It used to be page-local draft state that
   * only a second click on Apply committed.
   */
  let docStates = $derived.by(() => {
    const requested = new Set(
      $page.url.searchParams
        .getAll("state")
        .map((value) => String(value ?? "").trim())
        .filter((value) => TOPIC_STATUSES.includes(value)),
    );
    const ordered = TOPIC_STATUSES.filter((value) => requested.has(value));
    return ordered.length ? ordered : ["active"];
  });
  let hasActiveFilters = $derived(
    !(docStates.length === 1 && docStates[0] === "active"),
  );
  let filterCount = $derived(hasActiveFilters ? 1 : 0);

  let draft = $state({
    title: "",
    summary: "",
    content: "",
  });

  let workspaceHref = $derived(
    bindWorkspaceHref(organizationSlug, workspaceSlug),
  );

  $effect(() => {
    workspaceSlug;
    scopedThreadId;
    searchQueryTrimmed;
    docStates;
    if (scopedThreadId && createOpen) {
      createOpen = false;
      createError = "";
      restoreCreate(null);
    }
    if (workspaceSlug) {
      void loadDocuments();
    }
  });

  $effect(() => {
    documents;
    docSel.reconcileSelectionWithIds(
      documents.map((d) => String(d?.id ?? "").trim()).filter(Boolean),
    );
  });

  let allVisibleSelected = $derived(
    documents.length > 0 &&
      documents.every((d) => docSel.selectedIds.has(d.id)),
  );
  let selectedDocs = $derived(
    documents.filter((d) => docSel.selectedIds.has(d.id)),
  );

  lifecycle = createWorkspaceResourceLifecycleController({
    resourceSingular: "document",
    resourcePlural: "documents",
    selectedItems: () => selectedDocs,
    idFor: (doc) => doc?.id,
    isArchived: isDocArchived,
    isTrashed: isDocTrashed,
    actions: {},
    queue: (action, ids) =>
      lifecycleWork.queue(
        ids.map((id) => documents.find((doc) => doc.id === id)),
        action,
      ),
    reload: () => loadDocuments(),
    clearSelection: () => clearDocSelection(),
    setError: (message) => {
      error = message;
    },
  });

  let bulkCanArchive = $derived(lifecycle.canArchive());
  let bulkCanUnarchive = $derived(lifecycle.canUnarchive());
  let bulkCanTrash = $derived(lifecycle.canTrash());

  function selectAllVisibleDocs() {
    docSel.selectAllFromVisibleIds(documents.map((d) => d.id).filter(Boolean));
  }

  function clearDocSelection() {
    docSel.clearSelection();
  }

  function toggleSelectMode() {
    docSel.toggleSelectMode();
  }

  /** @param {number} i */
  function docIdAtVisibleIndex(i) {
    const d = documents[i];
    return String(d?.id ?? "").trim();
  }

  /** @param {number} i */
  function docHrefAtVisibleIndex(i) {
    const segment = resourceRouteSegment(documents[i], "document");
    return workspaceHref(`/docs/${encodeURIComponent(segment)}`);
  }
  /**
   * Who last changed a doc, from `updated_by` on the row we already have and
   * the actor directory the shell already loaded: no request per row.
   */
  let ownerCellFor = $derived(
    buildOwnerDisplay({
      actors: $actorRegistry,
      principals: $principalRegistry,
      agents: $agentRegistry,
      actorsLoaded: $actorDirectoryLoaded,
      agentsLoaded: $agentDirectoryLoaded,
    }),
  );
  function docAuthorCell(doc) {
    return ownerCellFor(doc?.updated_by || doc?.created_by);
  }

  async function loadDocuments(isRetry = false, { live = false } = {}) {
    const loadToken = ++activeDocumentListLoadToken;
    const loadWorkspaceSlug = workspaceSlug;
    const loadScopedThreadId = scopedThreadId;
    const q = searchQueryTrimmed;
    // The last list this reader saw for these filters paints at once and the
    // read below replaces it. A different filter never shows the old rows,
    // and search results are not remembered.
    const scope = readerScopeKey();
    const viewKey = q
      ? ""
      : `${scope}:docs:${JSON.stringify([docStates, String(scopedThreadId ?? "").trim()])}`;
    const displayKey = q ? `${scope}:docs-search:${q}` : viewKey;
    if (displayKey !== listViewKey) {
      const seen = viewKey ? readWorkspaceView(viewKey)?.documents : null;
      documents = Array.isArray(seen) ? seen : [];
    }
    listViewKey = displayKey;
    loading = true;
    if (!live) error = "";
    retrying = isRetry;
    try {
      let data;
      if (q) {
        // /docs/search takes q/knowledge/tag/cursor/limit only (no state or
        // thread_id per contracts/anx-openapi.yaml), so the lifecycle filter
        // and thread scope are dropped while searching.
        // Search pages at 50; follow the cursor so a common word does not
        // quietly show only its first page.
        data = await coreClient.searchDocuments({ q });
        let cursor = data?.next_cursor || "";
        for (let pages = 0; cursor && pages < SEARCH_PAGE_CEILING; pages += 1) {
          const more = await coreClient.searchDocuments({ q, cursor });
          data = {
            ...data,
            documents: [...(data.documents || []), ...(more?.documents || [])],
            next_cursor: more?.next_cursor || "",
          };
          cursor = data.next_cursor;
        }
        searchTruncated = Boolean(cursor);
      } else {
        const filters = {
          state: docStates,
        };
        const threadFromUrl = String(scopedThreadId ?? "").trim();
        if (threadFromUrl) filters.thread_id = threadFromUrl;
        data = await coreClient.listDocuments(filters);
        searchTruncated = false;
      }
      if (
        loadToken !== activeDocumentListLoadToken ||
        loadWorkspaceSlug !== workspaceSlug ||
        loadScopedThreadId !== scopedThreadId
      ) {
        return;
      }
      documents = filterTopLevelDocuments(data.documents);
      error = "";
      if (viewKey && scope === readerScopeKey())
        writeWorkspaceView(viewKey, { documents });
    } catch (e) {
      if (
        loadToken !== activeDocumentListLoadToken ||
        loadWorkspaceSlug !== workspaceSlug ||
        loadScopedThreadId !== scopedThreadId
      ) {
        return;
      }
      error = `Failed to load documents: ${e instanceof Error ? e.message : String(e)}`;
      // 401/403 revokes this reader's snapshots. A quiet failure keeps them.
      if ([401, 403].includes(e?.status ?? e?.coreHttpStatus)) {
        documents = [];
        purgeWorkspaceViews(scope, e);
      }
    } finally {
      if (
        loadToken === activeDocumentListLoadToken &&
        loadWorkspaceSlug === workspaceSlug &&
        loadScopedThreadId === scopedThreadId
      ) {
        loading = false;
        retrying = false;
      }
    }
  }

  function openCreate() {
    if (scopedThreadId) return;
    createOpen = true;
  }
  function closeCreate() {
    createOpen = false;
    createError = "";
  }

  async function handleCreate() {
    if (creating || savedCreate) return;
    if (!draft.title.trim()) {
      createError = "Title is required.";
      return;
    }
    if (!draft.content.trim()) {
      createError = "Content is required.";
      return;
    }

    creating = true;
    createError = "";

    try {
      const docIn = {
        title: draft.title.trim(),
      };
      if (draft.summary.trim()) {
        docIn.summary = draft.summary.trim();
      }
      await enqueueAuthoring({
        operation: "docs.create",
        body: {
          document: docIn,
          content: draft.content.trim(),
          content_type: "text",
        },
        target: createTarget,
        draft: { ...draft },
        href: $page.url.pathname,
        title: "Saved document",
      });
    } catch {
      createError =
        "Your document is still here. Review the saved work above, or copy it before closing this tab.";
    } finally {
      creating = false;
    }
  }

  let docsHaveMixedLifecycle = $derived(
    documents.some((d) => {
      const s = String(d?.state ?? "")
        .trim()
        .toLowerCase();
      return s && s !== "active";
    }),
  );

  /** Apply the lifecycle filter by navigating; the list re-reads from the URL. */
  function applyDocStates(nextStates) {
    const params = new URLSearchParams($page.url.search);
    params.delete("state");
    const isDefault = nextStates.length === 1 && nextStates[0] === "active";
    if (!isDefault) {
      for (const value of nextStates) params.append("state", value);
    }
    const search = params.toString();
    void goto(workspaceHref(`/docs${search ? `?${search}` : ""}`), {
      replaceState: true,
      noScroll: true,
      keepFocus: true,
    });
  }

  function resetDocFilters() {
    applyDocStates(["active"]);
  }

  /** @param {string} value */
  function toggleDocLifecycleState(value) {
    const set = new Set(docStates);
    if (set.has(value)) {
      if (set.size <= 1) return;
      set.delete(value);
    } else {
      set.add(value);
    }
    applyDocStates(TOPIC_STATUSES.filter((s) => set.has(s)));
  }

  function isDocArchived(doc) {
    const at = doc?.archived_at;
    return typeof at === "string" ? at.trim() !== "" : Boolean(at);
  }

  function isDocTrashed(doc) {
    if (doc?.state === "trashed") return true;
    const t = doc?.trashed_at;
    return typeof t === "string" ? t.trim() !== "" : Boolean(t);
  }

  // The list follows the event stream: a new doc, a revision or a comment
  // re-reads it. Comments on other threads (tasks, inbox) are ignored.
  onMount(() =>
    liveWorkspaceEvents({
      client: coreClient,
      types: DOC_LIST_EVENT_TYPES,
      filter: (event) =>
        event.type !== "message_posted" ||
        (Array.isArray(event.refs) &&
          event.refs.some((ref) => String(ref).startsWith("document:"))) ||
        documents.some(
          (doc) => doc?.thread_id && doc.thread_id === event.thread_id,
        ),
      onChange: () => {
        // Selecting rows for a bulk action pins the list until it is done.
        if (docSel.selectMode || createOpen) return;
        void loadDocuments(false, { live: true });
      },
    }),
  );

  let confirmModalTitle = $derived(lifecycle.confirmTitle());
  let confirmModalMessage = $derived(lifecycle.confirmMessage());
  let confirmModalBusy = $derived(lifecycle.confirmBusy());

  usePageTitle(() => "Docs · Agent Nexus");
</script>

<WorkspacePageShell data-tour="docs">
  <DocumentLifecycleWork
    bind:this={lifecycleWork}
    target="documents:lifecycle"
    href={$page.url.pathname + $page.url.search}
    onconfirmed={() => void loadDocuments()}
  />

  <PageHeader title="Docs">
    {#snippet subtitle()}
      <!-- The query stays in the search box: it can be one unbroken token. -->
      {#if !error && documents.length > 0}
        {documents.length}
        {documents.length === 1 ? "document" : "documents"}
      {:else}
        Decisions, runbooks and reference material, each with full version
        history
      {/if}
    {/snippet}
    {#snippet actions()}
      <!-- Every list header carries workspace search, because ⌘K is not
           reachable on a phone. -->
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
      <button
        class="ui-btn-secondary"
        onclick={toggleSelectMode}
        disabled={!documents.length && !loading}
        type="button"
        aria-pressed={docSel.selectMode}
      >
        {docSel.selectMode ? "Done" : "Select"}
      </button>
      <button
        class="ui-btn-primary"
        disabled={Boolean(scopedThreadId)}
        onclick={openCreate}
        type="button"
        aria-haspopup="dialog"
        title={scopedThreadId
          ? "Clear the backing-thread scope to create a new document."
          : "Create a new document"}
      >
        <Icon name="compose" />
        New doc
      </button>
    {/snippet}
  </PageHeader>

  <div class="pg-filterbar">
    <form
      class="pg-search"
      onsubmit={(event) => {
        event.preventDefault();
        const q = String(searchDraft ?? "").trim();
        const params = new URLSearchParams($page.url.search);
        if (q) params.set("q", q);
        else params.delete("q");
        const search = params.toString();
        void goto(workspaceHref(`/docs${search ? `?${search}` : ""}`), {
          replaceState: true,
          keepFocus: true,
          noScroll: true,
        });
      }}
    >
      <Icon name="search" />
      <label class="sr-only" for="docs-search">Search documents</label>
      <input
        id="docs-search"
        type="search"
        bind:value={searchDraft}
        placeholder="Search documents…"
      />
      <button class="docs-search-submit" type="submit">Search</button>
    </form>
    <WorkspaceListFilters
      activeCount={filterCount}
      toggleTestId="docs-filters-toggle"
      panelTestId="docs-filter-panel"
      openWhenFiltered={hasActiveFilters}
      onclear={resetDocFilters}
    >
      {#snippet children()}
        <LifecycleStateFilter
          states={docStates}
          ontoggle={toggleDocLifecycleState}
        />
      {/snippet}
    </WorkspaceListFilters>
  </div>

  {#if scopedThreadId}
    <Callout icon="threads">
      <p>Showing only documents on this backing thread timeline.</p>
      <!-- Raw refs are unbroken; without this they are clipped by the shell. -->
      <p class="mt-0.5 hidden text-secondary [overflow-wrap:anywhere] sm:block">
        Thread <RefLink
          refValue={`thread:${scopedThreadId}`}
          humanize
          showRaw
        />. New documents always get their own backing thread; create from the
        unscoped view.
      </p>
      {#snippet actions()}
        <a class="docs-callout-link" href={workspaceHref("/docs")}
          >Clear scope</a
        >
      {/snippet}
    </Callout>
  {/if}

  <NewDocModal
    open={createOpen}
    bind:draft
    target={createTarget}
    {creating}
    saved={Boolean(savedCreate)}
    error={createError}
    onRestore={restoreCreate}
    onsubmit={() => void handleCreate()}
    onclose={closeCreate}
  />

  {#if loading && documents.length === 0}
    <SkeletonList rows={6} lines={1} rowClass="h-[34px]" />
  {:else if error}
    <StateError
      message={error}
      onretry={() => void loadDocuments(true)}
      {retrying}
      class="mb-4"
    />
  {:else if documents.length === 0}
    {#if searchQueryTrimmed}
      <EmptyState icon="search" text="No matching docs" centered>
        {#snippet action()}
          <p class="docs-empty-helper">
            No documents match “{searchQueryTrimmed}”. Search covers titles,
            bodies, and comments.
          </p>
        {/snippet}
      </EmptyState>
    {:else}
      <EmptyState icon="doc" text="No docs yet" centered>
        {#snippet action()}
          <p class="docs-empty-helper">
            Documents capture decisions, runbooks, and reference material. Each
            one keeps a full version history.
          </p>
        {/snippet}
      </EmptyState>
    {/if}
  {/if}

  <!-- Rows stay on screen while a newer read is in flight. -->
  {#if documents.length > 0}
    {#if docSel.selectMode}
      <WorkspaceListBulkToolbar
        {allVisibleSelected}
        busy={lifecycle.bulkBusy}
        canArchive={bulkCanArchive}
        canTrash={bulkCanTrash}
        canUnarchive={bulkCanUnarchive}
        onArchive={() => {
          const ids = lifecycle.idsForArchive();
          if (!ids.length) return;
          lifecycle.openBulkConfirm("archive", ids);
        }}
        onClear={clearDocSelection}
        onDeselectAll={clearDocSelection}
        onSelectAll={selectAllVisibleDocs}
        onTrash={() => {
          const ids = lifecycle.idsForTrash();
          if (!ids.length) return;
          lifecycle.openBulkConfirm("trash", ids);
        }}
        onUnarchive={() =>
          void lifecycle.runBulk("unarchive", lifecycle.idsForUnarchive())}
        selectionChromeActive={true}
        selectedCount={docSel.selectedIds.size}
      />
    {/if}
    <div class="pg-list">
      {#each documents as doc, index}
        {@const href = workspaceHref(
          `/docs/${encodeURIComponent(resourceRouteSegment(doc, "document"))}`,
        )}
        <DocListRow
          {doc}
          {href}
          link={absoluteUrl(href)}
          author={docAuthorCell(doc)}
          forceLifecycle={docsHaveMixedLifecycle}
          selectMode={docSel.selectMode}
          selected={docSel.selectedIds.has(doc.id)}
          onselectclick={(e) =>
            docSel.handleRowMouseEvent(
              e,
              index,
              documents.length,
              docIdAtVisibleIndex,
              docHrefAtVisibleIndex,
            )}
          onselectkeydown={(e) =>
            docSel.handleRowKeyboardEvent(e, index, docIdAtVisibleIndex)}
        />
      {/each}
    </div>
    {#if searchTruncated}
      <p class="mt-2 text-xs text-tertiary" role="status">
        Showing the first {documents.length} matches. Narrow the search to see the
        rest.
      </p>
    {/if}
  {/if}

  <ConfirmModal
    open={lifecycle.confirmModal.open}
    title={confirmModalTitle}
    message={confirmModalMessage}
    confirmLabel={lifecycle.confirmModal.action === "trash"
      ? "Trash"
      : "Archive"}
    variant={lifecycle.confirmModal.action === "trash" ? "danger" : "warning"}
    busy={confirmModalBusy}
    onconfirm={() => lifecycle.handleConfirm()}
    oncancel={() => lifecycle.closeConfirm()}
  />
</WorkspacePageShell>

<style>
  .docs-search-submit {
    flex: none;
    padding: 0 var(--space-4);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    color: var(--text-secondary);
  }
  .docs-search-submit:hover {
    color: var(--text-primary);
  }
  .docs-callout-link {
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    color: var(--accent-text);
    white-space: nowrap;
  }
  .docs-empty-helper {
    max-width: 28rem;
    color: var(--text-tertiary);
    overflow-wrap: anywhere;
  }
</style>
