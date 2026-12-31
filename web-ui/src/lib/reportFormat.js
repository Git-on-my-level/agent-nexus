/**
 * Semantic axis and tooltip value formatting for `anx.visual-report` value axes.
 *
 * Agents author raw numbers alongside `format: "usd" | "compact" | "percent" |
 * "bytes" | "duration"` on a value axis; both ECharts axis ticks and tooltip
 * readouts format cleanly across dynamic scales (including `slice_last`).
 */

export const VALUE_AXIS_FORMATS = [
  "usd",
  "compact",
  "percent",
  "bytes",
  "duration",
];

function trimFixed(value, digits) {
  return value.toFixed(digits).replace(/\.0+$/, "").replace(/(\.\d*[1-9])0+$/, "$1");
}

function compactMagnitude(abs) {
  const units = [
    [1e12, "T"],
    [1e9, "B"],
    [1e6, "M"],
    [1e3, "k"],
  ];
  for (const [scale, suffix] of units) {
    if (abs >= scale) {
      const scaled = abs / scale;
      const digits = scaled >= 100 ? 0 : 1;
      return `${trimFixed(scaled, digits)}${suffix}`;
    }
  }
  return null;
}

/**
 * Format a finite number according to a semantic visual-report axis format.
 * Returns null if `format` is unrecognized or `value` is not finite.
 *
 * @param {number} value
 * @param {string | null | undefined} format
 * @returns {string | null}
 */
export function formatAxisValue(value, format) {
  if (typeof value !== "number" || !Number.isFinite(value) || !format) {
    return null;
  }
  const neg = value < 0;
  const sign = neg ? "-" : "";
  const abs = Math.abs(value);

  switch (format) {
    case "usd": {
      if (abs === 0) return "$0";
      const scaled = compactMagnitude(abs);
      if (scaled) return `${sign}$${scaled}`;
      if (Number.isInteger(abs)) {
        return `${sign}$${new Intl.NumberFormat("en-US").format(abs)}`;
      }
      return `${sign}$${abs.toFixed(2)}`;
    }
    case "compact": {
      if (abs === 0) return "0";
      const scaled = compactMagnitude(abs);
      if (scaled) return `${sign}${scaled}`;
      if (Number.isInteger(abs)) {
        return `${sign}${new Intl.NumberFormat("en-US").format(abs)}`;
      }
      const digits = abs >= 10 ? 1 : 2;
      return `${sign}${trimFixed(abs, digits)}`;
    }
    case "percent": {
      if (abs === 0) return "0%";
      if (Number.isInteger(abs)) return `${sign}${abs}%`;
      const digits = abs >= 1 ? 1 : 2;
      return `${sign}${trimFixed(abs, digits)}%`;
    }
    case "bytes": {
      if (abs === 0) return "0 B";
      const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
      let idx = 0;
      let scaled = abs;
      while (scaled >= 1024 && idx < units.length - 1) {
        scaled /= 1024;
        idx += 1;
      }
      if (idx === 0) return `${sign}${Math.round(scaled)} B`;
      const digits = scaled >= 100 ? 0 : 1;
      return `${sign}${trimFixed(scaled, digits)} ${units[idx]}`;
    }
    case "duration": {
      if (abs === 0) return "0s";
      if (abs < 1) return `${sign}${Math.round(abs * 1000)}ms`;
      if (abs < 60) {
        return `${sign}${Number.isInteger(abs) ? abs : trimFixed(abs, 1)}s`;
      }
      const totalSeconds = Math.round(abs);
      const days = Math.floor(totalSeconds / 86400);
      const hours = Math.floor((totalSeconds % 86400) / 3600);
      const mins = Math.floor((totalSeconds % 3600) / 60);
      const secs = totalSeconds % 60;
      if (days > 0) return hours > 0 ? `${sign}${days}d ${hours}h` : `${sign}${days}d`;
      if (hours > 0) return mins > 0 ? `${sign}${hours}h ${mins}m` : `${sign}${hours}h`;
      return secs > 0 ? `${sign}${mins}m ${secs}s` : `${sign}${mins}m`;
    }
    default:
      return null;
  }
}

/**
 * Resolve each series' semantic value-axis format (from `yAxis` for normal
 * charts, or `xAxis` for horizontal bar charts where `yAxis` is categorical).
 *
 * @param {object} data validated chart panel data
 * @returns {Map<number, string>} map of rendered series index -> format
 */
export function seriesValueFormats(data) {
  const result = new Map();
  const opt = data?.option;
  if (!opt || !Array.isArray(opt.series)) return result;
  const xAxes = Array.isArray(opt.xAxis)
    ? opt.xAxis
    : opt.xAxis
      ? [opt.xAxis]
      : [];
  const yAxes = Array.isArray(opt.yAxis)
    ? opt.yAxis
    : opt.yAxis
      ? [opt.yAxis]
      : [];
  opt.series.forEach((s, idx) => {
    const yAxis = yAxes[s?.yAxisIndex ?? 0];
    const xAxis = xAxes[s?.xAxisIndex ?? 0];
    const fmt =
      (yAxis?.type === "value" && yAxis.format) ||
      (xAxis?.type === "value" && xAxis.format) ||
      "";
    if (fmt) result.set(idx, fmt);
  });
  return result;
}

/**
 * Resolve each series' semantic value-axis format keyed by both series name
 * and index so `dashedAfter` split halves share their series' format.
 *
 * @param {object} data validated chart panel data
 * @returns {Map<string | number, string>}
 */
export function seriesValueFormatsByName(data) {
  const result = new Map();
  const opt = data?.option;
  if (!opt || !Array.isArray(opt.series)) return result;
  const byIndex = seriesValueFormats(data);
  opt.series.forEach((s, idx) => {
    const fmt = byIndex.get(idx);
    if (!fmt) return;
    result.set(idx, fmt);
    if (typeof s?.name === "string" && s.name) result.set(s.name, fmt);
  });
  return result;
}

/**
 * Return an ECharts option shallow-copied with `axisLabel.formatter` functions
 * attached for any value axis carrying semantic `format`. Called at
 * `instance.setOption(...)` so `buildReportChartOption` stays pure and
 * JSON-serializable.
 *
 * @param {object | null} option built ECharts option
 * @param {object | null} data validated chart panel data
 */
export function applyAxisFormatters(option, data) {
  if (!option || !data?.option) return option;
  const patchAxes = (builtAxes, rawAxes) => {
    if (!Array.isArray(builtAxes)) return builtAxes;
    const source = Array.isArray(rawAxes) ? rawAxes : rawAxes ? [rawAxes] : [];
    let changed = false;
    const next = builtAxes.map((axis, idx) => {
      const fmt = source[idx]?.type === "value" ? source[idx]?.format : "";
      if (!fmt || axis?.axisLabel?.formatter) return axis;
      changed = true;
      return {
        ...axis,
        axisLabel: {
          ...axis.axisLabel,
          formatter: (value) => formatAxisValue(value, fmt) ?? String(value),
        },
      };
    });
    return changed ? next : builtAxes;
  };
  const nextX = patchAxes(option.xAxis, data.option.xAxis);
  const nextY = patchAxes(option.yAxis, data.option.yAxis);
  if (nextX === option.xAxis && nextY === option.yAxis) return option;
  return { ...option, xAxis: nextX, yAxis: nextY };
}
