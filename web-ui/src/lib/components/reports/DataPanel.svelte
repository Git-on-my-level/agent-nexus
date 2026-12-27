<script>
  import { metricChartData, snapshotStatus } from "$lib/reportSources.js";
  import { metricValue } from "$lib/unavailableValue.js";
  import UnavailableValue from "../UnavailableValue.svelte";
  import ReportChart from "./ReportChart.svelte";
  import ReportDetails from "./ReportDetails.svelte";

  let { panel, now = Date.now(), sources = [] } = $props();
  let data = $derived(panel.data ?? {});
  let status = $derived(snapshotStatus(panel, now, sources));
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
  </p>
  {#if status.unavailable}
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
              {#each data.columns.keys() as i}<td
                  class="border-t border-hairline py-2"
                  >{(row.cells ?? row)[i] ?? "—"}</td
                >{/each}
            </tr>{/each}</tbody
        >
      </table>
    </div>
  {:else if panel.type === "explanation" && data.text}
    <p class="whitespace-pre-wrap">{data.text}</p>
  {:else if (panel.type === "callout" && data.text) || (["metric-strip", "comparison"].includes(panel.type) && data.items?.length)}
    <ReportDetails {panel} />
  {:else}
    <p>No data available</p>
  {/if}
</article>

<style>
  .warning {
    color: var(--status-warn);
  }
</style>
