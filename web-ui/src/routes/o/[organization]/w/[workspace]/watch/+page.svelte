<script>
  /**
   * Watch: the reader's dashboards. Read-only; every action lives in Inbox.
   *
   * Tabs are the reader's pins, in their order: dashboards (report
   * documents, pinned in core) and the opt-in built-in Loops and Trends
   * views (pinned on this device). The first is where Watch lands; with
   * none, a starter list offers what can be pinned. A dashboard opened from
   * "More dashboards", or a built-in view opened by link, shows as an
   * unpinned tab. Initiatives live at `/initiatives` (see `watchView`).
   */
  import { onMount, untrack } from "svelte";
  import { page } from "$app/stores";
  import { goto } from "$app/navigation";
  import { coreClient } from "$lib/coreClient";
  import { bindWorkspaceHref } from "$lib/workspacePaths";
  import { usePageTitle } from "$lib/pageTitle.svelte.js";
  import { patchSearchParams } from "$lib/urlState.js";
  import { TREND_RANGES, trendRange } from "$lib/watchTrends.js";
  import { briefStore, mountBrief, refreshBrief } from "$lib/briefStore.js";
  import { freshnessLabel, briefLoops } from "$lib/brief.js";
  import { attentionCount, collectionFromLoops } from "$lib/collection.js";
  import { decisionIndex } from "$lib/watchRollup.js";
  import { attentionLink } from "$lib/watchList.js";
  import { readerScopeKey } from "$lib/readerScope.js";
  import {
    BUILTIN_VIEWS,
    builtinLabel,
    builtinsAfterRemoval,
    pinnedTabs,
    readBuiltinPins,
    reorderTabs,
    writeBuiltinPins,
  } from "$lib/watchLayout.js";
  import { formatAgo } from "$lib/time/format.js";
  import { mergeDashboardReports } from "$lib/dashboardReports.js";
  import {
    mutationOutbox,
    mutationConfirmations,
    enqueueDashboardPin,
    DASHBOARD_PINS_TARGET,
  } from "$lib/mutationOutbox.js";
  import {
    MAX_DASHBOARD_PINS,
    PINS_OPERATION,
    displayedPins,
    personalPins,
  } from "$lib/dashboardPins.js";
  import { layoutPatch, watchView } from "$lib/watchView.js";
  import WorkspacePageShell from "$lib/components/layout/WorkspacePageShell.svelte";
  import SkeletonList from "$lib/components/state/SkeletonList.svelte";
  import Button from "$lib/components/Button.svelte";
  import Callout from "$lib/components/page/Callout.svelte";
  import EmptyState from "$lib/components/page/EmptyState.svelte";
  import PageHeader from "$lib/components/page/PageHeader.svelte";
  import DashboardPicker from "$lib/components/watch/DashboardPicker.svelte";
  import VisualReport from "$lib/components/reports/VisualReport.svelte";
  import InitiativeDetails from "$lib/components/watch/InitiativeDetails.svelte";
  import LoopCard from "$lib/components/loops/LoopCard.svelte";
  import CollectionTable from "$lib/components/collection/CollectionTable.svelte";
  import TrendsView from "$lib/components/watch/TrendsView.svelte";
  import WatchTabs from "$lib/components/watch/WatchTabs.svelte";
  import WatchToggle from "$lib/components/watch/WatchToggle.svelte";
  import WatchStarter from "$lib/components/watch/WatchStarter.svelte";
  import WatchTabControls from "$lib/components/watch/WatchTabControls.svelte";

  const store = briefStore();
  let brief = $derived($store.data);
  let failed = $derived(Boolean($store.error));
  let refreshing = $derived($store.refreshing);
  let now = $state(Date.now());

  let workspaceHref = $derived(
    bindWorkspaceHref($page.params.organization, $page.params.workspace),
  );
  const initiativeHref = (row) =>
    workspaceHref(`/initiatives/${encodeURIComponent(row.id)}`);
  const childInitiativeHref = (ref) =>
    workspaceHref(
      `/initiatives/${encodeURIComponent(ref.replace(/^card:/, ""))}`,
    );
  // "Waiting on you", "Blocked" and "waiting on N answers" open the blocking
  // thread, else the initiative's open decisions.
  let decisions = $derived(decisionIndex(brief));
  const attention = (row) =>
    attentionLink(row, decisions, {
      inbox: (id) => workspaceHref(`/inbox/${encodeURIComponent(id)}`),
      initiative: (r) =>
        workspaceHref(
          `/initiatives/${encodeURIComponent(r.id || String(r.ref).replace(/^card:/, ""))}#initiative-decisions`,
        ),
    });
  const decideHref = (row) => attention(row).href;

  // ?tab= and ?view=; see watchView for the links that still land. With no
  // tab, Watch shows the reader's first pinned tab (`current`, below).
  let params = $derived($page.url.searchParams);
  let tab = $derived(watchView(params).tab);
  let layout = $derived(watchView(params).layout);
  let trendDays = $derived(trendRange(params));
  function navigate(patch) {
    const next = patchSearchParams(params, { layout: "", ...patch });
    const query = next.toString();
    void goto(`${$page.url.pathname}${query ? `?${query}` : ""}`, {
      keepFocus: true,
      noScroll: true,
      replaceState: true,
    });
  }
  function selectTab(next, dashboard = "") {
    navigate({
      tab: next,
      dashboard: next === "dashboard" ? dashboard : "",
      view: "",
      range: next === "trends" ? params.get("range") || "" : "",
    });
  }

  let staleAge = $derived(formatAgo($store.updatedAt, now) || "earlier");

  let initiatives = $derived(brief?.initiatives ?? []);
  let loopCollection = $derived(
    collectionFromLoops(briefLoops(brief, initiatives), {
      now,
      href: initiativeHref,
      decideHref,
    }),
  );
  let loopRows = $derived(
    loopCollection.groups.reduce((n, g) => n + g.rows.length, 0),
  );
  let loopAttention = $derived(attentionCount(loopCollection));

  // Dashboards: each of the reader's pins is a tab; any other opens as a tab
  // from the "More dashboards" menu. Pins are per person; with none, core
  // answers with the workspace default (`source: "workspace_default"`). That
  // default is not a standing tab: the starter list offers it first, and
  // `?tab=dashboard` still opens it, as a tab that is not the reader's pin.
  let dashboards = $state(null);
  let dashboardsFailed = $state(false);
  let loadingMore = $state(false);
  let pinError = $state("");
  // Core's set as of `at`: the start of the read that returned it, or the
  // moment an edit's receipt confirmed. The newer one wins, so a read that
  // was in flight when an edit landed cannot roll the edit back.
  let serverPins = $state(null);
  let pinsReadFailed = $state(false);
  function offerPins(value, at) {
    if (!Array.isArray(value?.document_refs)) return;
    if (serverPins && serverPins.at > at) return;
    serverPins = {
      document_refs: value.document_refs,
      source: value.source,
      at,
    };
    pinsReadFailed = false;
  }
  // A receipt from this tab, or recovered from another tab's confirmation.
  let pinReceipt = $derived($mutationConfirmations[DASHBOARD_PINS_TARGET]);
  $effect(() => {
    const receipt = pinReceipt;
    if (receipt?.result)
      untrack(() => offerPins(receipt.result, receipt.confirmedAt ?? 0));
  });
  let pinAttention = $derived(
    $mutationOutbox.find(
      (row) => row.operation === PINS_OPERATION && row.state === "attention",
    ),
  );
  let reports = $derived(dashboards?.reports ?? []);
  /**
   * The reader's own pins: core's set with every saved edit still on its way
   * applied in order, so a reload or another tab's edit shows at once and no
   * read can hide a pending one.
   */
  let pinnedRefs = $derived(
    displayedPins(personalPins(serverPins), $mutationOutbox),
  );
  let defaultRefs = $derived(
    serverPins
      ? serverPins.source === "workspace_default"
        ? serverPins.document_refs
        : []
      : dashboards?.pinned_ref
        ? [dashboards.pinned_ref]
        : [],
  );
  let pinnedReports = $derived(
    pinnedRefs
      .map((ref) => reports.find((entry) => entry.ref === ref))
      .filter(Boolean),
  );
  // Built-in views the reader pinned on this device, and where each sits.
  let builtinPins = $state({});
  let tabOrder = $derived(pinnedTabs(pinnedRefs, builtinPins));
  /** Pinned tabs that can draw now: a dashboard needs its report loaded. */
  let shownTabs = $derived(
    tabOrder.filter(
      (entry) =>
        entry.kind === "builtin" ||
        reports.some((report) => report.ref === entry.ref),
    ),
  );
  let home = $derived(shownTabs[0] ?? null);
  // Where Watch is: the tab asked for, else the first pinned tab. Empty
  // while pins are unread, and once read with none (the starter list).
  let current = $derived(
    tab || (home ? (home.kind === "builtin" ? home.key : "dashboard") : ""),
  );
  let pinsKnown = $derived(Boolean(serverPins) || pinsReadFailed);
  let pinnedReport = $derived(
    !tab && home?.kind === "dashboard"
      ? reports.find((report) => report.ref === home.ref)
      : (pinnedReports[0] ?? null),
  );
  let defaultReport = $derived(
    reports.find((entry) => defaultRefs.includes(entry.ref)) ?? null,
  );
  let wantedDashboard = $derived(params.get("dashboard") || "");
  let selectedReport = $derived(
    reports.find(
      (entry) =>
        entry.id === wantedDashboard ||
        entry.ref === wantedDashboard ||
        entry.requested_as === wantedDashboard,
    ) ||
      pinnedReport ||
      defaultReport ||
      reports[0] ||
      null,
  );
  /** A dashboard opened from the menu that is not pinned. */
  let extraReport = $derived(
    current === "dashboard" &&
      selectedReport &&
      !pinnedReports.includes(selectedReport)
      ? selectedReport
      : null,
  );
  async function loadDashboards(cursor) {
    if (!cursor) dashboardsFailed = false;
    try {
      const more = await coreClient.getDashboardReports(
        cursor ? { cursor } : {},
      );
      dashboards = mergeDashboardReports(cursor ? dashboards : {}, more);
    } catch {
      // Dashboards are optional; initiatives and loops stay usable. A failed
      // first read says so on the dashboard tab instead of loading forever.
      if (!cursor) dashboardsFailed = true;
    }
  }
  async function loadMoreReports() {
    if (!dashboards?.has_more || loadingMore) return;
    loadingMore = true;
    await loadDashboards(dashboards.next_cursor);
    loadingMore = false;
  }
  async function loadPins() {
    const at = Date.now();
    try {
      const read = await coreClient.getDashboardPins();
      // An answer with no set is a failed read, not an endless skeleton.
      if (!Array.isArray(read?.document_refs)) throw new Error("No pins set.");
      offerPins(read, at);
    } catch {
      // The workspace default still shows as a tab. Editing stays safe: the
      // outbox applies each edit to a fresh read when it sends.
      if (!serverPins) pinsReadFailed = true;
    }
  }
  async function editPin(op, ref) {
    pinError = "";
    try {
      await enqueueDashboardPin({
        op,
        ref,
        href: workspaceHref("/watch?tab=dashboard"),
      });
    } catch {
      pinError = "Couldn't save your pin change. Try again.";
    }
  }
  function pinDashboard(ref) {
    if (!ref || pinnedRefs.includes(ref)) return;
    // Known to be full. Unread pins are checked when the edit is sent.
    if (serverPins && pinnedRefs.length >= MAX_DASHBOARD_PINS) {
      pinError = `You can pin up to ${MAX_DASHBOARD_PINS} dashboards. Unpin one first.`;
      return;
    }
    void editPin("add", ref);
  }
  function unpinDashboard(ref) {
    if (!ref || !pinnedRefs.includes(ref)) return;
    if (Object.keys(builtinPins).length)
      saveBuiltins(builtinsAfterRemoval(tabOrder, ref));
    void editPin("remove", ref);
  }
  function saveBuiltins(next) {
    builtinPins = writeBuiltinPins(readerScopeKey(), next);
  }
  function pinView(key) {
    if (!(key in builtinPins))
      saveBuiltins({ ...builtinPins, [key]: tabOrder.length });
  }
  function unpinView(key) {
    saveBuiltins(builtinsAfterRemoval(tabOrder, key));
  }
  /** The pinned tab on screen, as `tabOrder` names it, or null. */
  let currentPin = $derived(
    current === "dashboard"
      ? tabOrder.find((entry) => entry.ref === selectedReport?.ref)
      : tabOrder.find((entry) => entry.key === current),
  );
  function moveTab(id, to) {
    const next = reorderTabs(tabOrder, id, to);
    if (!next) return;
    saveBuiltins(next.builtins);
    if (next.move) {
      pinError = "";
      enqueueDashboardPin({
        op: "move",
        ref: next.move.ref,
        to: next.move.to,
        href: workspaceHref("/watch"),
      }).catch(() => {
        pinError = "Couldn't save the new order. Try again.";
      });
    }
    // Watch opens on the first tab; keep showing the one that moved.
    if (current === "dashboard" && selectedReport)
      selectTab("dashboard", selectedReport.id);
    else if (current) selectTab(current);
  }

  const viewRef = (key) => `view:${key}`;
  const VIEW_CHOICES = BUILTIN_VIEWS.map((view) => ({
    id: viewRef(view.key),
    ref: viewRef(view.key),
    title: view.label,
  }));
  const viewTab = (key, pinned) => ({
    key,
    label: builtinLabel(key),
    badge: key === "loops" ? loopAttention : 0,
    pinned,
    active: current === key,
    select: () => selectTab(key),
  });
  const reportTab = (report, pinned) => ({
    key: `dashboard:${report.id}`,
    label: report.title || "Dashboard",
    badge: 0,
    pinned,
    active: current === "dashboard" && selectedReport === report,
    select: () => selectTab("dashboard", report.id),
  });
  let tabs = $derived(
    [
      ...shownTabs.map((entry) =>
        entry.kind === "builtin"
          ? viewTab(entry.key, true)
          : reportTab(
              reports.find((report) => report.ref === entry.ref),
              true,
            ),
      ),
      (current === "loops" || current === "trends") && !currentPin
        ? viewTab(current, false)
        : null,
      extraReport ? reportTab(extraReport, false) : null,
    ].filter(Boolean),
  );

  let readerScope = $derived.by(() => {
    void $page.url;
    return readerScopeKey();
  });
  $effect(() => {
    builtinPins = readBuiltinPins(readerScope);
  });

  onMount(() => {
    builtinPins = readBuiltinPins(readerScopeKey());
    const onPurged = () => {
      builtinPins = readBuiltinPins(readerScopeKey());
    };
    window.addEventListener("anx:local-work-purged", onPurged);
    const stop = mountBrief();
    void loadDashboards();
    void loadPins();
    const clock = setInterval(() => (now = Date.now()), 30_000);
    return () => {
      window.removeEventListener("anx:local-work-purged", onPurged);
      clearInterval(clock);
      stop();
    };
  });

  usePageTitle(() => "Watch · Agent Nexus");
</script>

{#snippet initiativeDetails(row)}
  <InitiativeDetails
    initiative={row.source.initiative}
    href={row.href}
    childHref={childInitiativeHref}
    {now}
  />
{/snippet}

{#snippet loopDetails(row)}
  {@const initiative = row.source.initiative}
  {#if initiative.loop}
    <LoopCard
      ref={initiative.ref}
      title={initiative.title}
      href={row.href}
      loop={initiative.loop}
      {now}
    />
  {:else}
    {@render initiativeDetails(row)}
  {/if}
{/snippet}

<WorkspacePageShell>
  <div data-watch-header>
    <PageHeader title="Watch">
      {#snippet subtitle()}
        <p class="flex flex-wrap items-center gap-x-1.5" data-watch-summary>
          {#if brief && current === "loops"}
            <span class="text-tertiary" data-source="computed:generated_at"
              >{freshnessLabel(brief.asOf, now)}</span
            >
          {/if}
          {#if refreshing && current === "loops"}
            <span
              class="inline-block h-3 w-3 animate-spin rounded-full border-2 border-hairline border-t-secondary align-middle"
              role="status"
              aria-label="Updating"
            ></span>
          {/if}
        </p>
      {/snippet}
      {#snippet actions()}
        {#if current === "trends"}{@render rangeToggle()}{/if}
      {/snippet}
    </PageHeader>
    {#if tabs.length}<WatchTabs {tabs} trailing={morePicker} />{/if}
  </div>

  {#if failed && brief && current === "loops"}
    <Callout tone="warn">
      Couldn't refresh. Showing data from {staleAge}.
      {#snippet actions()}
        <Button
          variant="secondary"
          size="compact"
          onclick={() => refreshBrief()}>Retry</Button
        >
      {/snippet}
    </Callout>
  {/if}
  {#if pinError || pinAttention}<p
      class="text-sm text-danger-text"
      role="alert"
      data-watch-pin-error
    >
      {pinError ||
        pinAttention.failure?.message ||
        "Couldn't save your pin change. It's kept in your unsent work."}
    </p>{/if}
  {#if pinsReadFailed && (current === "dashboard" || !tab)}
    <Callout tone="warn">
      Couldn't read your pinned tabs, so some may be missing here. Pinning still
      works.
      {#snippet actions()}
        <button
          type="button"
          class="text-sm font-medium text-accent-text hover:underline"
          onclick={() => void loadPins()}
          data-watch-pins-retry>Retry reading pins</button
        >
      {/snippet}
    </Callout>
  {/if}

  {#if current === "loops" || current === "trends"}
    <WatchTabControls
      pinned={Boolean(currentPin)}
      index={currentPin ? tabOrder.indexOf(currentPin) : -1}
      count={tabOrder.length}
      onpin={() => pinView(current)}
      onunpin={() => unpinView(current)}
      onmove={(to) => moveTab(current, to)}
    />
  {/if}

  {#if current === "dashboard"}
    {#if selectedReport}
      <section class="min-w-0 space-y-2" data-watch-dashboard>
        <WatchTabControls
          pinned={Boolean(
            selectedReport.ref && pinnedRefs.includes(selectedReport.ref),
          )}
          index={currentPin ? tabOrder.indexOf(currentPin) : -1}
          count={tabOrder.length}
          onpin={() => pinDashboard(selectedReport.ref)}
          onunpin={() => unpinDashboard(selectedReport.ref)}
          onmove={(to) => moveTab(selectedReport.ref, to)}
        >
          <a
            class="text-sm text-accent-text hover:underline"
            href={workspaceHref(
              `/docs/${encodeURIComponent(selectedReport.segment)}`,
            )}>Open document</a
          >
        </WatchTabControls>
        <VisualReport
          compact
          report={selectedReport.report}
          documentTitle={selectedReport.title || ""}
          documentId={selectedReport.id}
          revisionRef={selectedReport.revision_ref ?? ""}
        />
      </section>
    {:else if dashboards}
      <EmptyState icon="doc" text="That dashboard isn't available." />
    {:else if dashboardsFailed}
      <Callout tone="warn">
        Couldn't load dashboards. Loops and Trends are unaffected.
        {#snippet actions()}
          <Button
            variant="secondary"
            size="compact"
            onclick={() => loadDashboards()}>Retry</Button
          >
        {/snippet}
      </Callout>
    {:else}
      <SkeletonList rows={4} />
    {/if}
  {:else if current === "trends"}
    <TrendsView
      days={trendDays}
      links={{
        decide: workspaceHref("/inbox"),
        initiatives: workspaceHref("/initiatives"),
        loops: workspaceHref("/watch?tab=loops"),
      }}
    />
  {:else if current === "loops"}
    {#if !brief && failed}
      <Callout tone="danger">
        Couldn't load loops. Your work is safe; try again in a moment.
        {#snippet actions()}
          <Button
            variant="secondary"
            size="compact"
            onclick={() => refreshBrief()}>Retry</Button
          >
        {/snippet}
      </Callout>
    {:else if !brief}
      <SkeletonList rows={6} />
    {:else if !loopRows}
      <div data-watch-loops-empty>
        <EmptyState icon="run" text="No loops yet." centered>
          {#snippet action()}
            <p class="max-w-md text-xs">
              A loop is an initiative that runs on a cadence. Record each run
              with <code>anx work receipt</code> and it shows up here.
            </p>
          {/snippet}
        </EmptyState>
      </div>
    {:else}
      <CollectionTable
        collection={loopCollection}
        view={layout}
        folded={["done"]}
        label="loops"
        details={loopDetails}
        actions={loopActions}
      />
    {/if}
  {:else if !pinsKnown || (tabOrder.length && !dashboards && !dashboardsFailed)}
    <SkeletonList rows={4} />
  {:else}
    <WatchStarter
      {reports}
      loaded={Boolean(dashboards)}
      failed={dashboardsFailed}
      suggestedRefs={defaultRefs}
      hasMore={Boolean(dashboards?.has_more)}
      loading={loadingMore}
      onload={() => void loadMoreReports()}
      onretry={() => loadDashboards()}
      onpin={pinDashboard}
      onpinview={pinView}
      href={(report) =>
        workspaceHref(
          `/watch?tab=dashboard&dashboard=${encodeURIComponent(report.id)}`,
        )}
      viewHref={(key) => workspaceHref(`/watch?tab=${key}`)}
    />
  {/if}
</WorkspacePageShell>

{#snippet loopActions()}
  {@render layoutToggle([
    ["list", "List"],
    ["board", "Board"],
  ])}
{/snippet}

{#snippet rangeToggle()}
  <WatchToggle
    label="Period"
    group={{ "data-watch-trend-range": "" }}
    value={trendDays}
    options={TREND_RANGES.map((days) => ({
      key: days,
      text: `${days}d`,
      ariaLabel: `${days}d — last ${days} days`,
      attrs: { "data-watch-trend-days": days },
    }))}
    onSelect={(days) => navigate({ range: days === 30 ? "" : `${days}d` })}
  />
{/snippet}

{#snippet layoutToggle(options)}
  <WatchToggle
    label="Layout"
    group={{ "data-watch-view-toggle": "" }}
    value={layout}
    options={options.map(([key, text]) => ({
      key,
      text,
      attrs: { "data-watch-view": key },
    }))}
    onSelect={(key) =>
      navigate({ tab: current || "loops", ...layoutPatch(key) })}
  />
{/snippet}

{#snippet morePicker()}
  <!-- Built-in views ride in the same menu as `view:` entries. -->
  <DashboardPicker
    reports={[...VIEW_CHOICES, ...reports]}
    selected={current === "dashboard"
      ? selectedReport
      : VIEW_CHOICES.find((entry) => entry.id === `view:${current}`) || null}
    pinnedRefs={[...pinnedRefs, ...Object.keys(builtinPins).map(viewRef)]}
    triggerLabel="More dashboards"
    pinLabel="Pin as tab"
    unpinLabel="Unpin tab"
    hasMore={Boolean(dashboards?.has_more)}
    loading={loadingMore}
    onload={() => void loadMoreReports()}
    onselect={(id) =>
      id?.startsWith("view:")
        ? selectTab(id.slice(5))
        : selectTab("dashboard", id || reports[0]?.id)}
    onpin={(ref) =>
      ref?.startsWith("view:")
        ? pinView(ref.slice(5))
        : ref
          ? pinDashboard(ref)
          : current === "dashboard"
            ? unpinDashboard(selectedReport?.ref)
            : unpinView(current)}
  />
{/snippet}
