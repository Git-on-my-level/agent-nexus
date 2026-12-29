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
  return { unavailable, stale, truncated: Boolean(truncated), text };
}

/**
 * When at least two normal panels (and at least half of the report's panels)
 * share identical provenance metadata, surface it once at the report level
 * instead of repeating the same header line on every card.
 */
export function commonSnapshotProvenance(panels, now, sources = []) {
  if (!Array.isArray(panels) || panels.length < 2) return "";
  const counts = new Map();
  let bestText = "";
  let bestCount = 0;
  for (const panel of panels) {
    if (!panel || !panel.data || !Object.keys(panel.data).length) continue;
    const status = snapshotStatus(panel, now, sources);
    if (
      status.unavailable ||
      status.stale ||
      status.truncated ||
      !status.text ||
      status.text === "Age unknown"
    ) {
      continue;
    }
    const next = (counts.get(status.text) ?? 0) + 1;
    counts.set(status.text, next);
    if (next > bestCount) {
      bestCount = next;
      bestText = status.text;
    }
  }
  return bestCount >= 2 && bestCount * 2 >= panels.length ? bestText : "";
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

/** Client-side trailing category slice for `switch` items with `slice_last`. */
export function slicePanelData(type, data, sliceLast) {
  if (!Number.isInteger(sliceLast) || sliceLast <= 0 || !data) return data;
  if (type === "metric-chart" && Array.isArray(data.points)) {
    if (data.points.length <= sliceLast) return data;
    return { ...data, points: data.points.slice(-sliceLast) };
  }
  if (type !== "chart" || !data.option || !Array.isArray(data.option.series)) {
    return data;
  }
  const opt = data.option;
  const axes = [];
  for (const dim of ["xAxis", "yAxis"]) {
    const raw = opt[dim];
    if (!raw) continue;
    const list = Array.isArray(raw) ? raw : [raw];
    list.forEach((axis, idx) => {
      if (axis?.type === "category" && Array.isArray(axis.data)) {
        axes.push({ dim, idx, isArray: Array.isArray(raw), axis });
      }
    });
  }
  if (axes.length !== 1) return data;
  const target = axes[0];
  const origLabels = target.axis.data;
  const total = origLabels.length;
  if (total <= sliceLast) return data;
  const offset = total - sliceLast;
  const slicedLabels = origLabels.slice(offset);
  const allowed = new Set(slicedLabels.map(String));
  const nextAxis = { ...target.axis, data: slicedLabels };
  const nextDimValue = target.isArray
    ? opt[target.dim].map((a, i) => (i === target.idx ? nextAxis : a))
    : nextAxis;
  const pairIndex = target.dim === "xAxis" ? 0 : 1;
  const indexKey = `${target.dim}Index`;
  const emptyTuple =
    pairIndex === 0 ? [slicedLabels[0], null] : [null, slicedLabels[0]];
  const nextSeries = opt.series.map((s) => {
    if (
      !["line", "bar", "scatter"].includes(s?.type) ||
      !Array.isArray(s.data) ||
      (s[indexKey] ?? 0) !== target.idx
    ) {
      return s;
    }
    const hasTuples = s.data.some(Array.isArray);
    if (!hasTuples) {
      const sliced = s.data.slice(offset);
      return { ...s, data: sliced.length ? sliced : [null] };
    }
    const filtered = [];
    for (let i = 0; i < s.data.length; i++) {
      const pt = s.data[i];
      if (Array.isArray(pt)) {
        if (pt[pairIndex] != null && allowed.has(String(pt[pairIndex]))) {
          filtered.push(pt);
        }
      } else if (i >= offset && i < total) {
        filtered.push(
          pairIndex === 0 ? [origLabels[i], pt] : [pt, origLabels[i]],
        );
      }
    }
    return { ...s, data: filtered.length ? filtered : [emptyTuple] };
  });
  return {
    ...data,
    option: {
      ...opt,
      [target.dim]: nextDimValue,
      series: nextSeries,
    },
  };
}
