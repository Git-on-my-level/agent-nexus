import { formatAgo } from "./time/format.js";

/** @typedef {(refs: string[]) => Promise<{items: object[]}>} ResolveRefs */

export function snapshotStatus(panel, now, sources = []) {
  const provenance = panel.provenance;
  const observed = panel.observed_at ?? provenance?.observed_at;
  const seconds = panel.age_seconds ?? provenance?.age_seconds;
  const age = formatAgo(
    observed ?? (Number.isFinite(seconds) ? now - seconds * 1000 : null),
    now,
  );
  const states = [panel.status, panel.freshness];
  const unavailable =
    states.includes("unavailable") || panel.unavailable === true;
  const stale =
    states.includes("stale") ||
    panel.stale === true ||
    Date.parse(panel.fresh_until) < now;
  const truncated =
    states.includes("truncated") || panel.truncated || panel.data?.truncated;
  const labels = (panel.source_ids ?? []).map(
    (id) => sources.find((source) => source.id === id)?.label ?? id,
  );
  const text = [
    unavailable && "Unavailable",
    stale && "Stale",
    truncated && "Truncated",
    age || "Age unknown",
    typeof provenance === "string" ? provenance : provenance?.label,
    panel.author,
    ...labels,
  ]
    .filter(Boolean)
    .join(" · ");
  return { unavailable, stale, text };
}

export function metricChartData({ points, label, unit, illustrative }) {
  return {
    caption: illustrative ? "Illustrative data" : "",
    option: {
      xAxis: { type: "category", data: points.map((point) => point.label) },
      yAxis: { type: "value", ...(unit && { name: unit }) },
      series: [
        {
          type: "bar",
          name: label || "Value",
          data: points.map((point) => point.value ?? null),
        },
      ],
    },
  };
}
