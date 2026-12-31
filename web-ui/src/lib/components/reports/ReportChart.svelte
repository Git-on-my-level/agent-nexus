<script>
  import { fromAction } from "svelte/attachments";
  import { onMount, untrack } from "svelte";
  import { scrollEdges } from "$lib/actions/scrollEdges.js";
  import { tooltip } from "$lib/actions/tooltip.js";
  import {
    buildTooltipElement,
    keyOfChartEvent,
    previousPointValues,
    reportLegendModel,
    reportTooltipModel,
  } from "$lib/reportChartInteraction.js";
  import {
    highlightsByName,
    seriesEmphasisPatch,
  } from "$lib/reportChartEmphasis.js";
  import {
    applyAxisFormatters,
    seriesValueFormatsByName,
  } from "$lib/reportFormat.js";
  import { useReportFocus } from "$lib/reportFocus.svelte.js";
  import {
    NARROW_CHART_WIDTH,
    buildReportChartOption,
    reportChartRows,
  } from "$lib/visualReportCharts.js";

  let { data, title = "Chart" } = $props();
  const reportFocus = useReportFocus();
  const swatchToken = Symbol("report-chart-swatches");
  let host = $state();
  let renderer = $state(null);
  let failed = $state(false);
  let ready = $state(false);
  let appearance = $state({});
  let chart = $state(null);
  let narrow = $state(false);
  const option = $derived(buildReportChartOption(data, appearance, { narrow }));
  const valueFormats = $derived(seriesValueFormatsByName(data));
  const table = $derived(reportChartRows(data));

  /**
   * The legend lives here rather than inside the canvas: it has to wrap instead
   * of paginating, its items have to be real buttons, and a click pins a series
   * instead of hiding it.
   */
  const legend = $derived(reportLegendModel(data, appearance.bg));

  /** Local fallback state for items without `entity` (or standalone charts). */
  let pinnedKey = $state("");
  let hoveredKey = $state("");
  let hoveredSharedEntity = "";

  const sharedActiveEntity = $derived(reportFocus?.activeEntity ?? "");
  const sharedPinnedEntity = $derived(reportFocus?.pinnedEntity ?? "");
  const matchedActiveKeys = $derived(
    sharedActiveEntity
      ? legend.items
          .filter((item) => item.entity === sharedActiveEntity)
          .map((item) => item.key)
      : [],
  );
  const matchedPinnedKeys = $derived(
    sharedPinnedEntity
      ? legend.items
          .filter((item) => item.entity === sharedPinnedEntity)
          .map((item) => item.key)
      : [],
  );
  /**
   * Active legend keys in this chart. Unrelated shared entities (zero matching
   * items here) leave this chart completely untouched.
   */
  const activeKeys = $derived.by(() => {
    if (hoveredKey) return new Set([hoveredKey]);
    if (matchedActiveKeys.length > 0) return new Set(matchedActiveKeys);
    if (pinnedKey) return new Set([pinnedKey]);
    return new Set();
  });
  const pinnedKeys = $derived.by(() => {
    if (matchedPinnedKeys.length > 0) return new Set(matchedPinnedKeys);
    if (pinnedKey) return new Set([pinnedKey]);
    return new Set();
  });

  // Publish entity -> chart swatch colors so linked tables and metric strips
  // can echo this chart's exact palette color when highlighting the same entity.
  $effect(() => {
    if (!reportFocus) return;
    const map = new Map();
    for (const item of legend.items) {
      if (item.entity && item.color && !map.has(item.entity)) {
        map.set(item.entity, item.color);
      }
    }
    reportFocus.registerSwatches(swatchToken, map);
    return () => reportFocus.unregisterSwatches(swatchToken);
  });

  /**
   * Which series the cursor is nearest, so the tooltip can lead with it. An
   * axis tooltip covers every series at once and ECharts does not say which one
   * the pointer is closest to, so we track it from the series' own hover
   * events; `reportTooltipModel` falls back to the largest value when nothing
   * has been hovered.
   */
  let hoveredSeriesIndex = $state(null);

  /**
   * The points ECharts last formatted, kept so the tooltip can be rebuilt when
   * the hovered series changes.
   */
  let lastPoints = null;

  function buildTooltip(points) {
    const model = reportTooltipModel({
      points,
      hoveredSeriesIndex,
      previous: previousPointValues(option?.series, points),
      formats: valueFormats,
    });
    return buildTooltipElement(model, appearance);
  }

  function tooltipFormatter(params) {
    lastPoints = Array.isArray(params) ? params : [params];
    return buildTooltip(lastPoints) ?? "";
  }

  /**
   * Rewrite the tooltip that is already on screen.
   *
   * ECharts formats an axis tooltip before the hover event that says which
   * series the pointer entered, so the visible content is always one series
   * behind — and asking ECharts to show the tip again does not help, because
   * the axis position has not changed and it reuses what it already rendered.
   * Replacing the content in place is the only thing that actually corrects
   * what the reader sees.
   */
  function refreshVisibleTooltip() {
    if (!lastPoints || !host) return;
    const live = host.querySelector(".report-tooltip");
    if (!live) return;
    const rebuilt = buildTooltip(lastPoints);
    if (rebuilt) live.replaceChildren(...rebuilt.childNodes);
  }

  const cutoffs = $derived.by(() => {
    const byAxis = new Map();
    for (const s of data?.option?.series ?? []) {
      if (s?.type === "line" && typeof s.dashedAfter === "number") {
        const idx = s.xAxisIndex ?? 0;
        if (!byAxis.has(idx)) byAxis.set(idx, new Set());
        byAxis.get(idx).add(s.dashedAfter);
      }
    }
    return byAxis;
  });

  /** What the current chart instance shows highlighted. */
  let drawnSig = "";

  /**
   * Highlight active series and mute the others. Series are restyled by name,
   * so both halves of a `dashedAfter` line—and multiple series sharing one
   * `entity`—act together; pie slices and graph categories use ECharts actions.
   */
  $effect(() => {
    const instance = chart;
    const keys = activeKeys;
    const sig = [...keys].sort().join("\0");
    if (!instance || sig === drawnSig) return;
    drawnSig = sig;
    const drawn = untrack(() => option);
    const items = untrack(() => legend.items);
    if (highlightsByName(drawn.series[0])) {
      const names = new Set(
        items.filter((item) => keys.has(item.key)).map((item) => item.name),
      );
      instance.setOption({
        series: seriesEmphasisPatch(drawn, names, {
          cutoffs: untrack(() => cutoffs),
        }),
      });
      return;
    }
    const targetFor = (item) =>
      item.dataName
        ? { seriesIndex: item.seriesIndex, name: item.dataName }
        : { seriesName: item.name };
    // Highlight runs last so no later downplay clears it.
    for (const item of items)
      if (!keys.has(item.key))
        instance.dispatchAction({ type: "downplay", ...targetFor(item) });
    for (const item of items)
      if (keys.has(item.key))
        instance.dispatchAction({ type: "highlight", ...targetFor(item) });
  });

  const keyOfEvent = (event) => keyOfChartEvent(event, legend, option);

  function itemByKey(key) {
    return key ? (legend.items.find((item) => item.key === key) ?? null) : null;
  }

  function hoverItem(key) {
    const item = itemByKey(key);
    if (item?.entity && reportFocus) {
      hoveredKey = "";
      hoveredSharedEntity = item.entity;
      reportFocus.hoverEntity(item.entity);
      return;
    }
    if (hoveredSharedEntity && reportFocus) {
      reportFocus.clearHoverEntity(hoveredSharedEntity);
      hoveredSharedEntity = "";
    }
    hoveredKey = key;
  }

  function leaveHover() {
    hoveredKey = "";
    if (hoveredSharedEntity && reportFocus) {
      reportFocus.clearHoverEntity(hoveredSharedEntity);
      hoveredSharedEntity = "";
    }
  }

  function clearHighlight() {
    pinnedKey = "";
    leaveHover();
    reportFocus?.clearPinEntity();
  }

  function measure(element) {
    if (element.clientWidth > 0)
      narrow = element.clientWidth < NARROW_CHART_WIDTH;
  }

  function togglePin(key) {
    const item = itemByKey(key);
    if (item?.entity && reportFocus) {
      pinnedKey = "";
      hoveredKey = "";
      hoveredSharedEntity = "";
      reportFocus.togglePinEntity(item.entity);
      return;
    }
    if (reportFocus && matchedPinnedKeys.length > 0) {
      reportFocus.clearPinEntity();
    }
    if (pinnedKey === key) clearHighlight();
    else {
      leaveHover();
      pinnedKey = key;
    }
  }

  onMount(() => {
    let disposed = false;
    const readAppearance = () => {
      if (!host) return;
      const style = getComputedStyle(host);
      appearance = Object.fromEntries(
        Object.entries({
          fg: "--fg",
          muted: "--fg-muted",
          line: "--line",
          strong: "--line-strong",
          panel: "--panel",
          bg: "--bg",
        }).map(([key, token]) => [key, style.getPropertyValue(token).trim()]),
      );
    };
    if (host) {
      readAppearance();
      measure(host);
    }
    const themeObserver = new MutationObserver(readAppearance);
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["class", "style", "data-theme"],
    });
    import("./reportChartRenderer.js")
      .then((module) => {
        if (!disposed) renderer = module;
      })
      .catch(() => {
        if (!disposed) failed = true;
      });
    return () => {
      disposed = true;
      leaveHover();
      themeObserver.disconnect();
    };
  });

  $effect(() => {
    if (!host || !renderer || !option) return;
    let instance;
    let observer;
    const element = host;
    const resize = () => {
      measure(element);
      if (element.clientWidth > 0)
        instance?.resize({
          width: element.clientWidth,
          height: element.clientHeight || 320,
        });
    };
    try {
      instance = renderer.createReportChart(element);
      // Formatters are attached here rather than in `buildReportChartOption`
      // so that function stays pure and serializable for its tests.
      const formattedOption = applyAxisFormatters(option, data);
      instance.setOption(
        {
          ...formattedOption,
          tooltip: { ...formattedOption.tooltip, formatter: tooltipFormatter },
        },
        { notMerge: true },
      );
      instance.on("mouseover", (event) => {
        const next = Number.isInteger(event?.seriesIndex)
          ? event.seriesIndex
          : null;
        const pointerType =
          event?.event?.pointerType ?? event?.event?.event?.pointerType;
        if (pointerType !== "touch") hoverItem(keyOfEvent(event));
        if (next === hoveredSeriesIndex) return;
        hoveredSeriesIndex = next;
        refreshVisibleTooltip();
      });
      instance.on("click", (event) => {
        const key = keyOfEvent(event);
        if (key) togglePin(key);
      });
      instance.on("mouseout", () => leaveHover());
      instance.on("globalout", () => {
        hoveredSeriesIndex = null;
        leaveHover();
        lastPoints = null;
      });
      // Touch has no pointer to move away: a tap on empty chart clears.
      instance.getZr().on("click", (event) => {
        if (!event.target) clearHighlight();
      });
      if (typeof ResizeObserver !== "undefined") {
        observer = new ResizeObserver(resize);
        observer.observe(element);
      }
      window.addEventListener("resize", resize);
      failed = false;
      ready = true;
      drawnSig = "";
      chart = instance;
    } catch {
      failed = true;
      ready = false;
      instance?.dispose();
      instance = null;
      chart = null;
    }
    return () => {
      observer?.disconnect();
      window.removeEventListener("resize", resize);
      instance?.dispose();
      chart = null;
    };
  });
</script>

<svelte:window
  onkeydown={(event) => {
    if (event.key === "Escape" && (pinnedKey || matchedPinnedKeys.length > 0))
      clearHighlight();
  }}
/>

<figure
  data-report-chart
  data-chart-state={!option || failed ? "failed" : ready ? "ready" : "pending"}
  class="report-chart"
  aria-label={title}
>
  {#if option}
    <div
      bind:this={host}
      class={["chart-surface", { "chart-unavailable": failed }]}
      role="img"
      aria-label={`${title}. Chart values are available in the data table below.`}
    ></div>
    {#if failed}
      <p class="chart-notice" role="status">
        The chart could not be displayed. Its values are available below.
      </p>
    {:else if !ready}
      <p class="chart-notice">
        Preparing chart. The data table is available below.
      </p>
    {/if}
    {#if legend.show && !failed}
      <!--
        Wraps rather than paginates, so no series is hidden behind a pager.
        Clicking pins a series; hovering highlights it transiently. Neither
        hides anything, which is what the built-in legend's click did.
      -->
      <ul class="chart-legend" aria-label={`${title} series`}>
        {#each legend.items as item (item.key)}
          <li>
            <button
              type="button"
              class={[
                "chart-legend__item",
                {
                  "chart-legend__item--pinned": pinnedKeys.has(item.key),
                  "chart-legend__item--active": activeKeys.has(item.key),
                  "chart-legend__item--muted":
                    activeKeys.size > 0 && !activeKeys.has(item.key),
                },
              ]}
              aria-pressed={pinnedKeys.has(item.key)}
              data-entity={item.entity || undefined}
              onclick={() => togglePin(item.key)}
              onpointerenter={(event) => {
                if (event.pointerType === "mouse") hoverItem(item.key);
              }}
              onpointerleave={(event) => {
                if (event.pointerType === "mouse") leaveHover();
              }}
              onfocus={(event) => {
                // A tap also focuses; only keyboard focus previews.
                if (event.currentTarget.matches(":focus-visible"))
                  hoverItem(item.key);
              }}
              onblur={() => leaveHover()}
            >
              <span
                class="chart-legend__swatch"
                style:background={item.color}
                aria-hidden="true"
              ></span>
              <span
                class="chart-legend__name"
                {@attach fromAction(tooltip, () => ({
                  text: item.name,
                  ifClipped: true,
                }))}
                >{item.name}</span
              >
            </button>
          </li>
        {/each}
      </ul>
    {/if}
    {#if data.caption}<figcaption>{data.caption}</figcaption>{/if}
    <details class="chart-data" open={failed}>
      <summary>View chart data <span>({table.rows.length} rows)</span></summary>
      <!-- Keyboard access is required for the scrollable data table. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div
        class="chart-table-scroll"
        {@attach fromAction(scrollEdges)}
        tabindex="0"
        role="region"
        aria-label={`${title} data`}
      >
        <table>
          <caption>{title} values</caption>
          <thead>
            <tr
              >{#each table.columns as column}<th scope="col">{column}</th
                >{/each}</tr
            >
          </thead>
          <tbody>
            {#each table.rows as row}
              <tr
                >{#each row as value}<td>{value}</td>{/each}</tr
              >
            {/each}
          </tbody>
        </table>
      </div>
    </details>
  {:else}
    <p class="chart-notice">This chart uses unsupported or invalid data.</p>
  {/if}
</figure>

<style>
  .report-chart {
    margin: 0;
    min-width: 0;
    color: var(--fg);
  }
  .chart-surface {
    width: 100%;
    min-width: 0;
    /*
     * The plot is `grid.top/bottom` inside this box, so a tall box on a
     * narrow screen is empty margin above and below the line rather than a
     * bigger chart. Scaled to the viewport's shorter side so a phone gets a
     * chart it can see at a glance and a desktop keeps the same height it
     * had.
     */
    height: clamp(190px, 28vw + 90px, 360px);
    overflow: hidden;
  }
  @media (max-width: 640px) {
    .chart-surface {
      height: 210px;
    }
    .chart-data {
      margin-top: 8px;
    }
  }
  .chart-unavailable {
    display: none;
  }
  /*
   * The tooltip element is built in JS and inserted by ECharts, so it never
   * picks up Svelte's scoped class. These stay `:global` here, beside the
   * component that owns them, rather than moving to app.css.
   */
  :global(.report-tooltip) {
    /* The tooltip follows the cursor, so it must not sit between the cursor and
       the mark being hovered: catching the pointer there makes the chart flicker
       and hides which series is underneath. */
    pointer-events: none;
    display: grid;
    gap: 2px;
    min-width: 11rem;
    font-size: 12px;
  }
  :global(.report-tooltip__axis) {
    color: var(--fg-muted);
    font-size: 11px;
  }
  :global(.report-tooltip__lead) {
    display: flex;
    align-items: baseline;
    gap: 6px;
    font-weight: 600;
  }
  :global(.report-tooltip__lead .report-tooltip__name) {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  :global(.report-tooltip__share),
  :global(.report-tooltip__delta),
  :global(.report-tooltip__more) {
    color: var(--fg-muted);
    font-size: 11px;
    font-weight: 400;
  }
  :global(.report-tooltip__delta[data-direction="up"]) {
    color: var(--ok-text, var(--accent-text));
  }
  :global(.report-tooltip__delta[data-direction="down"]) {
    color: var(--warn-text);
  }
  :global(.report-tooltip__rest) {
    display: grid;
    gap: 1px;
    margin: 4px 0 0;
    padding: 0;
    list-style: none;
  }
  :global(.report-tooltip__rest li) {
    display: flex;
    align-items: baseline;
    gap: 6px;
    color: var(--fg-muted);
    font-size: 11px;
  }
  :global(.report-tooltip__rest .report-tooltip__name) {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  :global(.report-tooltip__swatch) {
    flex: none;
    width: 10px;
    height: 7px;
    border-radius: 2px;
  }

  .chart-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin: 8px 0 0;
    padding: 0;
    list-style: none;
  }
  .chart-legend__item {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-width: 14rem;
    padding: 2px 4px;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--fg-muted);
    font-size: 11px;
    cursor: pointer;
    transition:
      opacity 120ms ease,
      background-color 120ms ease,
      border-color 120ms ease,
      color 120ms ease;
  }
  .chart-legend__item--pinned,
  .chart-legend__item--active {
    color: var(--fg);
    background: var(--bg-soft);
    box-shadow: inset 0 0 0 1px var(--accent-solid);
  }
  .chart-legend__item--muted {
    opacity: 0.45;
  }
  /* A tap leaves :hover behind on touch, which would read as still pinned. */
  @media (hover: hover) {
    .chart-legend__item:hover {
      color: var(--fg);
      background: var(--bg-soft);
    }
  }
  .chart-legend__item:focus-visible {
    outline: 2px solid var(--accent-solid);
    outline-offset: 1px;
  }
  .chart-legend__swatch {
    flex: none;
    width: 12px;
    height: 8px;
    border-radius: 2px;
  }
  .chart-legend__name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  @media (max-width: 640px) {
    .chart-legend {
      gap: 6px;
    }
    .chart-legend__item {
      min-height: 34px;
      max-width: 100%;
      padding: 5px 9px;
      border: 1px solid var(--line);
      border-radius: 999px;
      font-size: 12px;
    }
    .chart-legend__item--pinned,
    .chart-legend__item--active {
      border-color: var(--accent-solid);
      box-shadow: none;
    }
  }
  figcaption,
  .chart-notice {
    color: var(--fg-muted);
    font-size: 12px;
    line-height: 1.6;
    margin: 8px 0 0;
    overflow-wrap: anywhere;
  }
  .chart-data {
    border-top: 1px solid var(--line-subtle);
    margin-top: 14px;
  }
  summary {
    cursor: pointer;
    padding: 10px 0;
    color: var(--fg-muted);
    font-size: 11px;
  }
  summary span {
    color: var(--fg-subtle);
    margin-left: 4px;
  }
  summary:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .chart-table-scroll {
    max-height: 340px;
    overflow: auto;
    -webkit-overflow-scrolling: touch;
  }
  table {
    width: 100%;
    text-align: left;
    border-collapse: collapse;
    font-size: 11px;
  }
  caption {
    text-align: left;
    color: var(--fg-muted);
    padding-bottom: 8px;
  }
  th,
  td {
    border-bottom: 1px solid var(--line-subtle);
    padding: 7px 8px;
    min-width: 50px;
    max-width: 220px;
    overflow-wrap: anywhere;
  }
  th {
    color: var(--fg-muted);
    font-weight: 500;
    background: var(--panel);
    position: sticky;
    top: 0;
  }
  td {
    font-variant-numeric: tabular-nums;
  }
  @media (max-width: 640px) {
    summary {
      padding: 12px 0;
    }
    /* Words stay whole and the table scrolls sideways past its first column. */
    table {
      /* Collapsed borders would stay behind when the first column sticks. */
      border-collapse: separate;
      border-spacing: 0;
    }
    th,
    td {
      min-width: 72px;
      overflow-wrap: break-word;
    }
    th:first-child,
    td:first-child {
      position: sticky;
      left: 0;
      z-index: 1;
      max-width: 9rem;
      background: var(--panel);
    }
    th:first-child {
      z-index: 2;
    }
    .chart-table-scroll:global([data-more-left]) :is(th, td):first-child {
      box-shadow: 1px 0 0 var(--line);
    }
    .chart-table-scroll:global([data-more-right]) {
      -webkit-mask-image: linear-gradient(to left, transparent, #000 28px);
      mask-image: linear-gradient(to left, transparent, #000 28px);
    }
  }
</style>
