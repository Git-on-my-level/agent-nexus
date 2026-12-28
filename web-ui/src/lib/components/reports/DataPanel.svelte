<script>
  import {
    metricChartData,
    slicePanelData,
    snapshotStatus,
  } from "$lib/reportSources.js";
  import { isUnavailableValue, metricValue } from "$lib/unavailableValue.js";
  import UnavailableValue from "../UnavailableValue.svelte";
  import ReportChart from "./ReportChart.svelte";
  import ReportDetails from "./ReportDetails.svelte";

  let { panel, now = Date.now(), sources = [], sliceLast = null } = $props();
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

  function meterPercent(value) {
    return Math.max(0, Math.min(100, value * 100));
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
</script>

<article
  class="min-w-0 rounded-md border border-hairline p-4"
  data-report-panel={panel.id}
  aria-label={panel.title}
>
  <h3 class="font-medium">{panel.title}</h3>
  <p
    class="mb-3 text-meta text-secondary"
    class:warning={status.stale || status.unavailable}
  >
    {status.text}
    {#if fallback}
      <span class="rounded bg-sunken px-2 py-0.5 text-secondary"
        >Fallback snapshot{fallback.as_of ? ` · ${fallback.as_of}` : ""}</span
      >
    {/if}
  </p>
  {#if status.unavailable && !fallback}
    {#if panel.message}<p>{panel.message}</p>{/if}
  {:else if panel.type === "metric"}
    {@const metric = metricValue(data.value, { unit: data.unit })}
    <strong class="text-2xl"
      >{#if metric.available}{metric.text}{:else}<UnavailableValue
          reason={metric.reason}
        />{/if}</strong
    >
  {:else if panel.type === "chart" && data.option?.series?.length}
    <ReportChart {data} title={panel.title} />
  {:else if panel.type === "metric-chart" && data.points?.length}
    <ReportChart data={metricChartData(data)} title={panel.title} />
  {:else if ["table", "evidence-table"].includes(panel.type) && data.columns?.length && data.rows?.length}
    <div class="overflow-x-auto">
      <table class="w-full text-left" aria-label={panel.title}>
        <thead
          ><tr
            >{#each data.columns as column}<th scope="col">{column}</th
              >{/each}</tr
          ></thead
        >
        <tbody
          >{#each data.rows as row}<tr>
              {#each data.columns.keys() as i}
                {@const cell = (row.cells ?? row)[i]}
                <td class="border-t border-hairline py-2 pr-3">
                  {#if isMeterCell(cell)}
                    {@const pct = meterPercent(cell.meter)}
                    {@const label = cell.label ?? `${Math.round(pct)}%`}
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
                  {:else if isPillCell(cell)}
                    <span class="cell-pill" data-tone={cell.tone ?? "neutral"}
                      >{cell.pill}</span
                    >
                  {:else}
                    {cell ?? "—"}
                  {/if}
                </td>
              {/each}
            </tr>{/each}</tbody
        >
      </table>
    </div>
  {:else if panel.type === "explanation" && data.text}
    <p class="whitespace-pre-wrap">{data.text}</p>
  {:else if (panel.type === "callout" && data.text) || (["metric-strip", "comparison"].includes(panel.type) && data.items?.length)}
    <ReportDetails panel={{ ...panel, data }} />
  {:else}
    <p>No data available</p>
  {/if}
</article>

<style>
  .warning {
    color: var(--status-warn);
  }
  .cell-meter {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-width: 112px;
    --meter-color: var(--accent, #2563eb);
  }
  .cell-meter[data-tone="info"] {
    --meter-color: var(--status-info, #2563eb);
  }
  .cell-meter[data-tone="positive"] {
    --meter-color: var(--status-ok, #16a34a);
  }
  .cell-meter[data-tone="warning"] {
    --meter-color: var(--status-warn, #d97706);
  }
  .cell-meter[data-tone="danger"] {
    --meter-color: var(--status-err, #dc2626);
  }
  .cell-meter-track {
    flex: 1 1 64px;
    min-width: 56px;
    max-width: 96px;
    height: 6px;
    border-radius: 9999px;
    background: var(--hairline, rgba(128, 128, 128, 0.22));
    overflow: hidden;
  }
  .cell-meter-fill {
    display: block;
    height: 100%;
    border-radius: 9999px;
    background: var(--meter-color);
  }
  .cell-meter-label {
    font-variant-numeric: tabular-nums;
    font-size: 0.8125rem;
    text-align: right;
    min-width: 2.75rem;
    color: var(--fg, inherit);
  }
  .cell-pill {
    display: inline-flex;
    align-items: center;
    padding: 0.125rem 0.5rem;
    border-radius: 9999px;
    font-size: 0.75rem;
    font-weight: 500;
    line-height: 1.25rem;
    white-space: nowrap;
    background: color-mix(
      in srgb,
      var(--pill-color, var(--fg-muted, #6b7280)) 14%,
      transparent
    );
    color: var(--pill-color, var(--fg, inherit));
  }
  .cell-pill[data-tone="info"] {
    --pill-color: var(--status-info, #2563eb);
  }
  .cell-pill[data-tone="positive"] {
    --pill-color: var(--status-ok, #16a34a);
  }
  .cell-pill[data-tone="warning"] {
    --pill-color: var(--status-warn, #d97706);
  }
  .cell-pill[data-tone="danger"] {
    --pill-color: var(--status-err, #dc2626);
  }
</style>
