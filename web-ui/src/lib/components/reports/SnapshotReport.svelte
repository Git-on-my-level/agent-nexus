<script>
  import { onMount, tick } from "svelte";
  import { fromAction } from "svelte/attachments";
  import { revealInRow } from "$lib/actions/revealInRow.js";
  import { scrollEdges } from "$lib/actions/scrollEdges.js";
  import Icon from "$lib/components/ui/Icon.svelte";
  import { provideReportFocus } from "$lib/reportFocus.svelte.js";
  import {
    reportDeepLink,
    revealPanel,
    switchesShowing,
  } from "$lib/reportDeepLink.js";
  import { commonSnapshotProvenance } from "$lib/reportSources.js";
  import DataPanel from "./DataPanel.svelte";
  import { PANEL_FIT_WIDTH } from "./panelFit.js";
  import {
    createAutoGrid,
    gridPlacement,
    layoutPanelIds,
    layoutHasVisiblePanels,
  } from "./reportLayout.js";

  /**
   * `pinEntity` starts with that entity pinned. Without the prop, the page's
   * `?entity=` applies. `#panel_id` scrolls to a panel when the report opens.
   */
  let { report, now = Date.now(), pinEntity = undefined } = $props();
  const deepLink = reportDeepLink();
  let root = $state();
  const reportFocus = provideReportFocus();
  let lastFocusReport = null;
  $effect(() => {
    const current = report;
    if (lastFocusReport && lastFocusReport !== current) {
      reportFocus.clearPinEntity();
    }
    lastFocusReport = current;
  });
  // Runs after the reset above, so a host can change both props together.
  $effect(() => {
    const entity = pinEntity ?? deepLink.entity;
    if (entity) reportFocus.pinEntity(entity);
  });
  let switchOverrides = $state.raw({ forReport: null, byId: {} });
  onMount(async () => {
    if (!report.panels.some((panel) => panel.id === deepLink.panelId)) return;
    const byId = switchesShowing(report.layout, deepLink.panelId);
    if (byId) switchOverrides = { forReport: report, byId };
    await tick();
    revealPanel(root, deepLink.panelId);
  });
  let panels = $derived(
    new Map(report.panels.map((panel) => [panel.id, panel])),
  );
  let placed = $derived(layoutPanelIds(report.layout));
  const autoGrid = createAutoGrid();
  let remainder = $derived(
    autoGrid(report.panels.filter((panel) => !placed.has(panel.id))),
  );
  let sharedProvenance = $derived(
    commonSnapshotProvenance(report.panels, now, report.sources),
  );

  function activeSwitchItem(node) {
    const items = node.items ?? [];
    const chosenId =
      (switchOverrides.forReport === report
        ? switchOverrides.byId[node.id]
        : undefined) ?? node.default;
    return items.find((item) => item.id === chosenId) ?? items[0] ?? null;
  }

  function selectSwitch(switchId, itemId) {
    const prev =
      switchOverrides.forReport === report ? switchOverrides.byId : {};
    switchOverrides = {
      forReport: report,
      byId: { ...prev, [switchId]: itemId },
    };
  }
</script>

{#snippet panelGrid(node, sliceLast, children, grid = gridPlacement(node, children, panels))}
  <div
    class={["placement", { authored: grid.authored }]}
    style:--minimum={PANEL_FIT_WIDTH[grid.tier] + "px"}
    style:--columns={grid.columns}
  >
    {#each grid.cells as cell, i}
      <div class={[cell.spanClass, { full: cell.full }]}>
        {@render layout(children[i], sliceLast)}
      </div>
    {/each}
  </div>
{/snippet}

{#snippet switches(node, active, buttonClass)}
  {#each node.items ?? [] as item}
    <button
      type="button"
      role="tab"
      class={[buttonClass, { selected: active?.id === item.id }]}
      aria-selected={active?.id === item.id}
      {@attach fromAction(revealInRow, () => active?.id === item.id)}
      onclick={() => selectSwitch(node.id, item.id)}
    >
      {item.label}
    </button>
  {/each}
{/snippet}

{#snippet switchLayout(node, active, sliceLast)}
  {#if node.type === "switch"}
    <div class="report-switch" data-report-switch={node.id}>
      <div class="report-switch-bar">
        {#if node.label}
          <span class="report-switch-label">{node.label}</span>
        {/if}
        <div
          class="report-switch-group"
          {@attach fromAction(scrollEdges)}
          role="tablist"
          aria-label={node.label ?? node.id}
        >
          {@render switches(node, active, "report-switch-btn")}
        </div>
      </div>
      <div class="report-switch-panel" role="tabpanel">
        {#each active?.children ?? node.children ?? [] as child}
          {@render layout(child, active?.slice_last ?? sliceLast)}
        {/each}
      </div>
    </div>
  {:else}
    <div class="report-tabs" data-report-tabs={node.id}>
      <div
        class="report-tabs-bar"
        {@attach fromAction(scrollEdges)}
        role="tablist"
        aria-label={node.id}
      >
        {@render switches(node, active, "report-tab-btn")}
      </div>
      <div class="report-tabs-panel" role="tabpanel">
        {#each active?.children ?? [] as child}
          {@render layout(child, sliceLast)}
        {/each}
      </div>
    </div>
  {/if}
{/snippet}

{#snippet layout(node, sliceLast = null)}
  {#if node.type === "panel"}
    {#if panels.has(node.panel_id)}
      <DataPanel
        panel={panels.get(node.panel_id)}
        {now}
        sources={report.sources}
        {sliceLast}
        {sharedProvenance}
      />
    {/if}
  {:else if node.type === "grid"}
    {@render panelGrid(
      node,
      sliceLast,
      node.children.filter((child) => layoutHasVisiblePanels(child, panels)),
    )}
  {:else if node.type === "disclosure"}
    <details class="report-disclosure" open={node.open}>
      <summary>{node.title}</summary>
      {#each node.children as child}{@render layout(child, sliceLast)}{/each}
    </details>
  {:else if node.type === "fold"}
    <details
      class="report-fold"
      data-report-fold={node.label}
      data-tone={node.tone ?? ""}
      open={Boolean(node.open)}
    >
      <summary class="report-fold-summary">
        <Icon name="chevR" class="report-fold-chevron" />
        <span class="report-fold-heading">
          <span class="report-fold-label">{node.label}</span>
          {#if node.description}
            <span class="report-fold-description">{node.description}</span>
          {/if}
        </span>
        {#if node.badge}
          <span class="report-fold-badge" data-tone={node.tone ?? "info"}
            >{node.badge}</span
          >
        {/if}
      </summary>
      <div class="report-fold-body">
        {#each node.children as child}{@render layout(child, sliceLast)}{/each}
      </div>
    </details>
  {:else if node.type === "switch" || node.type === "tabs"}
    {@render switchLayout(node, activeSwitchItem(node), sliceLast)}
  {:else}
    <section>
      {#if node.title}<h3>{node.title}</h3>{/if}
      {#if node.description}<p class="report-note">{node.description}</p>{/if}
      {#each node.children as child}{@render layout(child, sliceLast)}{/each}
    </section>
  {/if}
{/snippet}

<svelte:window
  onkeydown={(event) => {
    if (event.key === "Escape" && reportFocus.pinnedEntity)
      reportFocus.clearPinEntity();
  }}
/>

<section aria-label="Snapshot report" bind:this={root}>
  {#if reportFocus.pinnedEntity}
    {@const pinnedColor = reportFocus.colorFor(reportFocus.pinnedEntity)}
    <div class="report-pinned-bar" role="status" aria-live="polite">
      <span
        class="report-pinned-chip"
        style:--entity-color={pinnedColor || undefined}
      >
        {#if pinnedColor}
          <span
            class="report-pinned-dot"
            style:background={pinnedColor}
            aria-hidden="true"
          ></span>
        {/if}
        <span class="report-pinned-label"
          >Pinned: <strong>{reportFocus.pinnedEntity}</strong></span
        >
        <button
          type="button"
          class="report-pinned-clear"
          aria-label={`Clear pinned ${reportFocus.pinnedEntity}`}
          onclick={() => reportFocus.clearPinEntity()}
        >
          × Clear
        </button>
      </span>
    </div>
  {/if}
  {#if report.title || report.summary || sharedProvenance}
    <header class="report-head">
      {#if report.title}<h2>{report.title}</h2>{/if}
      {#if report.summary}<p>{report.summary}</p>{/if}
      {#if sharedProvenance}
        <p class="report-provenance" data-report-provenance>
          {sharedProvenance}
        </p>
      {/if}
    </header>
  {/if}
  {#if report.layout}{@render layout(report.layout)}{/if}
  {#if remainder.children.length}{@render layout(remainder)}{/if}
  {#if !report.panels.length}<p class="report-note">No panels available</p>{/if}
</section>

<style>
  section {
    container-type: inline-size;
  }
  section,
  .placement,
  .report-switch,
  .report-switch-panel,
  .report-tabs,
  .report-tabs-panel,
  .report-fold-body {
    display: grid;
    gap: var(--space-10);
    min-width: 0;
    overflow-wrap: anywhere;
    grid-template-columns: minmax(0, 1fr);
  }
  .placement {
    grid-template-columns: repeat(
      auto-fit,
      minmax(
        min(
          100%,
          max(var(--minimum), calc((100% + 12px) / var(--columns) - 12px))
        ),
        1fr
      )
    );
  }
  .placement > div {
    min-width: 0;
  }
  .full {
    grid-column: 1 / -1;
  }
  .authored {
    grid-template-columns: minmax(0, 1fr);
  }
  .report-head {
    display: grid;
    gap: var(--space-4);
    margin-bottom: var(--space-4);
  }
  .report-pinned-bar {
    position: sticky;
    top: var(--space-8, 8px);
    z-index: 6;
    display: flex;
    justify-content: flex-start;
    pointer-events: none;
  }
  .report-pinned-chip {
    pointer-events: auto;
    display: inline-flex;
    align-items: center;
    gap: var(--space-6, 6px);
    max-width: 100%;
    padding: 4px 6px 4px 10px;
    border: 1px solid
      color-mix(in srgb, var(--entity-color, var(--accent)) 55%, var(--border-default));
    border-radius: var(--radius-full, 999px);
    background: color-mix(
      in srgb,
      var(--bg-elevated) 92%,
      var(--entity-color, var(--accent)) 8%
    );
    box-shadow: var(--shadow-xs, 0 2px 8px rgb(0 0 0 / 0.18));
    font-size: var(--text-xs);
    color: var(--text-primary);
  }
  .report-pinned-dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
  }
  .report-pinned-label {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-secondary);
  }
  .report-pinned-label strong {
    font-weight: var(--weight-semibold);
    color: var(--text-primary);
  }
  .report-pinned-clear {
    flex: none;
    padding: 2px 8px;
    border: 0;
    border-radius: var(--radius-full, 999px);
    background: var(--bg-sunken);
    color: var(--text-secondary);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    cursor: pointer;
    transition:
      background-color var(--dur-1, 120ms),
      color var(--dur-1, 120ms);
  }
  .report-pinned-clear:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .report-pinned-clear:focus-visible {
    outline: 2px solid var(--entity-color, var(--accent));
    outline-offset: 1px;
  }
  h2 {
    font-size: var(--text-xl);
    font-weight: var(--weight-semibold);
    line-height: var(--leading-tight);
    letter-spacing: var(--tracking-tight);
    color: var(--text-primary);
  }
  .report-head p {
    max-width: var(--measure);
    font-size: var(--text-md);
    line-height: var(--leading-prose);
    color: var(--text-secondary);
  }
  .report-head p.report-provenance {
    max-width: none;
    font-size: var(--text-xs);
    line-height: var(--leading-snug);
    color: var(--text-tertiary);
  }
  .report-tabs-bar {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-4);
    border-bottom: 1px solid var(--border-subtle);
  }
  .report-tab-btn {
    position: relative;
    padding: var(--space-6) var(--space-10);
    border: 0;
    background: transparent;
    color: var(--text-secondary);
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    cursor: pointer;
    transition: color var(--dur-2);
  }
  .report-tab-btn:hover {
    color: var(--text-primary);
  }
  .report-tab-btn.selected {
    color: var(--text-primary);
  }
  .report-tab-btn.selected::after {
    content: "";
    position: absolute;
    left: var(--space-8);
    right: var(--space-8);
    bottom: -1px;
    height: 2px;
    border-radius: var(--radius-full);
    background: var(--accent);
  }
  h3 {
    margin-top: var(--space-8);
    font-size: var(--text-md);
    font-weight: var(--weight-semibold);
    color: var(--text-primary);
  }
  .report-note {
    font-size: var(--text-sm);
    color: var(--text-secondary);
  }
  .report-disclosure > summary {
    padding: var(--space-6) 0;
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    color: var(--text-secondary);
    cursor: pointer;
  }
  .report-disclosure > summary:hover {
    color: var(--text-primary);
  }
  .report-switch-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-8);
  }
  .report-switch-label {
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    color: var(--text-secondary);
  }
  .report-switch-group {
    display: inline-flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    padding: var(--space-2);
    border-radius: var(--radius-md);
    background: var(--bg-sunken);
  }
  .report-switch-btn {
    min-height: var(--control-sm);
    padding: 0 var(--space-10);
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    cursor: pointer;
    transition:
      background-color var(--dur-2),
      color var(--dur-2);
  }
  .report-switch-btn:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .report-switch-btn.selected {
    background: var(--bg-elevated);
    color: var(--text-primary);
    /* The ring separates the tab from the track in dark, where both are close. */
    box-shadow:
      var(--shadow-xs),
      0 0 0 1px var(--border-default);
  }
  .report-fold {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    overflow: hidden;
  }
  .report-fold-summary {
    display: flex;
    align-items: center;
    gap: var(--space-10);
    padding: var(--space-10) var(--space-14);
    background: var(--bg-rail);
    cursor: pointer;
    list-style: none;
    user-select: none;
    transition: background-color var(--dur-2);
  }
  .report-fold-summary::-webkit-details-marker {
    display: none;
  }
  .report-fold-summary:hover {
    background: var(--panel-hover);
  }
  .report-fold-summary:focus-visible {
    outline-offset: -2px;
    border-radius: var(--radius-lg);
  }
  .report-fold[open] > .report-fold-summary {
    border-bottom: 1px solid var(--border-subtle);
  }
  .report-fold-summary > :global(.report-fold-chevron) {
    color: var(--text-tertiary);
    transition: transform var(--dur-2) var(--ease-out);
  }
  .report-fold[open]
    > .report-fold-summary
    > :global(.report-fold-chevron) {
    transform: rotate(90deg);
  }
  .report-fold-heading {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: var(--space-2) var(--space-8);
    flex: 1 1 auto;
    min-width: 0;
  }
  .report-fold-label {
    font-size: var(--text-md);
    font-weight: var(--weight-medium);
    color: var(--text-primary);
  }
  .report-fold-description {
    font-size: var(--text-xs);
    color: var(--text-secondary);
  }
  .report-fold-badge {
    --fold-tone: var(--ws-2);
    flex: none;
    padding: var(--space-2) var(--space-8);
    border-radius: var(--radius-full);
    background: color-mix(in srgb, var(--fold-tone) 12%, transparent);
    color: var(--fold-tone);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    line-height: 16px;
    white-space: nowrap;
  }
  .report-fold-badge[data-tone="positive"] {
    --fold-tone: var(--status-ok);
  }
  .report-fold-badge[data-tone="warning"] {
    --fold-tone: var(--status-warn);
  }
  .report-fold-badge[data-tone="danger"] {
    --fold-tone: var(--status-danger);
  }
  .report-fold-body {
    padding: var(--space-12);
  }
  @media (max-width: 640px) {
    .report-head {
      gap: var(--space-2);
      margin-bottom: 0;
    }
    h2 {
      font-size: var(--text-lg);
    }
    .report-head p {
      font-size: var(--text-sm);
      line-height: var(--leading-snug);
    }
    /* One thumb-scrolled row each, however many choices there are. */
    .report-switch-bar {
      flex-wrap: nowrap;
      min-width: 0;
    }
    .report-switch-label {
      flex: none;
    }
    .report-switch-group,
    .report-tabs-bar {
      flex-wrap: nowrap;
      min-width: 0;
      overflow-x: auto;
      overscroll-behavior-x: contain;
      scrollbar-width: none;
      -webkit-overflow-scrolling: touch;
    }
    .report-switch-group:global([data-more-right]),
    .report-tabs-bar:global([data-more-right]) {
      -webkit-mask-image: linear-gradient(to left, transparent, #000 28px);
      mask-image: linear-gradient(to left, transparent, #000 28px);
    }
    .report-switch-group::-webkit-scrollbar,
    .report-tabs-bar::-webkit-scrollbar {
      display: none;
    }
    .report-switch-btn,
    .report-tab-btn {
      flex: none;
      min-height: 38px;
      white-space: nowrap;
    }
    .report-switch-btn {
      padding: 0 var(--space-12);
      font-size: var(--text-sm);
    }
    /* A scrolling row clips below its border, so the underline sits on it. */
    .report-tab-btn.selected::after {
      bottom: 0;
    }
    .report-fold-summary {
      min-height: 44px;
      padding: var(--space-8) var(--space-12);
    }
    .report-fold-body {
      padding: var(--space-8);
    }
  }
  @container (min-width: 761px) {
    .authored {
      grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
    }
    .layout-span-2 {
      grid-column: span 2;
    }
    .layout-span-3 {
      grid-column: span 3;
    }
    .layout-span-4 {
      grid-column: span 4;
    }
  }
</style>
