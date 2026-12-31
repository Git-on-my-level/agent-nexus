/**
 * Highlighting one logical series on a line, bar or scatter chart.
 *
 * ECharts' own `emphasis.focus: "series"` works per rendered series. A
 * `dashedAfter` line is drawn as two (observed, then projected) that share a
 * name, so each half blurred the other and every line vanished. These patches
 * key on the series name instead: both halves stay crisp, the rest dim.
 *
 * Series-owned vertical `markLine` events follow the same rule: the active
 * series' event line lights up in the series' colour (with its localized time
 * on time axes), muted series' event lines dim and hide their labels, and
 * structural lines (`yAxis` limits or `dashedAfter` cutoffs like "Now") stay
 * softly neutral.
 */

/** Unselected series stay readable behind the selected one. */
export const MUTED_OPACITY = 0.22;

const ACTIVE_WIDTH = { solid: 3, dashed: 2.5 };

const MARKLINE_TIME_FMT = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
});

/** Local short date/time for an active time-axis `markLine` label. */
export function formatMarkLineTime(ms) {
  return MARKLINE_TIME_FMT.format(new Date(ms));
}

/** Series types highlighted by name here; the others use ECharts' actions. */
export const highlightsByName = (series) =>
  ["line", "bar", "scatter"].includes(series?.type);

function collectCutoffs(series, supplied) {
  const byAxis = new Map();
  const add = (idx, value) => {
    if (typeof value !== "number" || !Number.isFinite(value)) return;
    if (!byAxis.has(idx)) byAxis.set(idx, new Set());
    byAxis.get(idx).add(value);
  };
  if (supplied instanceof Map) {
    for (const [idx, values] of supplied) {
      for (const value of values) add(idx, value);
    }
  }
  for (const entry of series) {
    const start = entry.markArea?.data?.[0]?.[0]?.xAxis;
    if (typeof start === "number") add(entry.xAxisIndex ?? 0, start);
  }
  return byAxis;
}

function markLinePatch(entry, { active, hasActive, color, isTimeAxis, cutoffs }) {
  const ml = entry.markLine;
  const mutedColor = ml.lineStyle?.color ?? "#a1a7b4";
  const baseZ = ml.z ?? 5;
  if (!hasActive) {
    return {
      z: baseZ,
      data: ml.data.map((line) => {
        const structural =
          Boolean(line._structural) ||
          line.yAxis !== undefined ||
          (typeof line.xAxis === "number" && Boolean(cutoffs?.has(line.xAxis)));
        return {
          ...line,
          lineStyle: {
            color: mutedColor,
            type: "dashed",
            width: 1,
            opacity: line.lineStyle?.opacity ?? (structural ? 0.7 : 0.55),
          },
          label: {
            show: line.label?.show !== false,
            color: mutedColor,
            fontWeight: 400,
            formatter: "{b}",
          },
        };
      }),
    };
  }

  let hasActiveEvent = false;
  const data = ml.data.map((line) => {
    const structural =
      Boolean(line._structural) ||
      line.yAxis !== undefined ||
      (typeof line.xAxis === "number" && Boolean(cutoffs?.has(line.xAxis)));
    if (structural) {
      return {
        ...line,
        lineStyle: { color: mutedColor, type: "dashed", width: 1, opacity: 0.45 },
        label: {
          show: true,
          color: mutedColor,
          fontWeight: 400,
          formatter: "{b}",
        },
      };
    }
    if (active) {
      hasActiveEvent = true;
      const formatter =
        isTimeAxis && typeof line.xAxis === "number" && Number.isFinite(line.xAxis)
          ? `${line.name} · ${formatMarkLineTime(line.xAxis)}`
          : "{b}";
      return {
        ...line,
        lineStyle: { color, type: "dashed", width: 2, opacity: 1 },
        label: {
          show: true,
          color,
          fontWeight: 600,
          formatter,
        },
      };
    }
    return {
      ...line,
      lineStyle: { color: mutedColor, type: "dashed", width: 1, opacity: 0.12 },
      label: { show: false },
    };
  });

  return { z: hasActiveEvent ? 10 : baseZ, data };
}

/**
 * Merge patches, one per rendered series, for `setOption({ series })`.
 * An empty `activeNames` restores every series to how it was built.
 *
 * Accepts a single series name string, a Set/iterable of active series names
 * (for cross-panel entity highlighting when multiple series share one entity),
 * or an empty value.
 *
 * @param {{ series: Array<object>, color: string[], xAxis?: object | Array<object> }} option the drawn option
 * @param {string | Iterable<string> | null | undefined} activeNames
 * @param {{ cutoffs?: Map<number, Set<number>> }} [context]
 */
export function seriesEmphasisPatch(option, activeNames, { cutoffs } = {}) {
  const { series, color: palette } = option;
  const activeSet =
    typeof activeNames === "string"
      ? activeNames
        ? new Set([activeNames])
        : new Set()
      : activeNames
        ? new Set([...activeNames].filter(Boolean))
        : new Set();
  const hasActive = activeSet.size > 0;
  const names = [...new Set(series.map((entry) => entry.name))];
  const xAxes = Array.isArray(option.xAxis)
    ? option.xAxis
    : option.xAxis
      ? [option.xAxis]
      : [];
  const cutoffsByAxis = collectCutoffs(series, cutoffs);

  return series.map((entry) => {
    const active = hasActive && activeSet.has(entry.name);
    const fade = hasActive && !active ? MUTED_OPACITY : 1;
    const color =
      entry.lineStyle?.color ??
      entry.itemStyle?.color ??
      palette[names.indexOf(entry.name) % palette.length];
    const patch = { itemStyle: { opacity: fade } };
    if (entry.markLine?.data?.length) {
      const axisIdx = entry.xAxisIndex ?? 0;
      patch.markLine = markLinePatch(entry, {
        active,
        hasActive,
        color,
        isTimeAxis: xAxes[axisIdx]?.type === "time",
        cutoffs: cutoffsByAxis.get(axisIdx),
      });
    }
    if (entry.type !== "line") return patch;
    const { width, type = "solid", opacity = 1 } = entry.lineStyle;
    const lineWidth = active ? ACTIVE_WIDTH[type] : width;
    patch.lineStyle = {
      width: lineWidth,
      opacity: hasActive ? fade : opacity,
    };
    // ECharts also emphasizes the half under the pointer, and every line the
    // axis pointer crosses: neither may look different from its series.
    patch.emphasis = { lineStyle: { width: lineWidth, color } };
    if (entry.areaStyle)
      patch.areaStyle = { opacity: entry.areaStyle.opacity * fade };
    return patch;
  });
}
