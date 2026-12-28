<script>
  import DataPanel from "./DataPanel.svelte";
  import { PANEL_FIT_WIDTH } from "./panelFit.js";
  import {
    createAutoGrid,
    gridPlacement,
    layoutPanelIds,
    layoutHasVisiblePanels,
  } from "./reportLayout.js";

  let { report, now = Date.now() } = $props();
  let switchOverrides = $state.raw({ forReport: null, byId: {} });
  let panels = $derived(
    new Map(report.panels.map((panel) => [panel.id, panel])),
  );
  let placed = $derived(layoutPanelIds(report.layout));
  const autoGrid = createAutoGrid();
  let remainder = $derived(
    autoGrid(report.panels.filter((panel) => !placed.has(panel.id))),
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

{#snippet layout(node, sliceLast = null)}
  {#if node.type === "panel"}
    {@const panel = panels.get(node.panel_id)}
    {#if panel}<DataPanel {panel} {now} sources={report.sources} {sliceLast} />{/if}
  {:else if node.type === "grid"}
    {@const children = node.children.filter((child) =>
      layoutHasVisiblePanels(child, panels),
    )}
    {@const grid = gridPlacement(node, children, panels)}
    <div
      class="placement"
      class:authored={grid.authored}
      style:--minimum={PANEL_FIT_WIDTH[grid.tier] + "px"}
      style:--columns={grid.columns}
    >
      {#each children as child, i}
        {@const cell = grid.cells[i]}
        <div class={cell.spanClass} class:full={cell.full}>
          {@render layout(child, sliceLast)}
        </div>
      {/each}
    </div>
  {:else if node.type === "disclosure"}
    <details open={node.open}>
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
        <span class="report-fold-chevron" aria-hidden="true">▸</span>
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
  {:else if node.type === "switch"}
    {@const active = activeSwitchItem(node)}
    {@const nextSlice = active?.slice_last ?? sliceLast}
    {@const branch = active?.children ?? node.children ?? []}
    <div class="report-switch" data-report-switch={node.id}>
      <div class="report-switch-bar">
        {#if node.label}
          <span class="report-switch-label">{node.label}</span>
        {/if}
        <div
          class="report-switch-group"
          role="tablist"
          aria-label={node.label ?? node.id}
        >
          {#each node.items ?? [] as item}
            {@const isSelected = active?.id === item.id}
            <button
              type="button"
              role="tab"
              class="report-switch-btn"
              class:selected={isSelected}
              aria-selected={isSelected}
              onclick={() => selectSwitch(node.id, item.id)}
            >
              {item.label}
            </button>
          {/each}
        </div>
      </div>
      <div class="report-switch-panel" role="tabpanel">
        {#each branch as child}{@render layout(child, nextSlice)}{/each}
      </div>
    </div>
  {:else if node.type === "tabs"}
    <!-- Keep every view readable in the static snapshot. -->
    {#each node.items as item}
      <section>
        <h3>{item.label}</h3>
        {#each item.children as child}{@render layout(child, sliceLast)}{/each}
      </section>
    {/each}
  {:else}
    <section>
      {#if node.title}<h3>{node.title}</h3>{/if}
      {#if node.description}<p>{node.description}</p>{/if}
      {#each node.children as child}{@render layout(child, sliceLast)}{/each}
    </section>
  {/if}
{/snippet}

<section aria-label="Snapshot report">
  {#if report.title}<h2 class="text-xl font-semibold">{report.title}</h2>{/if}
  {#if report.summary}<p>{report.summary}</p>{/if}
  {#if report.layout}{@render layout(report.layout)}{/if}
  {#if remainder.children.length}{@render layout(remainder)}{/if}
  {#if !report.panels.length}<p>No panels available</p>{/if}
</section>

<style>
  section {
    container-type: inline-size;
  }
  section,
  .placement,
  .report-switch,
  .report-switch-panel,
  .report-fold-body {
    display: grid;
    gap: 12px;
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
  .report-switch-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .report-switch-label {
    font-size: 0.8125rem;
    font-weight: 500;
    color: var(--fg-muted, #6b7280);
  }
  .report-switch-group {
    display: inline-flex;
    flex-wrap: wrap;
    padding: 2px;
    border-radius: 8px;
    border: 1px solid var(--hairline, rgba(128, 128, 128, 0.25));
    background: var(--sunken, rgba(128, 128, 128, 0.08));
    gap: 2px;
  }
  .report-switch-btn {
    border: 0;
    background: transparent;
    color: var(--fg-muted, #6b7280);
    font-size: 0.8125rem;
    font-weight: 500;
    padding: 4px 10px;
    border-radius: 6px;
    cursor: pointer;
    line-height: 1.25rem;
  }
  .report-switch-btn.selected {
    background: var(--panel, #ffffff);
    color: var(--fg, inherit);
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
  }
  .report-fold {
    border: 1px solid var(--hairline, rgba(128, 128, 128, 0.25));
    border-radius: 8px;
    background: var(--panel, transparent);
  }
  .report-fold-summary {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 14px;
    cursor: pointer;
    list-style: none;
    user-select: none;
  }
  .report-fold-summary::-webkit-details-marker {
    display: none;
  }
  .report-fold-chevron {
    font-size: 0.75rem;
    color: var(--fg-muted, #6b7280);
    transition: transform 0.12s ease;
    display: inline-block;
  }
  .report-fold[open] > .report-fold-summary .report-fold-chevron {
    transform: rotate(90deg);
  }
  .report-fold-heading {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 8px;
    flex: 1 1 auto;
    min-width: 0;
  }
  .report-fold-label {
    font-weight: 500;
    font-size: 0.9375rem;
  }
  .report-fold-description {
    font-size: 0.8125rem;
    color: var(--fg-muted, #6b7280);
  }
  .report-fold-badge {
    display: inline-flex;
    align-items: center;
    padding: 0.125rem 0.5rem;
    border-radius: 9999px;
    font-size: 0.75rem;
    font-weight: 500;
    white-space: nowrap;
    background: color-mix(
      in srgb,
      var(--fold-tone, var(--status-info, #2563eb)) 14%,
      transparent
    );
    color: var(--fold-tone, var(--status-info, #2563eb));
  }
  .report-fold-badge[data-tone="info"] {
    --fold-tone: var(--status-info, #2563eb);
  }
  .report-fold-badge[data-tone="positive"] {
    --fold-tone: var(--status-ok, #16a34a);
  }
  .report-fold-badge[data-tone="warning"] {
    --fold-tone: var(--status-warn, #d97706);
  }
  .report-fold-badge[data-tone="danger"] {
    --fold-tone: var(--status-err, #dc2626);
  }
  .report-fold-body {
    padding: 0 14px 14px;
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
