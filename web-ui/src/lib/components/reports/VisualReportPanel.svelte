<script>
  import SeriesReportPanel from "./SeriesReportPanel.svelte";
  import LiveReportPanel from "./LiveReportPanel.svelte";
  import ProvenanceChip from "$lib/components/ProvenanceChip.svelte";
  import { isLivePanel } from "$lib/liveReports.js";
  import { panelProvenance } from "$lib/reportProvenance.js";
  import ReportChart from "./ReportChart.svelte";
  import ReportDetails from "./ReportDetails.svelte";
  import RefText from "$lib/components/RefText.svelte";
  import Time from "$lib/time/Time.svelte";
  import { instantIso } from "$lib/time/format.js";
  import UnavailableValue from "$lib/components/UnavailableValue.svelte";
  import { metricValue } from "$lib/unavailableValue.js";
  import { safeReportUrl } from "$lib/visualReports.js";
  import { onMount } from "svelte";
  import { panelRole } from "./reportLayout.js";
  import { reportExport } from "$lib/reportExportState.svelte.js";

  let {
    compact = false,
    panel,
    sources = [],
    freshness,
    /** Reference time, so the header's relative age ticks with the report. */
    now = Date.now(),
    evidenceOpen = false,
    oninspect,
    /**
     * Page-level ref resolution and the shared preview. A ref written in a
     * cell, a callout, a milestone or a node renders as a chip from this;
     * nothing here fetches.
     */
    resolved = new Map(),
    organizationSlug = "",
    workspaceSlug = "",
    onpreview = null,
    onpreviewclose = null,
  } = $props();
  const refProps = () => ({
    resolved,
    organizationSlug,
    workspaceSlug,
    onpreview,
    onpreviewclose,
  });
  const typeLabels = {
    "live-initiatives": "Initiatives",
    "live-asks": "Needs an answer",
    "live-work-mix": "Open work",
    "live-activity": "Recent activity",
    "live-fleet-health": "Fleet health",
    // Core lands these separately; naming them here means they arrive with a
    // heading rather than a blank eyebrow above the rows.
    "live-cards": "Work",
    "live-timeline": "Timeline",
    chart: "Visualization",
    "metric-strip": "Measures",
    metric: "Measure",
    table: "Table",
    callout: "Decision note",
    comparison: "Comparison",
    explanation: "Context",
    "evidence-table": "Evidence",
    "milestone-timeline": "Milestones",
    "dependency-diagram": "Dependencies",
    "metric-chart": "Metric",
    "artifact-preview": "Artifact",
  };
  /**
   * Freshness, which is a different question from provenance.
   *
   * The provenance line says when the panel was *written*. This says how old
   * the evidence it cites is — a note typed this morning can cite an
   * observation from September, and the reader needs both facts. It is
   * suppressed once the provenance line reads "May be stale", which already
   * tells the reader to stop.
   */
  const stateLabels = {
    stale: "Stale evidence",
    unknown: "Freshness unknown",
    unavailable: "Unavailable",
  };
  const provenanceLabels = {
    reported: "Reported",
    verified: "Source-backed",
    illustrative: "Illustrative example",
  };
  let provenance = $derived(panelProvenance(panel, freshness, now));
  let eyebrow = $derived.by(() => {
    const label = typeLabels[panel.type] ?? "Panel";
    const same = (value) =>
      String(value ?? "")
        .trim()
        .toLocaleLowerCase();
    return same(label) === same(panel.title) ? "" : label;
  });
  let linkedSources = $derived(
    sources.filter((source) => panel.source_ids.includes(source.id)),
  );
  let maximum = $derived(
    panel.type === "metric-chart"
      ? Math.max(
          1,
          ...(panel.data.points ?? []).map((point) => point.value ?? 0),
        )
      : 1,
  );
  /*
   * On a phone, anything but a primary panel folds to its header line, so
   * activity feeds and explanations do not push the main panel off screen.
   * Tapping the header opens it.
   */
  let role = $derived(panelRole(panel));
  let phone = $state(false);
  let unfolded = $state(false);
  let folded = $derived(
    phone && role !== "primary" && !unfolded && !reportExport.expanded,
  );
  onMount(() => {
    const query = window.matchMedia?.("(max-width: 760px)");
    if (!query) return;
    phone = query.matches;
    const update = (event) => (phone = event.matches);
    query.addEventListener?.("change", update);
    return () => query.removeEventListener?.("change", update);
  });

  function claimsForSource(sourceId) {
    if (panel.type === "evidence-table")
      return (panel.data.rows ?? [])
        .filter((row) => row.source_ids.includes(sourceId))
        .map((row) => row.cells[0]);
    if (panel.type === "milestone-timeline")
      return panel.data.items
        .filter((item) => item.source_ids.includes(sourceId))
        .map((item) => item.label);
    return [];
  }
</script>

<section
  class="report-panel"
  aria-label={panel.title}
  data-report-panel={panel.id}
  data-appearance={panel.appearance ?? "outlined"}
  data-density={panel.density ?? "comfortable"}
  data-provenance-class={provenance.class}
  data-provenance-state={provenance.state}
  data-report-role={role}
  data-report-folded={folded || undefined}
>
  {#if phone && role !== "primary"}
    <button
      type="button"
      class="report-panel-fold"
      data-export-omit
      aria-expanded={!folded}
      onclick={() => (unfolded = !unfolded)}
      data-report-fold
    >
      <span class="min-w-0 truncate">{panel.title}</span>
      <span class="text-accent-text">{folded ? "Show" : "Hide"}</span>
    </button>
  {/if}
  {#if !folded}
    <header class="report-panel-header">
      <div class="min-w-0">
        <!--
        The eyebrow names the kind of panel; it is dropped when the title
        already does. "NEEDS AN ANSWER" over a panel called "Needs an answer"
        is the heading in small caps.
      -->
        {#if eyebrow}<p class="report-eyebrow">{eyebrow}</p>{/if}
        <h3 class="text-meta font-semibold text-fg" class:mt-1={eyebrow}>
          {panel.title}
        </h3>
      </div>
      <div class="report-panel-marks">
        <!--
        Every panel says what it is, in every context: the Overview's compact
        embed carries no footer, and before this it was the context where a
        nine-day-old snapshot was least distinguishable from a live read.
      -->
        <ProvenanceChip {panel} {freshness} {now} />
        {#if stateLabels[freshness] && provenance.class !== "live" && provenance.state !== "due-for-review"}
          <!--
          Never for a live panel — a read in flight arrives as `unavailable`
          here, and the line beside this already says it is still reading. And
          never beside "May be stale", which would be the same warning twice.
        -->
          <span
            class="report-state"
            class:report-state-warn={freshness === "stale"}
            >{stateLabels[freshness]}</span
          >
        {/if}
      </div>
    </header>

    <div class="report-panel-body">
      {#if panel.source}
        <SeriesReportPanel {panel} {freshness} {now} />
      {:else if isLivePanel(panel)}
        <LiveReportPanel {panel} {now} {...refProps()} />
      {:else if freshness === "unavailable"}
        <div class="report-unavailable">
          <span class="text-title text-fg-muted" aria-hidden="true">∅</span>
          <p class="font-medium text-fg">Evidence unavailable</p>
          <p class="mt-1 text-fg-muted">
            This panel cannot establish an outcome. Inspect its sources for
            context.
          </p>
        </div>
      {:else}
        {#if provenance.state === "due-for-review"}
          <!--
          Only once the panel is actually overdue. Tied to the 24-hour evidence
          window, this amber line argued with the quiet "Written by claude · 3d
          ago" beside it: one of them said the panel was fine and the other
          said to stop. The header owns that verdict now; this says what to do
          about it.
        -->
          <p class="mb-3 text-micro text-warn-text">
            Historical evidence. Refresh the source before acting.
          </p>
        {/if}
        {#if panel.type === "chart"}
          <ReportChart data={panel.data} title={panel.title} />
        {:else if panel.type === "metric"}
          {@const metric = metricValue(panel.data.value, {
            unit: panel.data.unit ?? "",
          })}
          <p class="text-title">
            {#if metric.available}{metric.text}{:else}<UnavailableValue
                reason={metric.reason}
              />{/if}
          </p>
        {:else if ["metric-strip", "callout", "comparison"].includes(panel.type)}
          <ReportDetails {panel} {...refProps()} />
        {:else if panel.type === "explanation"}
          <p class="report-explanation">
            <RefText text={panel.data.text} {...refProps()} />
          </p>
        {:else if ["evidence-table", "table"].includes(panel.type)}
          <!-- Keyboard access is required for horizontally scrollable tables. -->
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <div
            class="report-table-scroll"
            tabindex="0"
            role="region"
            aria-label={`${panel.title} table`}
          >
            <table>
              <thead
                ><tr
                  >{#each panel.data.columns as column}<th scope="col"
                      >{column}</th
                    >{/each}</tr
                ></thead
              >
              <tbody
                >{#each panel.data.rows as row}<tr
                    >{#each row.cells as cell}<td
                        ><RefText text={cell} {...refProps()} /></td
                      >{/each}</tr
                  >{/each}</tbody
              >
            </table>
          </div>
        {:else if panel.type === "milestone-timeline"}
          <ol class="report-timeline">
            {#each panel.data.items as item}
              <li>
                <span
                  class="report-milestone-dot"
                  class:report-milestone-complete={item.status === "complete"}
                  aria-hidden="true"
                  >{item.status === "complete" ? "✓" : "·"}</span
                >
                <div class="min-w-0">
                  <div
                    class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1"
                  >
                    <h4 class="font-medium text-fg">
                      <RefText text={item.label} {...refProps()} />
                    </h4>
                    <span class="report-status-label">{item.status}</span>
                  </div>
                  <p class="mt-1 text-micro text-fg-muted">
                    {#if item.date}{item.date}{:else}<UnavailableValue
                        reason="No date established for this milestone."
                      />{/if}
                  </p>
                  <p class="mt-1 text-meta text-fg-muted">
                    <RefText text={item.detail} {...refProps()} />
                  </p>
                </div>
              </li>
            {/each}
          </ol>
        {:else if panel.type === "dependency-diagram"}
          <div class="report-dependency-nodes" aria-label="Dependency nodes">
            {#each panel.data.nodes as node}
              <div
                class="report-dependency-node"
                class:report-dependency-complete={node.status === "complete"}
              >
                <span class="text-micro text-fg-muted">{node.status}</span
                ><strong><RefText text={node.label} {...refProps()} /></strong>
              </div>
            {/each}
          </div>
          <ul
            class="report-dependency-edges"
            aria-label="Dependency relationships"
          >
            {#each panel.data.edges as edge}
              <li>
                <span
                  >{panel.data.nodes.find((node) => node.id === edge.from)
                    ?.label}</span
                ><span class="text-accent-text" aria-label="leads to">
                  →
                </span><span
                  >{panel.data.nodes.find((node) => node.id === edge.to)
                    ?.label}</span
                ><span class="block text-micro text-fg-muted"
                  ><RefText text={edge.label} {...refProps()} /></span
                >
              </li>
            {/each}
          </ul>
        {:else if panel.type === "metric-chart"}
          {#if panel.data.illustrative}<p
              class="mb-3 text-micro text-warn-text"
            >
              Illustrative values. Not live workspace metrics.
            </p>{/if}
          <p class="mb-3 text-meta font-medium text-fg">
            {panel.data.label}
            <span class="text-micro font-normal text-fg-muted"
              >({panel.data.unit})</span
            >
          </p>
          <div
            class="report-chart"
            role="img"
            aria-label={`${panel.data.label}: ${panel.data.points.map((point) => `${point.label} ${point.value ?? "not reported"}`).join(", ")}. Unit: ${panel.data.unit}`}
          >
            {#each panel.data.points as point}
              <div class="report-chart-row">
                <span>{point.label}</span>
                <div class="report-chart-track">
                  {#if point.value !== null && point.value > 0}
                    <div
                      class="report-chart-bar"
                      style:width={`${(point.value / maximum) * 100}%`}
                    ></div>
                  {/if}
                </div>
                <strong
                  >{#if point.value !== null && point.value !== undefined}{point.value}{:else}<UnavailableValue
                      reason="Not reported for this point, which is not the same as zero."
                    />{/if}</strong
                >
              </div>
            {/each}
          </div>
          {#if panel.data.points.some((point) => point.value === null)}<p
              class="mt-3 text-micro text-fg-muted"
            >
              — means unavailable, never zero.
            </p>{/if}
        {:else if panel.type === "artifact-preview"}
          <div class="flex flex-wrap items-start justify-between gap-2">
            <h4 class="text-meta font-medium text-fg">{panel.data.label}</h4>
            <span class="font-mono text-micro text-fg-muted"
              >{panel.data.media_type}</span
            >
          </div>
          <pre class="report-artifact-excerpt">{panel.data.excerpt}</pre>
          {#if safeReportUrl(panel.data.url)}<a
              class="text-micro text-accent-text hover:text-accent-hover"
              href={safeReportUrl(panel.data.url)}
              target="_blank"
              rel="noopener noreferrer">Open source artifact ↗</a
            >{/if}
        {/if}
      {/if}
    </div>

    {#if !compact && !isLivePanel(panel)}
      <footer class="report-panel-footer">
        <div class="report-provenance">
          <!-- Who wrote it is in the header now. This line is the other axis:
             how well the claim is evidenced, and when it was observed. -->
          <span class="report-provenance-tag" data-provenance={panel.provenance}
            >{provenanceLabels[panel.provenance]}</span
          >
          <p class="text-micro text-fg-muted">
            {freshness === "current" ? "Current · " : ""}Observed
            {#if instantIso(panel.observed_at)}<Time
                value={panel.observed_at}
                {now}
              />{:else}<UnavailableValue
                reason="This panel carries no observation time."
              />{/if}
          </p>
        </div>
        <button
          type="button"
          class="report-evidence-button"
          data-export-omit
          aria-expanded={evidenceOpen}
          aria-controls={`report-evidence-${panel.id}`}
          onclick={() => oninspect(panel.id)}
          >Inspect evidence <span aria-hidden="true"
            >{evidenceOpen ? "−" : "+"}</span
          ></button
        >
      </footer>
    {/if}
    {#if !compact && evidenceOpen}
      <div id={`report-evidence-${panel.id}`} class="report-evidence-detail">
        <h4 class="text-meta font-medium text-fg">Source evidence</h4>
        <p class="mt-1 text-micro text-fg-muted">
          Author and verification labels are report claims. Review the linked
          records to verify them.
        </p>
        {#if linkedSources.length}
          <ul class="mt-3 space-y-3">
            {#each linkedSources as source}<li>
                <a
                  class="text-meta text-accent-text hover:text-accent-hover"
                  href={safeReportUrl(source.url)}
                  target="_blank"
                  rel="noopener noreferrer">{source.label} ↗</a
                >
                <p class="mt-1 text-micro text-fg-muted">
                  {source.kind} · Observed {#if instantIso(source.observed_at)}<Time
                      value={source.observed_at}
                      {now}
                    />{:else}<UnavailableValue
                      reason="This source carries no observation time."
                    />{/if}
                </p>
                {#if claimsForSource(source.id).length}<p
                    class="mt-1 text-micro text-fg-muted"
                  >
                    Supports: {claimsForSource(source.id).join("; ")}
                  </p>{/if}
              </li>{/each}
          </ul>
        {:else}
          <p class="mt-3 text-meta text-fg-muted">
            No source evidence supplied. This is not a verified outcome.
          </p>
        {/if}
        <p class="mt-3 font-mono text-micro text-fg-muted">Panel {panel.id}</p>
      </div>
    {/if}
  {/if}
</section>

<style>
  .report-panel-fold {
    display: flex;
    width: 100%;
    min-height: 44px;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 10px 16px;
    font-size: 13px;
    text-align: left;
    color: var(--fg);
  }
  .report-panel-fold:focus-visible {
    outline: 2px solid var(--accent-solid);
    outline-offset: -2px;
  }
  .report-panel {
    min-width: 0;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--line);
    border-radius: 6px;
    background: var(--panel);
    overflow-wrap: anywhere;
  }
  .report-panel[data-appearance="plain"] {
    border-color: transparent;
    background: transparent;
  }
  .report-panel[data-appearance="plain"] .report-panel-header {
    border-bottom: 0;
    padding-left: 0;
    padding-right: 0;
  }
  .report-panel[data-appearance="plain"] .report-panel-body {
    padding-left: 0;
    padding-right: 0;
  }
  .report-panel[data-appearance="plain"] .report-panel-footer {
    padding-left: 0;
    padding-right: 0;
  }
  .report-panel[data-appearance="soft"] {
    background: var(--bg-soft);
    border-color: var(--line-subtle);
  }
  /*
   * Live panels sit forward, hand-written ones recede.
   *
   * The difference is the container, not the text: dropping the body to a
   * muted colour would have made a hand-written table harder to read in
   * exchange for a signal the header already gives in words. A panel the
   * reader cannot read is not quieter, it is broken.
   *
   * `plain` opts out of its own frame, so it keeps opting out here.
   */
  .report-panel:not(
      [data-appearance="plain"]
    )[data-provenance-class="authored"] {
    background: var(--bg-soft);
    border-color: var(--line-subtle);
  }
  .report-panel[data-provenance-class="authored"] .report-panel-header,
  .report-panel[data-provenance-class="authored"] .report-panel-footer {
    border-color: var(--line-subtle);
  }
  /*
   * Past its review date: an amber edge down the whole panel, so the doubt
   * belongs to the panel rather than to the chip in its corner. Subtle on
   * purpose — the reader should distrust it at a glance without the page
   * turning into an alert.
   */
  .report-panel[data-provenance-state="due-for-review"],
  .report-panel[data-provenance-state="live-stale"] {
    border-color: var(--line);
    box-shadow: inset 3px 0 0 var(--warn);
  }
  /*
   * No `opacity` on the body. Fading it to 0.82 took `--fg-subtle` text —
   * a chart's row-count hint, a unit label — from 4.97:1 to 3.75:1 against
   * `--bg-soft`, under the 4.5:1 floor. The amber edge and the header line
   * carry the doubt; the content stays as readable as any other panel's.
   */
  .report-panel[data-density="compact"] .report-panel-header,
  .report-panel[data-density="compact"] .report-panel-body,
  .report-panel[data-density="compact"] .report-panel-footer {
    padding: 10px 12px;
  }
  .report-panel-header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding: 16px;
    border-bottom: 1px solid var(--line-subtle);
  }
  .report-eyebrow {
    color: var(--fg-muted);
    font-size: 10px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    font-weight: 600;
  }
  .report-panel-marks {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
    min-width: 0;
  }
  .report-state-warn {
    color: var(--warn-text);
    border-color: var(--warn);
  }
  .report-state {
    border: 1px solid var(--line-strong);
    border-radius: 4px;
    padding: 3px 6px;
    font-size: 10px;
    line-height: 1.4;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .report-panel-body {
    padding: 16px;
    flex: 1;
    min-width: 0;
  }
  .report-explanation {
    color: var(--fg);
    font-size: 14px;
    line-height: 1.75;
    white-space: pre-line;
  }
  .report-panel-footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px 16px;
    padding: 10px 16px;
    border-top: 1px solid var(--line-subtle);
  }
  .report-provenance {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 10px;
    min-width: 0;
  }
  .report-provenance-tag {
    font-size: 10px;
    line-height: 1.4;
    padding: 1px 6px;
    border-radius: 999px;
    border: 1px solid var(--line);
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .report-provenance-tag[data-provenance="illustrative"] {
    border-style: dashed;
  }
  .report-provenance-tag[data-provenance="verified"] {
    border-color: var(--accent-solid);
    color: var(--accent-text);
  }
  .report-evidence-button {
    font-size: 11px;
    color: var(--accent-text);
    display: inline-flex;
    gap: 12px;
    align-items: center;
    padding: 4px 0;
  }
  .report-evidence-detail {
    padding: 16px;
    border-top: 1px solid var(--line);
    background: var(--bg-soft);
    border-radius: 0 0 6px 6px;
  }
  .report-unavailable {
    padding: 24px 12px;
    text-align: center;
  }
  .report-table-scroll {
    overflow-x: auto;
    max-width: 100%;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    text-align: left;
    font-size: 12px;
  }
  th {
    color: var(--fg-muted);
    font-weight: 500;
    padding: 0 12px 10px 0;
    border-bottom: 1px solid var(--line);
  }
  td {
    padding: 12px 12px 12px 0;
    border-bottom: 1px solid var(--line-subtle);
    vertical-align: top;
    min-width: 90px;
  }
  .report-timeline {
    display: grid;
    /* An implicit column sizes to its widest child's max-content. */
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
  }
  .report-timeline li {
    display: grid;
    grid-template-columns: 22px minmax(0, 1fr);
    gap: 10px;
    position: relative;
  }
  .report-timeline li:not(:last-child)::after {
    content: "";
    width: 1px;
    position: absolute;
    top: 25px;
    bottom: -15px;
    left: 10px;
    background: var(--line-strong);
  }
  .report-milestone-dot {
    border: 1px solid var(--line-strong);
    border-radius: 50%;
    height: 22px;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--fg-muted);
  }
  .report-milestone-complete {
    border-color: var(--accent-solid);
    background: var(--accent-soft);
    color: var(--accent-text);
    font-size: 11px;
  }
  .report-status-label {
    color: var(--fg-muted);
    font-size: 10px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
  }
  .report-dependency-nodes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(105px, 1fr));
    gap: 10px;
  }
  .report-dependency-node {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px;
    border: 1px solid var(--line-strong);
    border-radius: 4px;
    font-size: 12px;
  }
  .report-dependency-complete {
    border-color: var(--accent-solid);
  }
  .report-dependency-edges {
    margin-top: 16px;
    display: grid;
    gap: 10px;
    font-size: 12px;
  }
  .report-chart {
    display: grid;
    gap: 14px;
  }
  .report-chart-row {
    display: grid;
    grid-template-columns: 70px minmax(0, 1fr) 34px;
    align-items: center;
    gap: 10px;
    font-size: 11px;
    color: var(--fg-muted);
  }
  .report-chart-row strong {
    text-align: right;
    color: var(--fg);
    font-weight: 500;
  }
  .report-chart-track {
    background: var(--bg-soft);
    height: 16px;
    border-radius: 2px;
    overflow: hidden;
  }
  .report-chart-bar {
    background: var(--accent-solid);
    height: 100%;
    border-right: 2px solid var(--accent-text);
  }
  /*
   * Phone density. A panel on a 390px screen spent 32px of vertical padding
   * on its header and another 32px on its body before a single value, and
   * three of those stacked put one chart on a screen. The frame recedes; the
   * chart keeps its size.
   */
  @media (max-width: 640px) {
    .report-panel-header,
    .report-panel-body,
    .report-evidence-detail {
      padding: 10px 12px;
    }
    .report-panel-footer {
      padding: 8px 12px;
    }
    .report-panel[data-density="compact"] .report-panel-header,
    .report-panel[data-density="compact"] .report-panel-body,
    .report-panel[data-density="compact"] .report-panel-footer {
      padding: 8px 10px;
    }
    .report-unavailable {
      padding: 14px 10px;
    }
  }
  .report-artifact-excerpt {
    margin: 16px 0;
    padding: 12px;
    border-left: 2px solid var(--line-strong);
    background: var(--bg-soft);
    color: var(--fg-muted);
    font-size: 11px;
    line-height: 1.75;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
