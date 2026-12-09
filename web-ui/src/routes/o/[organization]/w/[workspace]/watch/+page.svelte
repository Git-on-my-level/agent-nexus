<script>
  /**
   * Watch: where things stand, at a glance. Read-only — every action lives in
   * Decide, and the header links there when something is waiting.
   *
   * Tabs, left to right: Initiatives (where Watch lands), Loops, Trends,
   * then the reader's pinned dashboards and any dashboard opened from "More
   * dashboards". The first two are built from the brief; Trends reads
   * `watch_trends.v1` (change over time, which no other view shows);
   * dashboards are report documents.
   * Initiatives and Loops share one row layout (`CollectionTable`), so every
   * tab reads the same way. Initiatives also lay out as the swimlane board
   * (`?view=lanes`), with the Ungrouped tray and the budget chip.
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
  import {
    attentionCount,
    collectionFromLoops,
    collectionFromDailyDigest,
  } from "$lib/collection.js";
  import { decisionIndex, overTargetAsk } from "$lib/watchRollup.js";
  import {
    attentionLink,
    recentChanges,
    sectionCounts,
    watchRows,
    watchSummary,
  } from "$lib/watchList.js";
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
  import SwimlaneBoard from "$lib/components/work/SwimlaneBoard.svelte";
  import InitiativeChanges from "$lib/components/watch/InitiativeChanges.svelte";
  import InitiativeDetails from "$lib/components/watch/InitiativeDetails.svelte";
  import InitiativeRollupList from "$lib/components/watch/InitiativeRollupList.svelte";
  import LoopCard from "$lib/components/loops/LoopCard.svelte";
  import CollectionTable from "$lib/components/collection/CollectionTable.svelte";
  import TrendsView from "$lib/components/watch/TrendsView.svelte";
  import WatchTabs from "$lib/components/watch/WatchTabs.svelte";
  import WatchToggle from "$lib/components/watch/WatchToggle.svelte";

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

  // ?tab= and ?view=; see watchView for the links that still land.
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
      tab: next === "initiatives" ? "" : next,
      dashboard: next === "dashboard" ? dashboard : "",
      view: "",
      range: next === "trends" ? params.get("range") || "" : "",
    });
  }

  let staleAge = $derived(formatAgo($store.updatedAt, now) || "earlier");

  let initiatives = $derived(brief?.initiatives ?? []);
  // Top-level initiatives with their children rolled in, each in its
  // section; loops and children are not rows of their own.
  let rollup = $derived(watchRows(initiatives, now));
  let summary = $derived(
    watchSummary(rollup, { truncated: Boolean(brief?.truncated?.initiatives) }),
  );
  let digestCollection = $derived(
    collectionFromDailyDigest(brief?.dailyDigest, { href: initiativeHref }),
  );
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
  let initiativeAttention = $derived(sectionCounts(rollup).needs_you);
  let countAsk = $derived(overTargetAsk(brief?.overTarget, brief?.decisions));
  let loopAttention = $derived(attentionCount(loopCollection));

  // Dashboards: each of the reader's pins is a tab; any other opens as a tab
  // from the "More dashboards" menu. Pins are per person; with none, core
  // answers with the workspace default (`source: "workspace_default"`). That
  // default is no longer a standing tab — it repeated Initiatives, Loops and
  // Decide, and Trends now holds the place — but `?tab=dashboard` still opens
  // it, as a tab that is not the reader's pin to unpin or count.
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
  let pinnedReport = $derived(pinnedReports[0] ?? null);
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
    tab === "dashboard" &&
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
      offerPins(await coreClient.getDashboardPins(), at);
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
    void editPin("remove", ref);
  }

  let tabs = $derived(
    [
      {
        key: "initiatives",
        label: "Initiatives",
        badge: initiativeAttention,
        active: tab === "initiatives",
        select: () => selectTab("initiatives"),
      },
      loopRows || tab === "loops"
        ? {
            key: "loops",
            label: "Loops",
            badge: loopAttention,
            active: tab === "loops",
            select: () => selectTab("loops"),
          }
        : null,
      {
        key: "trends",
        label: "Trends",
        badge: 0,
        active: tab === "trends",
        select: () => selectTab("trends"),
      },
      ...pinnedReports.map((report) => ({
        key: `dashboard:${report.id}`,
        label: report.title || "Dashboard",
        badge: 0,
        pinned: pinnedRefs.includes(report.ref),
        active: tab === "dashboard" && selectedReport === report,
        select: () => selectTab("dashboard", report.id),
      })),
      extraReport
        ? {
            key: `dashboard:${extraReport.id}`,
            label: extraReport.title || "Dashboard",
            badge: 0,
            active: true,
            select: () => selectTab("dashboard", extraReport.id),
          }
        : null,
    ].filter(Boolean),
  );

  onMount(() => {
    const stop = mountBrief();
    void loadDashboards();
    void loadPins();
    const clock = setInterval(() => (now = Date.now()), 30_000);
    return () => {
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
          <!-- The board prints its own inventory line beside the budget. -->
          {#if brief && tab === "initiatives" && layout === "list"}
            {#each summary as part (part.key)}<span
                data-source="computed:{part.field}"
                data-watch-count={part.key}>{part.text}</span
              ><span aria-hidden="true" class="text-tertiary">{" · "}</span
              >{/each}
          {/if}
          {#if brief}
            <span class="text-tertiary" data-source="computed:generated_at"
              >{freshnessLabel(brief.asOf, now)}</span
            >
          {/if}
          {#if refreshing}
            <span
              class="inline-block h-3 w-3 animate-spin rounded-full border-2 border-hairline border-t-secondary align-middle"
              role="status"
              aria-label="Updating"
            ></span>
          {/if}
        </p>
      {/snippet}
      {#snippet actions()}
        {#if tab === "initiatives"}{@render initiativeActions()}{/if}
        {#if tab === "trends"}{@render rangeToggle()}{/if}
      {/snippet}
    </PageHeader>
    <WatchTabs {tabs} trailing={reports.length ? morePicker : undefined} />
  </div>

  <!-- The lanes say this themselves, beside the board. -->
  {#if failed && brief && layout !== "lanes"}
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
  {#if tab === "dashboard" && pinsReadFailed}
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

  {#if tab === "dashboard"}
    {#if selectedReport}
      <section class="min-w-0 space-y-2" data-watch-dashboard>
        <div class="flex items-center justify-end gap-3">
          {#if selectedReport.ref && pinnedRefs.includes(selectedReport.ref)}
            <Button
              variant="secondary"
              size="compact"
              onclick={() => unpinDashboard(selectedReport.ref)}
              >Unpin tab</Button
            >
          {:else if selectedReport.ref}
            <Button
              variant="secondary"
              size="compact"
              onclick={() => pinDashboard(selectedReport.ref)}
              >Pin as tab</Button
            >
          {/if}
          <a
            class="text-sm text-accent-text hover:underline"
            href={workspaceHref(
              `/docs/${encodeURIComponent(selectedReport.segment)}`,
            )}>Open document</a
          >
        </div>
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
        Couldn't load dashboards. Initiatives and loops are unaffected.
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
  {:else if tab === "trends"}
    <TrendsView
      days={trendDays}
      links={{
        decide: workspaceHref("/inbox"),
        initiatives: workspaceHref("/watch"),
        loops: workspaceHref("/watch?tab=loops"),
      }}
    />
  {:else if layout === "lanes"}
    <!-- The board reads the same brief and draws its own loading, error
         and empty states: Ungrouped cards can wait with no initiative yet. -->
    <SwimlaneBoard
      {workspaceHref}
      {now}
      boardHref={workspaceHref("/watch?view=lanes")}
      decideLink={false}
    />
  {:else if !brief && failed}
    <Callout tone="danger">
      Couldn't load Watch. Your work is safe; try again in a moment.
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
  {:else if tab === "loops"}
    {#if !loopRows}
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
  {:else if !rollup.length}
    <div data-watch-empty>
      <EmptyState icon="layers" text="No initiatives yet." centered>
        {#snippet action()}
          <p class="text-sm">
            Initiatives appear here once an agent or a person files one.
            <a
              class="text-accent-text hover:underline"
              href={workspaceHref("/initiatives/new")}>Create one</a
            >
          </p>
        {/snippet}
      </EmptyState>
    </div>
    <!-- The set can be empty because its last initiative was just retired,
         or trimmed to digest-only work; the week's changes still read. -->
    {#if recentChanges(brief.initiativeChanges, now).length}
      <InitiativeChanges
        changes={brief.initiativeChanges}
        {now}
        hrefFor={childInitiativeHref}
      />
    {/if}
    {@render digestHidden()}
  {:else}
    <InitiativeRollupList
      rows={rollup}
      {now}
      hrefFor={childInitiativeHref}
      {decideHref}
      attentionFor={attention}
      budget={brief.initiativeBudget}
      overTarget={brief.overTarget}
      overTargetHref={countAsk
        ? workspaceHref(`/inbox/${encodeURIComponent(countAsk.inboxItemId)}`)
        : ""}
      changes={brief.initiativeChanges}
      hidden={digestHidden}
      fyi={brief.fyi}
    />
  {/if}
  {#if tab === "initiatives" && brief && digestCollection.counts.digest && layout !== "list"}
    <section data-source="computed:daily_digest" aria-label="Daily digest">
      <h2 class="pg-section-head pg-section-label">
        Needs an owner's look<span class="pg-section-count"
          >({digestCollection.counts.digest})</span
        >
      </h2>
      <CollectionTable
        collection={digestCollection}
        filters={false}
        label="daily digest"
      />
    </section>
  {/if}
</WorkspacePageShell>

<!-- The list shows initiatives only; cards waiting for an owner read in
     Lanes, beside the Ungrouped tray. -->
{#snippet digestHidden()}
  {#if digestCollection.counts.digest}
    <a
      class="flex min-h-10 items-center justify-between gap-3 rounded-sm px-2 py-2 text-sm text-secondary hover:bg-hover hover:text-primary"
      href={workspaceHref("/watch?view=lanes")}
      data-watch-digest-hidden
      ><span
        ><span class="font-medium text-primary"
          >Cards awaiting an owner · <span data-source="computed:daily_digest"
            >{digestCollection.counts.digest}</span
          ></span
        > Not listed here</span
      ><span class="shrink-0 text-accent-text">Open in Lanes →</span></a
    >
  {/if}
{/snippet}

{#snippet initiativeActions()}
  {@render layoutToggle([
    ["list", "List"],
    ["lanes", "Lanes"],
  ])}
{/snippet}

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
    onSelect={(key) => navigate(layoutPatch(key))}
  />
{/snippet}

{#snippet morePicker()}
  <DashboardPicker
    {reports}
    selected={tab === "dashboard" ? selectedReport : null}
    {pinnedRefs}
    triggerLabel="More dashboards"
    pinLabel="Pin as tab"
    unpinLabel="Unpin tab"
    hasMore={Boolean(dashboards?.has_more)}
    loading={loadingMore}
    onload={() => void loadMoreReports()}
    onselect={(id) => selectTab("dashboard", id || reports[0]?.id)}
    onpin={(ref) =>
      ref ? pinDashboard(ref) : unpinDashboard(selectedReport?.ref)}
  />
{/snippet}
