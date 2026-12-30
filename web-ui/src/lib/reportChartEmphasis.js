/**
 * Highlighting one logical series on a line, bar or scatter chart.
 *
 * ECharts' own `emphasis.focus: "series"` works per rendered series. A
 * `dashedAfter` line is drawn as two (observed, then projected) that share a
 * name, so each half blurred the other and every line vanished. These patches
 * key on the series name instead: both halves stay crisp, the rest dim.
 */

/** Unselected series stay readable behind the selected one. */
export const MUTED_OPACITY = 0.22;

const ACTIVE_WIDTH = { solid: 3, dashed: 2.5 };

/** Series types highlighted by name here; the others use ECharts' actions. */
export const highlightsByName = (series) =>
  ["line", "bar", "scatter"].includes(series?.type);

/**
 * Merge patches, one per rendered series, for `setOption({ series })`.
 * An empty `activeName` restores every series to how it was built.
 *
 * @param {{ series: Array<object>, color: string[] }} option the drawn option
 * @param {string} activeName
 */
export function seriesEmphasisPatch({ series, color: palette }, activeName) {
  const names = [...new Set(series.map((entry) => entry.name))];
  return series.map((entry) => {
    const active = Boolean(activeName) && entry.name === activeName;
    const fade = activeName && !active ? MUTED_OPACITY : 1;
    const patch = { itemStyle: { opacity: fade } };
    if (entry.type !== "line") return patch;
    const { width, type = "solid", opacity = 1 } = entry.lineStyle;
    const lineWidth = active ? ACTIVE_WIDTH[type] : width;
    const color = palette[names.indexOf(entry.name) % palette.length];
    patch.lineStyle = {
      width: lineWidth,
      opacity: activeName ? fade : opacity,
    };
    // ECharts also emphasizes the half under the pointer, and every line the
    // axis pointer crosses: neither may look different from its series.
    patch.emphasis = { lineStyle: { width: lineWidth, color } };
    if (entry.areaStyle)
      patch.areaStyle = { opacity: entry.areaStyle.opacity * fade };
    return patch;
  });
}
