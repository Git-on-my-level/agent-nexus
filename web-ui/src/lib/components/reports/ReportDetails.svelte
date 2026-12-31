<script>
  import { fromAction } from "svelte/attachments";
  import { tooltip } from "$lib/actions/tooltip.js";
  import RefText from "$lib/components/RefText.svelte";
  import UnavailableValue from "$lib/components/UnavailableValue.svelte";
  import {
    normalizeEntity,
    shouldIgnoreInteractiveClick,
    useReportFocus,
  } from "$lib/reportFocus.svelte.js";
  import { metricValue } from "$lib/unavailableValue.js";
  let {
    panel,
    resolved = new Map(),
    organizationSlug = "",
    workspaceSlug = "",
    onpreview = null,
    onpreviewclose = null,
  } = $props();
  const reportFocus = useReportFocus();
  const activeEntity = $derived(reportFocus?.activeEntity ?? "");
  const pinnedEntity = $derived(reportFocus?.pinnedEntity ?? "");
  const refProps = () => ({
    resolved,
    organizationSlug,
    workspaceSlug,
    onpreview,
    onpreviewclose,
  });
  function sparkline(values) {
    const minimum = Math.min(...values);
    const maximum = Math.max(...values);
    const range = maximum - minimum || 1;
    return values.map((value, i) => [
      (i / (values.length - 1)) * 160,
      36 - ((value - minimum) / range) * 30,
    ]);
  }
  const metrics = $derived.by(() => {
    if (panel.type !== "metric-strip") return [];
    const items = panel.data.items.map((item) => ({
      item,
      entity: normalizeEntity(item?.entity),
      metric: metricValue(item.value),
      points: item.trend ? sparkline(item.trend) : null,
    }));
    const hasMatch =
      Boolean(activeEntity) && items.some((m) => m.entity === activeEntity);
    return items.map((entry) => {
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
  const comparisons = $derived.by(() => {
    if (panel.type !== "comparison") return [];
    const items = panel.data.items.map((item) => ({
      item,
      entity: normalizeEntity(item?.entity),
    }));
    const hasMatch =
      Boolean(activeEntity) && items.some((c) => c.entity === activeEntity);
    return items.map((entry) => {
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
  const line = (points) => points.map((point) => point.join(",")).join(" ");
  const area = (points) => `0,39 ${line(points)} 160,39`;
</script>

{#if panel.type === "callout"}
  <div class="callout" data-tone={panel.data.tone}>
    <span class="callout-symbol" aria-hidden="true"
      >{{ info: "i", success: "✓", warning: "!", critical: "!" }[
        panel.data.tone
      ]}</span
    >
    <div>
      <p class="callout-label">{panel.data.label ?? panel.data.tone}</p>
      <p class="callout-text">
        <RefText text={panel.data.text} {...refProps()} />
      </p>
    </div>
  </div>
{:else if panel.type === "metric-strip"}
  <div class="metrics">
    {#each metrics as entry}
      <!-- A metric tile is sized for a number. A missing one is an em dash
           with the reason on hover, never a paragraph at 40px. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_static_element_interactions -->
      <div
        class={[
          "metric",
          {
            "entity-item": entry.interactive,
            "entity-active": entry.active,
            "entity-pinned": entry.pinned,
            "entity-dimmed": entry.dimmed,
          },
        ]}
        style:--entity-color={entry.color || undefined}
        data-tone={entry.item.tone ?? "neutral"}
        data-entity={entry.entity || undefined}
        role={entry.interactive ? "button" : undefined}
        tabindex={entry.interactive ? 0 : undefined}
        aria-pressed={entry.interactive ? entry.pinned : undefined}
        onpointerenter={(event) => {
          if (entry.interactive && event.pointerType === "mouse")
            reportFocus.hoverEntity(entry.entity);
        }}
        onpointerleave={(event) => {
          if (entry.interactive && event.pointerType === "mouse")
            reportFocus.clearHoverEntity(entry.entity);
        }}
        onclick={(event) => {
          if (entry.interactive && !shouldIgnoreInteractiveClick(event))
            reportFocus.togglePinEntity(entry.entity);
        }}
        onkeydown={(event) => {
          if (
            entry.interactive &&
            (event.key === "Enter" || event.key === " ")
          ) {
            event.preventDefault();
            reportFocus.togglePinEntity(entry.entity);
          }
        }}
      >
        <p class="metric-label">{entry.item.label}</p>
        <div class="metric-value-row">
          <strong
            class="metric-value"
            {@attach fromAction(tooltip, () =>
              entry.metric.available
                ? { text: entry.metric.text, ifClipped: true }
                : "",
            )}
          >
            {#if entry.metric.available}{entry.metric.text}{:else}<UnavailableValue
                reason={entry.metric.reason}
              />{/if}
          </strong>
          {#if entry.item.delta}
            <span
              class="metric-delta"
              data-tone={entry.item.delta_tone ?? "neutral"}
              >{entry.item.delta}</span
            >
          {/if}
        </div>
        <p class="metric-detail">
          <RefText text={entry.item.detail} {...refProps()} />
        </p>
        {#if entry.points}
          <svg
            viewBox="0 0 160 42"
            role="img"
            aria-label={`${entry.item.trend_label}: ${entry.item.trend.join(", ")}`}
          >
            <title>{entry.item.trend_label}</title>
            <line x1="0" x2="160" y1="39" y2="39" stroke="var(--line)" />
            <polygon
              points={area(entry.points)}
              fill="currentColor"
              fill-opacity="0.1"
            />
            <polyline
              points={line(entry.points)}
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linejoin="round"
              stroke-linecap="round"
            />
            <circle
              cx={entry.points.at(-1)[0]}
              cy={entry.points.at(-1)[1]}
              r="3"
              fill="currentColor"
            />
          </svg>
          <p class="trend-label">{entry.item.trend_label}</p>
        {/if}
      </div>
    {/each}
  </div>
{:else if panel.type === "comparison"}
  <div class="comparisons">
    {#each comparisons as entry}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <article
        class={[
          "comparison",
          {
            "entity-item": entry.interactive,
            "entity-active": entry.active,
            "entity-pinned": entry.pinned,
            "entity-dimmed": entry.dimmed,
          },
        ]}
        style:--entity-color={entry.color || undefined}
        data-verdict={entry.item.verdict}
        data-entity={entry.entity || undefined}
        role={entry.interactive ? "button" : undefined}
        tabindex={entry.interactive ? 0 : undefined}
        aria-pressed={entry.interactive ? entry.pinned : undefined}
        onpointerenter={(event) => {
          if (entry.interactive && event.pointerType === "mouse")
            reportFocus.hoverEntity(entry.entity);
        }}
        onpointerleave={(event) => {
          if (entry.interactive && event.pointerType === "mouse")
            reportFocus.clearHoverEntity(entry.entity);
        }}
        onclick={(event) => {
          if (entry.interactive && !shouldIgnoreInteractiveClick(event))
            reportFocus.togglePinEntity(entry.entity);
        }}
        onkeydown={(event) => {
          if (
            entry.interactive &&
            (event.key === "Enter" || event.key === " ")
          ) {
            event.preventDefault();
            reportFocus.togglePinEntity(entry.entity);
          }
        }}
      >
        <div class="comparison-heading">
          <h4>{entry.item.title}</h4>
          <span
            >{entry.item.verdict === "neutral"
              ? "Alternative"
              : entry.item.verdict}</span
          >
        </div>
        <p class="comparison-summary">{entry.item.summary}</p>
        <dl>
          {#each entry.item.attributes as attribute}<div>
              <dt>{attribute.label}</dt>
              <dd>
                {#if metricValue(attribute.value).available}{attribute.value}{:else}<UnavailableValue
                    reason={metricValue(attribute.value).reason}
                  />{/if}
              </dd>
            </div>{/each}
        </dl>
      </article>
    {/each}
  </div>
{/if}

<style>
  .callout {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    padding: 0;
  }
  .callout-symbol {
    display: grid;
    place-items: center;
    flex: none;
    width: 22px;
    height: 22px;
    border: 1px solid var(--line-strong);
    border-radius: 50%;
    font-size: 12px;
    font-weight: 600;
    color: var(--accent-text);
  }
  .callout-label {
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--accent-text);
    margin: 1px 0 3px;
  }
  .callout[data-tone="warning"] .callout-symbol,
  .callout[data-tone="warning"] .callout-label {
    color: var(--warn-text);
  }
  .callout[data-tone="critical"] .callout-symbol,
  .callout[data-tone="critical"] .callout-label {
    color: var(--danger-text);
  }
  .callout-text {
    font-size: 13px;
    line-height: 1.5;
    white-space: pre-line;
  }
  .metrics {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 140px), 1fr));
    gap: 10px 16px;
  }
  .metric {
    min-width: 0;
  }
  .entity-item {
    padding: var(--space-6, 6px) var(--space-8, 8px);
    margin: calc(var(--space-6, 6px) * -1) calc(var(--space-8, 8px) * -1);
    border-radius: var(--radius-md, 8px);
    cursor: pointer;
    transition:
      background-color var(--dur-1, 120ms),
      box-shadow var(--dur-1, 120ms),
      opacity var(--dur-1, 120ms);
  }
  .entity-item:hover {
    background: var(--bg-hover, rgba(128, 128, 128, 0.08));
  }
  .entity-item:focus-visible {
    outline: 2px solid var(--entity-color, var(--accent));
    outline-offset: 1px;
  }
  .entity-item.entity-active {
    background: color-mix(
      in srgb,
      var(--entity-color, var(--accent)) 12%,
      transparent
    );
    box-shadow: inset 0 0 0 1px
      color-mix(in srgb, var(--entity-color, var(--accent)) 45%, transparent);
  }
  .entity-item.entity-pinned {
    background: color-mix(
      in srgb,
      var(--entity-color, var(--accent)) 16%,
      transparent
    );
    box-shadow: inset 0 0 0 1.5px var(--entity-color, var(--accent));
  }
  .entity-item.entity-dimmed {
    opacity: 0.48;
  }
  .metric-label {
    font-size: 11px;
    line-height: 1.3;
    color: var(--fg-muted);
  }
  .metric-value-row {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 6px;
    margin: 2px 0 3px;
    min-width: 0;
  }
  .metric-value {
    display: block;
    font-size: clamp(18px, 1.8vw, 24px);
    letter-spacing: -0.025em;
    line-height: 1.2;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .metric-delta {
    --delta-color: var(--fg-muted);
    display: inline-block;
    padding: 1px 6px;
    border-radius: var(--radius-full, 999px);
    background: color-mix(in srgb, var(--delta-color) 14%, transparent);
    color: var(--delta-color);
    font-size: 11px;
    font-weight: 500;
    line-height: 16px;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .metric-delta[data-tone="positive"] {
    --delta-color: var(--status-ok, var(--ok-text));
  }
  .metric-delta[data-tone="negative"] {
    --delta-color: var(--status-warn, var(--warn-text));
  }
  .metric-detail {
    font-size: 11px;
    line-height: 1.35;
    color: var(--fg-muted);
  }
  .metric svg {
    display: block;
    width: 100%;
    max-width: 200px;
    margin-top: 12px;
    color: var(--accent-text);
  }
  .metric svg {
    overflow: visible;
  }
  .metric[data-tone="positive"] svg,
  .metric[data-tone="positive"] .metric-detail {
    color: var(--ok-text);
  }
  .metric[data-tone="negative"] svg,
  .metric[data-tone="negative"] .metric-detail {
    color: var(--warn-text);
  }
  .trend-label {
    font-size: 10px;
    color: var(--fg-muted);
    margin-top: 4px;
  }
  .comparisons {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
    gap: 24px;
  }
  .comparison {
    min-width: 0;
  }
  .comparison-heading {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  h4 {
    font-size: 16px;
    font-weight: 500;
    letter-spacing: -0.02em;
  }
  .comparison-heading span {
    font-size: 10px;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--fg-muted);
  }
  [data-verdict="recommended"] .comparison-heading span {
    color: var(--accent-text);
  }
  [data-verdict="caution"] .comparison-heading span {
    color: var(--warn-text);
  }
  .comparison-summary {
    font-size: 12px;
    line-height: 1.7;
    color: var(--fg-muted);
    margin: 12px 0;
  }
  dl > div {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    padding: 10px 0;
    border-top: 1px solid var(--line-subtle);
    font-size: 11px;
    line-height: 1.5;
  }
  dt {
    color: var(--fg-muted);
  }
  dd {
    text-align: right;
  }
</style>
