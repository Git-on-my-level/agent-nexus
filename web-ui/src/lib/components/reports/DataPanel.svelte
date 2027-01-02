<script>
  import { fromAction } from "svelte/attachments";
  import {
    normalizeEntity,
    shouldIgnoreInteractiveClick,
    useReportFocus,
  } from "$lib/reportFocus.svelte.js";
  import {
    metricChartData,
    slicePanelData,
    snapshotStatus,
  } from "$lib/reportSources.js";
  import {
    filterTableRows,
    sortTableRows,
    sparklineGeometry,
  } from "$lib/reportTable.js";
  import { isUnavailableValue, metricValue } from "$lib/unavailableValue.js";
  import { internalLinkAttributes } from "$lib/internalLinks.js";
  import { safeHttpsReportUrl } from "$lib/visualReports.js";
  import { scrollEdges } from "$lib/actions/scrollEdges.js";
  import UnavailableValue from "../UnavailableValue.svelte";
  import ReportChart from "./ReportChart.svelte";
  import ReportDetails from "./ReportDetails.svelte";

  let {
    panel,
    now = Date.now(),
    sources = [],
    sliceLast = null,
    sharedProvenance = "",
  } = $props();
  const reportFocus = useReportFocus();
  function hasData(type, data) {
    if (!data) return false;
    switch (type) {
      case "metric":
        return !isUnavailableValue(data.value);
      case "table":
      case "evidence-table":
        return data.columns?.length && data.rows?.length;
      case "chart":
        return data.option?.series?.length;
      case "metric-chart":
        return data.points?.length;
      case "comparison":
      case "metric-strip":
        return data.items?.length;
      default:
        return data.text?.trim();
    }
  }

  function isMeterCell(cell) {
    return (
      cell !== null &&
      typeof cell === "object" &&
      !Array.isArray(cell) &&
      typeof cell.meter === "number" &&
      Number.isFinite(cell.meter)
    );
  }

  function isPillCell(cell) {
    return (
      cell !== null &&
      typeof cell === "object" &&
      !Array.isArray(cell) &&
      typeof cell.pill === "string"
    );
  }

  function isSparkCell(cell) {
    return (
      cell !== null &&
      typeof cell === "object" &&
      !Array.isArray(cell) &&
      Array.isArray(cell.spark) &&
      cell.spark.length >= 2 &&
      cell.spark.every((n) => typeof n === "number" && Number.isFinite(n))
    );
  }

  /** Anchor attributes of a link cell, or null for any other cell. */
  function linkAttributes(cell) {
    if (typeof cell?.label !== "string" || !cell.label.trim()) return null;
    const internal = internalLinkAttributes(cell.link);
    if (internal) return internal;
    const href = safeHttpsReportUrl(cell.link);
    return href && { href, target: "_blank", rel: "noopener noreferrer" };
  }

  function meterPercent(value) {
    return Math.max(0, Math.min(100, value * 100));
  }

  let tableControl = $state.raw({ forKey: "", col: -1, dir: "", query: "" });
  const tableKey = $derived(panel?.id ?? "");
  const sortCol = $derived(
    tableControl.forKey === tableKey ? tableControl.col : -1,
  );
  const sortDir = $derived(
    tableControl.forKey === tableKey ? tableControl.dir : "",
  );
  const filterQuery = $derived(
    tableControl.forKey === tableKey ? tableControl.query : "",
  );

  function toggleSort(colIdx) {
    let nextCol = colIdx;
    let nextDir = "asc";
    if (sortCol === colIdx) {
      if (sortDir === "asc") nextDir = "desc";
      else if (sortDir === "desc") {
        nextCol = -1;
        nextDir = "";
      }
    }
    tableControl = {
      forKey: tableKey,
      col: nextCol,
      dir: nextDir,
      query: filterQuery,
    };
  }

  function setFilterQuery(value) {
    tableControl = {
      forKey: tableKey,
      col: sortCol,
      dir: sortDir,
      query: value,
    };
  }

  let status = $derived(snapshotStatus(panel, now, sources));
  let fallback = $derived(
    (status.stale || status.unavailable || !hasData(panel.type, panel.data)) &&
      hasData(panel.type, panel.fallback?.data)
      ? panel.fallback
      : null,
  );
  let rawData = $derived(fallback?.data ?? panel.data ?? {});
  let data = $derived(slicePanelData(panel.type, rawData, sliceLast));
  const metric = $derived(metricValue(data.value, { unit: data.unit }));
  let showMeta = $derived(
    Boolean(fallback) ||
      status.stale ||
      status.unavailable ||
      status.truncated ||
      !sharedProvenance ||
      status.text !== sharedProvenance,
  );
  const activeEntity = $derived(reportFocus?.activeEntity ?? "");
  const pinnedEntity = $derived(reportFocus?.pinnedEntity ?? "");
  const showTableFilter = $derived(
    ["table", "evidence-table"].includes(panel.type) &&
      (data.rows?.length ?? 0) >= 12,
  );
  const tableRows = $derived.by(() => {
    if (!["table", "evidence-table"].includes(panel.type) || !data.rows?.length)
      return [];
    const base = data.rows.map((row) => ({
      row,
      cells: data.columns.map((_, i) => (row.cells ?? row)[i]),
      entity: normalizeEntity(row?.entity),
    }));
    const filtered = showTableFilter ? filterTableRows(base, filterQuery) : base;
    const rows = sortTableRows(filtered, sortCol, sortDir);
    const hasMatch =
      Boolean(activeEntity) && rows.some((r) => r.entity === activeEntity);
    return rows.map((entry) => {
      const interactive = Boolean(entry.entity && reportFocus);
      const active =
        Boolean(entry.entity) &&
        Boolean(activeEntity) &&
        entry.entity === activeEntity;
      const pinned =
        Boolean(entry.entity) &&
        Boolean(pinnedEntity) &&
        entry.entity === pinnedEntity;
      return {
        ...entry,
        interactive,
        active,
        pinned,
        dimmed: hasMatch && !active,
        color: active ? (reportFocus?.colorFor(entry.entity) ?? "") : "",
      };
    });
  });
</script>

{#snippet meter(cell, pct, label = cell.label ?? `${Math.round(pct)}%`)}
  <span
    class="cell-meter"
    data-tone={cell.tone ?? "neutral"}
    role="progressbar"
    aria-valuenow={Math.round(pct)}
    aria-valuemin={0}
    aria-valuemax={100}
    aria-label={label}
  >
    <span class="cell-meter-track"
      ><span class="cell-meter-fill" style:width={`${pct}%`}
      ></span></span
    >
    <span class="cell-meter-label">{label}</span>
  </span>
{/snippet}

{#snippet spark(cell, geom = sparklineGeometry(cell.spark))}
  <span
    class="cell-spark"
    data-tone={cell.tone ?? "neutral"}
    aria-label={cell.label
      ? `${cell.label} (${cell.spark.join(", ")})`
      : `Sparkline: ${cell.spark.join(", ")}`}
  >
    <svg
      class="cell-spark-svg"
      viewBox="0 0 60 18"
      width="60"
      height="18"
      aria-hidden="true"
    >
      <polyline
        points={geom.points}
        fill="none"
        stroke="currentColor"
        stroke-width="1.5"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
      <circle cx={geom.lastX} cy={geom.lastY} r="2" fill="currentColor" />
    </svg>
    {#if cell.label}
      <span class="cell-spark-label">{cell.label}</span>
    {/if}
  </span>
{/snippet}

<article
  class="report-panel"
  data-report-panel={panel.id}
  data-panel-type={panel.type}
  aria-label={panel.title}
>
  {#if panel.title || showMeta}
    <header class="report-panel-head">
      {#if panel.title}<h3>{panel.title}</h3>{/if}
      {#if showMeta}
        <p
          class={[
            "report-panel-meta",
            { warning: status.stale || status.unavailable },
          ]}
        >
          {status.text}
          {#if fallback}
            <span class="report-panel-fallback"
              >Fallback snapshot{fallback.as_of
                ? ` · ${fallback.as_of}`
                : ""}</span
            >
          {/if}
        </p>
      {/if}
    </header>
  {/if}
  {#if status.unavailable && !fallback}
    {#if panel.message}<p class="report-panel-note">{panel.message}</p>{/if}
  {:else if panel.type === "metric"}
    <strong class="report-metric"
      >{#if metric.available}{metric.text}{:else}<UnavailableValue
          reason={metric.reason}
        />{/if}</strong
    >
  {:else if panel.type === "chart" && data.option?.series?.length}
    <ReportChart {data} title={panel.title} />
  {:else if panel.type === "metric-chart" && data.points?.length}
    <ReportChart data={metricChartData(data)} title={panel.title} />
  {:else if ["table", "evidence-table"].includes(panel.type) && data.columns?.length && data.rows?.length}
    {#if showTableFilter}
      <div class="report-table-toolbar">
        <input
          type="search"
          class="report-table-filter"
          value={filterQuery}
          oninput={(event) => setFilterQuery(event.currentTarget.value)}
          placeholder="Filter rows…"
          aria-label={`Filter ${panel.title || "table"} rows`}
        />
        {#if filterQuery.trim()}
          <span class="report-table-count" role="status">
            {tableRows.length} of {data.rows.length}
          </span>
        {/if}
      </div>
    {/if}
    <div class="report-table-wrap" {@attach fromAction(scrollEdges)}>
      <table aria-label={panel.title}>
        <thead
          ><tr
            >{#each data.columns as column, colIdx}<th
                scope="col"
                aria-sort={sortCol === colIdx
                  ? sortDir === "asc"
                    ? "ascending"
                    : "descending"
                  : "none"}
                ><button
                  type="button"
                  class={["table-sort-btn", { active: sortCol === colIdx }]}
                  onclick={() => toggleSort(colIdx)}
                  ><span>{column}</span><span
                    class="table-sort-indicator"
                    aria-hidden="true"
                    >{#if sortCol === colIdx && sortDir === "asc"}▲{:else if sortCol === colIdx && sortDir === "desc"}▼{:else}⇅{/if}</span
                  ></button
                ></th
              >{/each}</tr
          ></thead
        >
        <tbody
          >{#if tableRows.length === 0}
            <tr class="report-table-empty"
              ><td colspan={data.columns.length}>No matching rows</td></tr
            >
          {:else}{#each tableRows as item}
              <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions, a11y_role_supports_aria_props_implicit -->
              <tr
                class={{
                  "entity-row": item.interactive,
                  "entity-active": item.active,
                  "entity-pinned": item.pinned,
                  "entity-dimmed": item.dimmed,
                }}
                style:--entity-color={item.color || undefined}
                data-entity={item.entity || undefined}
                tabindex={item.interactive ? 0 : undefined}
                aria-pressed={item.interactive ? item.pinned : undefined}
                onpointerenter={(event) => {
                  if (item.interactive && event.pointerType === "mouse")
                    reportFocus.hoverEntity(item.entity);
                }}
                onpointerleave={(event) => {
                  if (item.interactive && event.pointerType === "mouse")
                    reportFocus.clearHoverEntity(item.entity);
                }}
                onclick={(event) => {
                  if (item.interactive && !shouldIgnoreInteractiveClick(event))
                    reportFocus.togglePinEntity(item.entity);
                }}
                onkeydown={(event) => {
                  if (
                    item.interactive &&
                    !shouldIgnoreInteractiveClick(event) &&
                    (event.key === "Enter" || event.key === " ")
                  ) {
                    event.preventDefault();
                    reportFocus.togglePinEntity(item.entity);
                  }
                }}
              >
                {#each item.cells as cell}
                  {@const link = linkAttributes(cell)}
                  <td>
                    {#if isMeterCell(cell)}
                      {@render meter(cell, meterPercent(cell.meter))}
                    {:else if isPillCell(cell)}
                      <span class="cell-pill" data-tone={cell.tone ?? "neutral"}
                        >{cell.pill}</span
                      >
                    {:else if isSparkCell(cell)}
                      {@render spark(cell)}
                    {:else if link}
                      <a class="cell-link" {...link}>{cell.label}</a>
                    {:else}
                      {cell ?? "—"}
                    {/if}
                  </td>
                {/each}
              </tr>{/each}{/if}</tbody
        >
      </table>
    </div>
  {:else if panel.type === "explanation" && data.text}
    <p class="report-panel-text">{data.text}</p>
  {:else if (panel.type === "callout" && data.text) || (["metric-strip", "comparison"].includes(panel.type) && data.items?.length)}
    <ReportDetails panel={{ ...panel, data }} />
  {:else}
    <p class="report-panel-note">No data available</p>
  {/if}
</article>

<style>
  .report-panel {
    min-width: 0;
    padding: var(--space-12) var(--space-14) var(--space-14);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    color: var(--text-primary);
  }
  .report-panel[data-panel-type="metric-strip"],
  .report-panel[data-panel-type="callout"],
  .report-panel[data-panel-type="metric"] {
    padding: var(--space-10) var(--space-14);
  }
  .report-panel-head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--space-2) var(--space-12);
    margin-bottom: var(--space-8);
  }
  .report-panel[data-panel-type="metric-strip"] .report-panel-head,
  .report-panel[data-panel-type="callout"] .report-panel-head,
  .report-panel[data-panel-type="metric"] .report-panel-head {
    margin-bottom: var(--space-6);
  }
  h3 {
    font-size: var(--text-md);
    font-weight: var(--weight-medium);
    line-height: var(--leading-snug);
  }
  .report-panel-meta {
    font-size: var(--text-xs);
    line-height: var(--leading-snug);
    color: var(--text-tertiary);
  }
  .report-panel-meta.warning {
    color: var(--status-warn);
  }
  .report-panel-fallback {
    display: inline-block;
    margin-left: var(--space-4);
    padding: 0 var(--space-6);
    border-radius: var(--radius-xs);
    background: var(--bg-sunken);
    color: var(--text-secondary);
  }
  .report-panel-note {
    font-size: var(--text-sm);
    color: var(--text-secondary);
  }
  .report-panel-text {
    font-size: var(--text-md);
    line-height: var(--leading-prose);
    white-space: pre-wrap;
  }
  .report-metric {
    font-size: 28px;
    font-weight: var(--weight-semibold);
    line-height: var(--leading-tight);
    letter-spacing: -0.02em;
    font-variant-numeric: tabular-nums;
  }
  /* Rows run to the card's edges, so the hover tint reads as one band. */
  .report-table-toolbar {
    display: flex;
    align-items: center;
    gap: var(--space-8);
    margin-bottom: var(--space-8);
  }
  .report-table-filter {
    flex: 0 1 240px;
    min-width: 0;
    height: var(--control-sm, 28px);
    padding: 0 var(--space-10);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-sunken);
    color: var(--text-primary);
    font-size: var(--text-xs);
  }
  .report-table-filter::placeholder {
    color: var(--text-tertiary);
  }
  .report-table-filter:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .report-table-count {
    font-size: var(--text-xs);
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .report-table-wrap {
    margin: 0 calc(var(--space-16) * -1) calc(var(--space-8) * -1);
    overflow-x: auto;
  }
  .table-sort-btn {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 0;
    border: 0;
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .table-sort-btn:hover,
  .table-sort-btn.active {
    color: var(--text-primary);
  }
  .table-sort-btn:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: 3px;
  }
  .table-sort-indicator {
    font-size: 9px;
    opacity: 0.38;
    line-height: 1;
  }
  .table-sort-btn:hover .table-sort-indicator,
  .table-sort-btn.active .table-sort-indicator {
    opacity: 0.9;
  }
  .report-table-empty td {
    color: var(--text-tertiary);
    text-align: center;
    padding-block: var(--space-12);
  }
  table {
    width: 100%;
    border-collapse: collapse;
    text-align: left;
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }
  th,
  td {
    padding: var(--space-8) var(--space-10);
  }
  th:first-child,
  td:first-child {
    padding-left: var(--space-16);
  }
  th:last-child,
  td:last-child {
    padding-right: var(--space-16);
  }
  th {
    padding-block: var(--space-4) var(--space-6);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    color: var(--text-secondary);
    white-space: nowrap;
  }
  td {
    border-top: 1px solid var(--border-subtle);
  }
  tbody tr {
    transition:
      background-color var(--dur-1),
      opacity var(--dur-1);
  }
  tbody tr:hover {
    background: var(--bg-hover);
  }
  tbody tr.entity-row {
    cursor: pointer;
  }
  tbody tr.entity-row:focus-visible {
    outline: 2px solid var(--entity-color, var(--accent));
    outline-offset: -2px;
  }
  tbody tr.entity-active {
    background: color-mix(
      in srgb,
      var(--entity-color, var(--accent)) 12%,
      transparent
    );
    color: var(--text-primary);
  }
  tbody tr.entity-active td:first-child {
    box-shadow: inset 3px 0 0 var(--entity-color, var(--accent));
  }
  tbody tr.entity-pinned {
    background: color-mix(
      in srgb,
      var(--entity-color, var(--accent)) 16%,
      transparent
    );
  }
  tbody tr.entity-dimmed {
    opacity: 0.48;
  }
  .cell-meter {
    --meter-color: var(--accent);
    display: inline-flex;
    align-items: center;
    gap: var(--space-8);
    min-width: 112px;
  }
  .cell-meter[data-tone="info"] {
    --meter-color: var(--ws-2);
  }
  .cell-meter[data-tone="positive"] {
    --meter-color: var(--status-ok);
  }
  .cell-meter[data-tone="warning"] {
    --meter-color: var(--status-warn);
  }
  .cell-meter[data-tone="danger"] {
    --meter-color: var(--status-danger);
  }
  .cell-meter-track {
    flex: 1 1 64px;
    min-width: 56px;
    max-width: 96px;
    height: 6px;
    border-radius: var(--radius-full);
    background: var(--border-default);
    overflow: hidden;
  }
  .cell-meter-fill {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--meter-color);
  }
  .cell-meter-label {
    min-width: 2.75rem;
    text-align: right;
    color: var(--text-primary);
  }
  .cell-pill {
    --pill-color: var(--text-secondary);
    display: inline-block;
    padding: var(--space-2) var(--space-8);
    border-radius: var(--radius-full);
    background: color-mix(in srgb, var(--pill-color) 12%, transparent);
    color: var(--pill-color);
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    line-height: 16px;
    white-space: nowrap;
  }
  .cell-pill[data-tone="info"] {
    --pill-color: var(--ws-2);
  }
  .cell-pill[data-tone="positive"] {
    --pill-color: var(--status-ok);
  }
  .cell-pill[data-tone="warning"] {
    --pill-color: var(--status-warn);
  }
  .cell-pill[data-tone="danger"] {
    --pill-color: var(--status-danger);
  }
  .cell-spark {
    --spark-color: var(--accent);
    display: inline-flex;
    align-items: center;
    gap: var(--space-6);
    color: var(--spark-color);
    white-space: nowrap;
  }
  .cell-spark[data-tone="info"] {
    --spark-color: var(--ws-2);
  }
  .cell-spark[data-tone="positive"] {
    --spark-color: var(--status-ok);
  }
  .cell-spark[data-tone="warning"] {
    --spark-color: var(--status-warn);
  }
  .cell-spark[data-tone="danger"] {
    --spark-color: var(--status-danger);
  }
  .cell-spark-svg {
    display: block;
    flex: none;
    overflow: visible;
  }
  .cell-spark-label {
    color: var(--text-secondary);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .cell-link {
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 2px;
    font-weight: var(--weight-medium);
  }
  .cell-link:hover {
    opacity: 0.85;
  }
  .cell-link:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: var(--radius-xs);
  }
  @media (max-width: 640px) {
    .report-panel,
    .report-panel[data-panel-type] {
      padding: var(--space-10);
    }
    .report-panel-head {
      margin-bottom: var(--space-6);
    }
    .report-table-wrap {
      margin: 0 calc(var(--space-10) * -1) calc(var(--space-6) * -1);
      -webkit-overflow-scrolling: touch;
    }
    /* Words stay whole and the table scrolls sideways past its first column. */
    table {
      width: max-content;
      min-width: 100%;
      /* Collapsed borders would stay behind when the first column sticks. */
      border-collapse: separate;
      border-spacing: 0;
    }
    th,
    td {
      max-width: 15rem;
      overflow-wrap: break-word;
    }
    th:first-child,
    td:first-child {
      position: sticky;
      left: 0;
      z-index: 1;
      max-width: 9.5rem;
      padding-left: var(--space-10);
      background: var(--bg-elevated);
    }
    .report-table-wrap:global([data-more-left]) :is(th, td):first-child {
      box-shadow:
        1px 0 0 var(--border-default),
        6px 0 8px -6px rgb(0 0 0 / 0.25);
    }
    .report-table-wrap:global([data-more-right]) {
      -webkit-mask-image: linear-gradient(to left, transparent, #000 28px);
      mask-image: linear-gradient(to left, transparent, #000 28px);
    }
  }
</style>
