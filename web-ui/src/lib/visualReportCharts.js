// A deliberately bounded, data-only ECharts vocabulary. Never forward a report
// option object to the renderer: validate it, then construct owned options below.
const REPORT_CHART_TYPES = Object.freeze([
  "line",
  "bar",
  "scatter",
  "pie",
  "heatmap",
  "graph",
  "sankey",
  "treemap",
]);
export const REPORT_CHART_LIMITS = Object.freeze({
  series: 12,
  points: 200,
  totalPoints: 1200,
  nodes: 120,
  links: 240,
  depth: 5,
  categories: 12,
  markLines: 6,
  label: 200,
  caption: 2000,
  magnitude: 1e12,
  // Avoid overflowing reciprocal scale factors for subnormal-sized values.
  minNonzeroMagnitude: 1e-100,
  errors: 20,
});
/**
 * Series colours, per palette and per theme.
 *
 * Two rules shape these ramps:
 *
 * 1. **Lightness, not hue alone.** Every ramp descends in relative luminance,
 *    so series stay apart in greyscale, for a colour-blind reader, and in a
 *    printout. This is the live fix: the old ramps put two series 1.01:1 apart
 *    — the same lightness in different hues, which is no separation at all.
 * 2. **Per surface.** Every colour clears 3:1 against the background it is
 *    drawn on (WCAG 1.4.11, the bar for graphical marks).
 *
 * The second rule is groundwork, not a fix for something a reader sees today:
 * `app.css` currently defines one dark token set and the app has no light
 * theme, so only the dark ramps are ever drawn. The old single ramp would have
 * sat at ~1.44:1 on a light surface, which is the bug a light theme would have
 * shipped with. `reportSeriesColors` picks from the actual background, so the
 * day a light theme lands the series colours follow it instead of needing this
 * fixed a second time.
 *
 * The four names are contract — `contracts/visualreport/chart.go` validates
 * them — so the names stay fixed and only the values here change. Each name
 * owns a distinct set of hue families, which is what keeps the four palettes
 * telling apart from one another.
 *
 * `tests/unit/reportChartPalettes.test.js` re-derives every claim above, so a
 * future edit that flattens a ramp fails rather than ships.
 */
export const REPORT_CHART_PALETTES = Object.freeze({
  ocean: Object.freeze({
    dark: [
      "#a5f3fc",
      "#c7d2fe",
      "#c4b5fd",
      "#14b8a6",
      "#3b82f6",
      "#f59e0b",
      "#f472b6",
      "#4ade80",
      "#fb923c",
      "#e879f9",
      "#38bdf8",
      "#a3e635",
    ],
    light: [
      "#0891b2",
      "#0284c7",
      "#2563eb",
      "#4f46e5",
      "#115e59",
      "#4c1d95",
      "#b45309",
      "#be185d",
      "#15803d",
      "#c2410c",
      "#9333ea",
      "#4d7c0f",
    ],
  }),
  forest: Object.freeze({
    dark: [
      "#d9f99d",
      "#bae6fd",
      "#fbbf24",
      "#10b981",
      "#2dd4bf",
      "#818cf8",
      "#fb7185",
      "#c084fc",
      "#f97316",
      "#38bdf8",
      "#facc15",
      "#e879f9",
    ],
    light: [
      "#b45309",
      "#047857",
      "#4f46e5",
      "#0f766e",
      "#3f6212",
      "#0c4a6e",
      "#be123c",
      "#7e22ce",
      "#c2410c",
      "#0369a1",
      "#a16207",
      "#a21caf",
    ],
  }),
  sunset: Object.freeze({
    dark: [
      "#fed7aa",
      "#f0abfc",
      "#f59e0b",
      "#a78bfa",
      "#fb7185",
      "#38bdf8",
      "#4ade80",
      "#facc15",
      "#2dd4bf",
      "#c084fc",
      "#fb923c",
      "#818cf8",
    ],
    light: [
      "#b45309",
      "#be123c",
      "#be185d",
      "#6d28d9",
      "#9a3412",
      "#701a75",
      "#0369a1",
      "#15803d",
      "#0f766e",
      "#4338ca",
      "#c2410c",
      "#a16207",
    ],
  }),
  categorical: Object.freeze({
    dark: [
      "#d9f99d",
      "#f5d0fe",
      "#7dd3fc",
      "#f59e0b",
      "#818cf8",
      "#fb7185",
      "#2dd4bf",
      "#fb923c",
      "#c084fc",
      "#4ade80",
      "#38bdf8",
      "#f472b6",
    ],
    light: [
      "#4d7c0f",
      "#a21caf",
      "#0369a1",
      "#b45309",
      "#be123c",
      "#3730a3",
      "#0f766e",
      "#c2410c",
      "#7e22ce",
      "#15803d",
      "#1d4ed8",
      "#be185d",
    ],
  }),
});

/** WCAG relative luminance of a `#rrggbb` colour. */
export function relativeLuminance(hex) {
  const value = String(hex ?? "").trim();
  if (!/^#[0-9a-f]{6}$/i.test(value)) return NaN;
  const channel = (offset) => {
    const part = Number.parseInt(value.slice(offset, offset + 2), 16) / 255;
    return part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
}

/** WCAG contrast ratio between two `#rrggbb` colours. */
export function contrastRatio(a, b) {
  const first = relativeLuminance(a);
  const second = relativeLuminance(b);
  if (!Number.isFinite(first) || !Number.isFinite(second)) return NaN;
  return (Math.max(first, second) + 0.05) / (Math.min(first, second) + 0.05);
}

/** Neutral muted slate for catch-all "Other" / "Unknown" buckets (WCAG >= 4.4:1). */
export const NEUTRAL_SERIES_COLOR = Object.freeze({
  dark: "#94a3b8",
  light: "#64748b",
});

const RESERVED_NEUTRAL = new Set(["other", "unknown"]);

/** Deterministic FNV-1a 32-bit hash of a normalized series name. */
function fnv1a32(text) {
  let hash = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    hash ^= text.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}

/**
 * Which ramp a surface wants. Derived from the background rather than a theme
 * flag so a workspace that overrides the theme tokens still gets series
 * colours that contrast with whatever surface it actually renders on.
 */
export function reportSeriesColors(palette, background) {
  const ramps = REPORT_CHART_PALETTES[palette] ?? REPORT_CHART_PALETTES.ocean;
  const luminance = relativeLuminance(background);
  const light = Number.isFinite(luminance) ? luminance > 0.5 : false;
  return [...(light ? ramps.light : ramps.dark)];
}

/** Neutral slate colour matching the surface luminance for "Other"/"Unknown". */
export function neutralSeriesColor(background) {
  const luminance = relativeLuminance(background);
  const light = Number.isFinite(luminance) ? luminance > 0.5 : false;
  return light ? NEUTRAL_SERIES_COLOR.light : NEUTRAL_SERIES_COLOR.dark;
}

/**
 * Deterministic, order-independent colour assignment by series/slice/category
 * name. Two-pass collision resolution locks uncontested home slots first so
 * newly added items never cascade-bump unrelated series. "Other" and "Unknown"
 * (case-insensitive) always receive a stable neutral muted tone.
 *
 * @param {Array<string>} names
 * @param {string[]} palette
 * @param {{ neutralColor?: string }} [options]
 * @returns {Map<string, string>}
 */
export function assignSeriesColors(
  names,
  palette,
  { neutralColor = NEUTRAL_SERIES_COLOR.dark } = {},
) {
  const result = new Map();
  if (!Array.isArray(names) || !names.length || !palette?.length) return result;

  const size = palette.length;
  const originalsByNorm = new Map();
  for (const raw of names) {
    const original = String(raw ?? "");
    const norm = original.trim().toLowerCase();
    if (RESERVED_NEUTRAL.has(norm)) {
      result.set(original, neutralColor);
      continue;
    }
    let list = originalsByNorm.get(norm);
    if (!list) {
      list = [];
      originalsByNorm.set(norm, list);
    }
    list.push(original);
  }

  const buckets = new Map();
  for (const norm of originalsByNorm.keys()) {
    const hash = fnv1a32(norm);
    const home = hash % size;
    let bucket = buckets.get(home);
    if (!bucket) {
      bucket = [];
      buckets.set(home, bucket);
    }
    bucket.push({ norm, hash, home });
  }

  const used = new Set();
  const slotByNorm = new Map();

  // Pass 1: lock every uncontested home slot immediately.
  for (const [home, bucket] of buckets) {
    if (bucket.length === 1) {
      used.add(home);
      slotByNorm.set(bucket[0].norm, home);
    }
  }

  // Pass 2: resolve contested buckets in ascending home order; within a bucket
  // sort deterministically by (hash >>> 0, normalizedName).
  const contestedHomes = [...buckets.keys()]
    .filter((home) => buckets.get(home).length > 1)
    .sort((a, b) => a - b);

  for (const home of contestedHomes) {
    const bucket = buckets
      .get(home)
      .slice()
      .sort((a, b) =>
        a.hash !== b.hash
          ? a.hash - b.hash
          : a.norm < b.norm
            ? -1
            : a.norm > b.norm
              ? 1
              : 0,
      );
    for (const item of bucket) {
      let chosen = -1;
      for (let offset = 0; offset < size; offset++) {
        const candidate = (home + offset) % size;
        if (!used.has(candidate)) {
          chosen = candidate;
          used.add(candidate);
          break;
        }
      }
      slotByNorm.set(item.norm, chosen >= 0 ? chosen : home);
    }
  }

  for (const [norm, originals] of originalsByNorm) {
    const hex = palette[slotByNorm.get(norm)];
    for (const original of originals) result.set(original, hex);
  }
  return result;
}
const CARTESIAN = ["line", "bar", "scatter", "heatmap"];
// Literal axis label decoration such as "{value}%" or "$ {value}". ECharts
// interpolates only {value}; braces and markup characters are rejected.
const AXIS_FORMAT = /^[^{}<>]{0,12}\{value\}[^{}<>]{0,12}$/;
const epochMilliseconds = (value) =>
  typeof value === "number" &&
  Number.isFinite(value) &&
  (value === 0 || Math.abs(value) >= REPORT_CHART_LIMITS.minNonzeroMagnitude) &&
  Math.abs(value) <= 8.64e15;
const number = (value) =>
  typeof value === "number" &&
  Number.isFinite(value) &&
  (value === 0 || Math.abs(value) >= REPORT_CHART_LIMITS.minNonzeroMagnitude) &&
  Math.abs(value) <= REPORT_CHART_LIMITS.magnitude;
const record = (value) =>
  value !== null &&
  typeof value === "object" &&
  !Array.isArray(value) &&
  [Object.prototype, null].includes(Object.getPrototypeOf(value));
const axes = (value) =>
  value === undefined ? [] : Array.isArray(value) ? value : [value];

/** Returns bounded diagnostics, without echoing untrusted keys or values. */
export function validateReportChart(data, path = "data") {
  const errors = [];
  const add = (at, message) => {
    if (errors.length < REPORT_CHART_LIMITS.errors)
      errors.push(`${at}: ${message}`);
  };
  const object = (value, at, required, optional = []) => {
    if (!record(value)) {
      add(at, "must be a plain object");
      return false;
    }
    if (required.some((key) => !Object.hasOwn(value, key)))
      add(at, "required fields are missing");
    const allowed = new Set([...required, ...optional]);
    if (
      Object.keys(value).some((key) => !allowed.has(key)) ||
      Object.getOwnPropertySymbols(value).length
    )
      add(at, "contains unsupported fields");
    return true;
  };
  const text = (value, at, max = REPORT_CHART_LIMITS.label, empty = false) => {
    if (
      typeof value !== "string" ||
      value.length > max ||
      (!empty && !value.trim())
    )
      add(
        at,
        `must be ${empty ? "a" : "a nonempty"} string of at most ${max} characters`,
      );
  };
  const numeric = (
    value,
    at,
    min = -REPORT_CHART_LIMITS.magnitude,
    max = REPORT_CHART_LIMITS.magnitude,
  ) => {
    if (!number(value) || value < min || value > max)
      add(at, "must be a finite number in the supported range");
  };
  const enumeration = (value, at, allowed) => {
    if (!allowed.includes(value))
      add(at, `must be one of ${allowed.join(", ")}`);
  };
  const boolean = (value, at) => {
    if (typeof value !== "boolean") add(at, "must be a boolean");
  };
  const array = (value, at, max, min = 0) => {
    if (!Array.isArray(value) || value.length < min || value.length > max) {
      add(at, `must be an array with ${min}–${max} items`);
      return [];
    }
    return value;
  };
  const optional = (value, at, key, check) => {
    if (value[key] !== undefined) check(value[key], `${at}.${key}`);
  };
  const category = (value, at) => {
    if (typeof value === "string") text(value, at);
    else numeric(value, at);
  };
  const percent = (value, at) => {
    if (
      typeof value !== "string" ||
      !/^(?:100|[0-9]{1,2})(?:\.[0-9])?%$/.test(value) ||
      parseFloat(value) > 100
    )
      add(at, "must be a percentage from 0% to 100%");
  };
  if (!object(data, path, ["option"], ["caption", "palette"])) return errors;
  optional(data, path, "caption", (v, p) =>
    text(v, p, REPORT_CHART_LIMITS.caption, true),
  );
  optional(data, path, "palette", (v, p) =>
    enumeration(v, p, Object.keys(REPORT_CHART_PALETTES)),
  );
  const option = data.option;
  const op = `${path}.option`;
  if (
    !object(
      option,
      op,
      ["series"],
      ["xAxis", "yAxis", "legend", "referenceLines"],
    )
  )
    return errors;
  if (
    option.legend !== undefined &&
    object(option.legend, `${op}.legend`, [], ["show"])
  )
    optional(option.legend, `${op}.legend`, "show", boolean);
  for (const dimension of ["xAxis", "yAxis"]) {
    array(axes(option[dimension]), `${op}.${dimension}`, 2).forEach(
      (axis, i) => {
        const at = `${op}.${dimension}[${i}]`;
        if (
          !object(
            axis,
            at,
            ["type"],
            [
              "name",
              "data",
              "position",
              "inverse",
              "axisLabel",
              "min",
              "max",
              "scale",
              "format",
            ],
          )
        )
          return;
        enumeration(axis.type, `${at}.type`, ["category", "value", "time"]);
        optional(axis, at, "name", (v, p) =>
          text(v, p, REPORT_CHART_LIMITS.label, true),
        );
        optional(axis, at, "position", (v, p) =>
          enumeration(
            v,
            p,
            dimension === "xAxis" ? ["top", "bottom"] : ["left", "right"],
          ),
        );
        optional(axis, at, "inverse", boolean);
        if (axis.type === "category") {
          const values = array(
            axis.data,
            `${at}.data`,
            REPORT_CHART_LIMITS.points,
            1,
          );
          values.forEach((v, j) => category(v, `${at}.data[${j}]`));
          if (new Set(values.map(String)).size !== values.length)
            add(`${at}.data`, "category labels must be unique");
          if (["min", "max", "scale"].some((key) => axis[key] !== undefined))
            add(at, "category axes do not accept min, max or scale");
        } else {
          if (axis.data !== undefined)
            add(`${at}.data`, "only category axes accept data");
          const bound = (v, p) => {
            if (axis.type === "time" ? !epochMilliseconds(v) : !number(v))
              add(p, "must be a finite number in the supported range");
          };
          optional(axis, at, "min", bound);
          optional(axis, at, "max", bound);
          optional(axis, at, "scale", boolean);
          if (number(axis.min) && number(axis.max) && axis.min >= axis.max)
            add(at, "min must be smaller than max");
        }
        optional(axis, at, "format", (v, p) => {
          if (axis.type !== "value")
            add(p, "format is supported on value axes only");
          else
            enumeration(v, p, [
              "usd",
              "compact",
              "percent",
              "bytes",
              "duration",
            ]);
        });
        if (
          axis.axisLabel !== undefined &&
          object(
            axis.axisLabel,
            `${at}.axisLabel`,
            [],
            ["show", "rotate", "formatter"],
          )
        ) {
          optional(axis.axisLabel, `${at}.axisLabel`, "show", boolean);
          optional(axis.axisLabel, `${at}.axisLabel`, "rotate", (v, p) =>
            numeric(v, p, -90, 90),
          );
          optional(axis.axisLabel, `${at}.axisLabel`, "formatter", (v, p) => {
            if (axis.format !== undefined)
              add(
                `${at}.format`,
                "format cannot be combined with axisLabel.formatter",
              );
            if (axis.type !== "value")
              add(p, "label formats are supported on value axes only");
            else if (typeof v !== "string" || !AXIS_FORMAT.test(v))
              add(p, "must be literal text around a single {value}");
          });
        }
      },
    );
  }
  let total = 0;
  const series = array(
    option.series,
    `${op}.series`,
    REPORT_CHART_LIMITS.series,
    1,
  );
  const names = new Set();
  series.forEach((item, i) => {
    const at = `${op}.series[${i}]`;
    if (!record(item)) {
      add(at, "must be a plain object");
      return;
    }
    enumeration(item.type, `${at}.type`, REPORT_CHART_TYPES);
    const supported =
      {
        line: [
          "xAxisIndex",
          "yAxisIndex",
          "stack",
          "smooth",
          "step",
          "areaStyle",
          "symbolSize",
          "markLine",
          "dashedAfter",
          "entity",
        ],
        bar: [
          "xAxisIndex",
          "yAxisIndex",
          "stack",
          "barWidth",
          "markLine",
          "entity",
        ],
        scatter: [
          "xAxisIndex",
          "yAxisIndex",
          "symbolSize",
          "markLine",
          "entity",
        ],
        pie: ["radius", "center", "roseType"],
        heatmap: ["xAxisIndex", "yAxisIndex", "showValues"],
        graph: ["layout", "links", "symbolSize", "categories"],
        sankey: ["links", "orient"],
        treemap: [],
      }[item.type] ?? [];
    if (!object(item, at, ["type", "name", "data"], supported)) return;
    text(item.name, `${at}.name`);
    if (names.has(item.name)) add(`${at}.name`, "series names must be unique");
    names.add(item.name);
    optional(item, at, "stack", text);
    for (const key of ["smooth", "showValues"])
      optional(item, at, key, boolean);
    optional(item, at, "step", (v, p) =>
      enumeration(v, p, ["start", "middle", "end"]),
    );
    optional(item, at, "symbolSize", (v, p) => numeric(v, p, 2, 40));
    optional(item, at, "barWidth", (v, p) => numeric(v, p, 1, 80));
    if (item.areaStyle !== undefined)
      object(item.areaStyle, `${at}.areaStyle`, []);
    optional(item, at, "entity", (v, p) => text(v, p, 80));
    const points = array(
      item.data,
      `${at}.data`,
      item.type === "graph" || item.type === "sankey"
        ? REPORT_CHART_LIMITS.nodes
        : REPORT_CHART_LIMITS.points,
      1,
    );
    total += points.length;
    if (CARTESIAN.includes(item.type)) {
      const selected = ["xAxis", "yAxis"].map((dimension) => {
        const index = item[`${dimension}Index`] ?? 0;
        if (!Number.isInteger(index) || index < 0 || index > 1)
          add(`${at}.${dimension}Index`, "must be 0 or 1");
        const axis = axes(option[dimension])[index];
        if (!record(axis))
          add(at, "cartesian series require matching xAxis and yAxis");
        return axis;
      });
      const coordinate = (value, axis, p) => {
        if (value === null) return;
        if (axis?.type === "category") {
          category(value, p);
          if (
            Array.isArray(axis.data) &&
            !axis.data.map(String).includes(String(value))
          )
            add(p, "must match a category label");
        } else if (axis?.type === "time") {
          if (!epochMilliseconds(value))
            add(p, "time coordinates must be valid epoch milliseconds");
        } else numeric(value, p);
      };
      if (item.type === "heatmap") {
        if (selected.some((axis) => axis?.type !== "category"))
          add(at, "heatmaps require two category axes");
        const cells = new Set();
        points.forEach((point, j) => {
          const p = `${at}.data[${j}]`;
          if (!Array.isArray(point) || point.length !== 3) {
            add(p, "must be a column, row, value tuple");
            return;
          }
          point.slice(0, 2).forEach((v, k) => {
            if (
              !Number.isInteger(v) ||
              v < 0 ||
              v >= (selected[k]?.data?.length ?? 0)
            )
              add(p, "cell indices must match the category axes");
          });
          if (point[2] !== null) numeric(point[2], p);
          const key = `${point[0]},${point[1]}`;
          if (cells.has(key)) add(p, "heatmap cells must be unique");
          cells.add(key);
        });
      } else {
        const categorical = selected.findIndex(
          (axis) => axis?.type === "category",
        );
        const categoryCount = selected.filter(
          (axis) => axis?.type === "category",
        ).length;
        points.forEach((point, j) => {
          const p = `${at}.data[${j}]`;
          if (Array.isArray(point)) {
            if (point.length !== 2) add(p, "must be an x, y tuple");
            else
              point.forEach((v, k) => coordinate(v, selected[k], `${p}[${k}]`));
          } else {
            if (point !== null) numeric(point, p);
            if (categoryCount !== 1)
              add(p, "scalar values require exactly one category axis");
            else if (j >= (selected[categorical]?.data?.length ?? 0))
              add(p, "has no matching axis category");
          }
        });
        if (item.stack !== undefined && categoryCount !== 1)
          add(at, "stacked series require exactly one category axis");
      }
      if (item.dashedAfter !== undefined) {
        const p = `${at}.dashedAfter`;
        const axis = selected[0];
        if (axis?.type === "value") numeric(item.dashedAfter, p);
        else if (axis?.type === "time") {
          if (!epochMilliseconds(item.dashedAfter))
            add(p, "time coordinates must be valid epoch milliseconds");
        } else add(p, "dashedAfter requires a value or time xAxis");
      }
      if (
        item.markLine !== undefined &&
        object(item.markLine, `${at}.markLine`, ["data"])
      )
        array(
          item.markLine.data,
          `${at}.markLine.data`,
          REPORT_CHART_LIMITS.markLines,
          1,
        ).forEach((line, j) => {
          const p = `${at}.markLine.data[${j}]`;
          if (!object(line, p, ["name"], ["xAxis", "yAxis"])) return;
          text(line.name, `${p}.name`);
          const dimensions = ["xAxis", "yAxis"].filter(
            (key) => line[key] !== undefined,
          );
          if (dimensions.length !== 1) {
            add(p, "reference lines require exactly one of xAxis or yAxis");
            return;
          }
          const axis = selected[dimensions[0] === "xAxis" ? 0 : 1];
          if (axis?.type === "value") numeric(line[dimensions[0]], p);
          else if (axis?.type === "time") {
            if (!epochMilliseconds(line[dimensions[0]]))
              add(p, "time coordinates must be valid epoch milliseconds");
          } else add(p, "reference lines require a value or time axis");
        });
    } else if (item.type === "pie") {
      points.forEach((point, j) => {
        const p = `${at}.data[${j}]`;
        if (object(point, p, ["name", "value"], ["entity"])) {
          text(point.name, `${p}.name`);
          numeric(point.value, `${p}.value`, 0);
          optional(point, p, "entity", (v, q) => text(v, q, 80));
        }
      });
      if (item.radius !== undefined) {
        if (Array.isArray(item.radius)) {
          array(item.radius, `${at}.radius`, 2, 2).forEach((v) =>
            percent(v, `${at}.radius`),
          );
          if (parseFloat(item.radius[0]) >= parseFloat(item.radius[1]))
            add(
              `${at}.radius`,
              "inner radius must be smaller than outer radius",
            );
        } else percent(item.radius, `${at}.radius`);
      }
      if (item.center !== undefined)
        array(item.center, `${at}.center`, 2, 2).forEach((v) =>
          percent(v, `${at}.center`),
        );
      optional(item, at, "roseType", (v, p) =>
        enumeration(v, p, ["radius", "area"]),
      );
    } else if (item.type === "graph" || item.type === "sankey") {
      const graph = item.type === "graph";
      if (graph) enumeration(item.layout, `${at}.layout`, ["circular", "none"]);
      const categories =
        graph && item.categories !== undefined
          ? array(
              item.categories,
              `${at}.categories`,
              REPORT_CHART_LIMITS.categories,
              1,
            )
          : [];
      const categoryNames = new Set();
      categories.forEach((entry, j) => {
        const p = `${at}.categories[${j}]`;
        if (!object(entry, p, ["name"], ["entity"])) return;
        text(entry.name, `${p}.name`);
        optional(entry, p, "entity", (v, q) => text(v, q, 80));
        if (categoryNames.has(entry.name))
          add(p, "category names must be unique");
        categoryNames.add(entry.name);
      });
      optional(item, at, "orient", (v, p) =>
        enumeration(v, p, ["horizontal", "vertical"]),
      );
      const ids = new Set();
      points.forEach((point, j) => {
        const p = `${at}.data[${j}]`;
        if (
          !object(
            point,
            p,
            graph ? ["id", "name"] : ["name"],
            graph ? ["value", "x", "y", "symbolSize", "category"] : [],
          )
        )
          return;
        text(point.name, `${p}.name`);
        if (graph) text(point.id, `${p}.id`);
        const id = graph ? point.id : point.name;
        if (ids.has(id)) add(p, "nodes must have unique identifiers");
        ids.add(id);
        optional(point, p, "value", numeric);
        optional(point, p, "symbolSize", (v, q) => numeric(v, q, 2, 40));
        optional(point, p, "x", numeric);
        optional(point, p, "y", numeric);
        optional(point, p, "category", (v, q) => {
          if (!Number.isInteger(v) || v < 0 || v >= categories.length)
            add(q, "must index a declared category");
        });
        if (
          graph &&
          item.layout === "none" &&
          (!number(point.x) || !number(point.y))
        )
          add(p, "fixed graph nodes require x and y coordinates");
      });
      const links = array(item.links, `${at}.links`, REPORT_CHART_LIMITS.links);
      const incoming = new Map([...ids].map((id) => [id, 0]));
      const outgoing = new Map([...ids].map((id) => [id, []]));
      links.forEach((link, j) => {
        const p = `${at}.links[${j}]`;
        if (
          !object(
            link,
            p,
            graph ? ["source", "target"] : ["source", "target", "value"],
            graph ? ["value"] : [],
          )
        )
          return;
        text(link.source, `${p}.source`);
        text(link.target, `${p}.target`);
        if (!ids.has(link.source) || !ids.has(link.target))
          add(p, "links must reference existing nodes");
        optional(link, p, "value", (v, q) => numeric(v, q, 0));
        if (outgoing.has(link.source) && incoming.has(link.target)) {
          outgoing.get(link.source).push(link.target);
          incoming.set(link.target, incoming.get(link.target) + 1);
        }
      });
      if (!graph) {
        if (!links.some((link) => number(link?.value) && link.value > 0))
          add(at, "sankey charts require at least one positive flow");
        const queue = [...incoming]
          .filter(([, count]) => count === 0)
          .map(([id]) => id);
        let visited = 0;
        while (queue.length) {
          const id = queue.pop();
          visited += 1;
          for (const next of outgoing.get(id)) {
            incoming.set(next, incoming.get(next) - 1);
            if (incoming.get(next) === 0) queue.push(next);
          }
        }
        if (visited !== ids.size)
          add(at, "sankey links must not contain cycles");
      }
    } else if (item.type === "treemap") {
      let count = 0;
      const visit = (point, p, depth) => {
        count += 1;
        if (
          count > REPORT_CHART_LIMITS.points ||
          depth > REPORT_CHART_LIMITS.depth
        ) {
          add(p, "tree exceeds the node or depth limit");
          return;
        }
        if (!object(point, p, ["name"], ["value", "children"])) return;
        text(point.name, `${p}.name`);
        optional(point, p, "value", (v, q) => numeric(v, q, 0));
        if (point.children !== undefined) {
          if (point.value !== undefined)
            add(p, "branch values are derived from their children");
          array(
            point.children,
            `${p}.children`,
            REPORT_CHART_LIMITS.points,
            1,
          ).forEach((child, j) =>
            visit(child, `${p}.children[${j}]`, depth + 1),
          );
        } else if (!number(point.value))
          add(p, "leaf nodes require a numeric value");
      };
      points.forEach((point, j) => visit(point, `${at}.data[${j}]`, 1));
      total += count - points.length;
    }
  });
  if (total > REPORT_CHART_LIMITS.totalPoints)
    add(`${op}.series`, "exceeds the total point limit");
  if (
    series.some((s) =>
      ["graph", "sankey", "treemap", "heatmap"].includes(s?.type),
    ) &&
    series.length !== 1
  )
    add(
      `${op}.series`,
      "graph, sankey, treemap and heatmap charts require a single series",
    );
  if (
    series.some((s) => s?.type === "pie") &&
    series.some((s) => s?.type !== "pie")
  )
    add(
      `${op}.series`,
      "pie series cannot share a plot with other series types",
    );
  if (option.referenceLines !== undefined) {
    const refPath = `${op}.referenceLines`;
    const hasCartesian = series.some((s) =>
      ["line", "bar", "scatter"].includes(s?.type),
    );
    if (!hasCartesian) {
      add(refPath, "referenceLines require a cartesian chart");
    } else {
      array(option.referenceLines, refPath, 6, 1).forEach((line, i) => {
        const p = `${refPath}[${i}]`;
        if (
          !object(
            line,
            p,
            ["name"],
            ["xAxis", "yAxis", "xAxisIndex", "yAxisIndex"],
          )
        )
          return;
        text(line.name, `${p}.name`);
        const dims = ["xAxis", "yAxis"].filter((d) => line[d] !== undefined);
        if (dims.length !== 1) {
          add(p, "reference lines require exactly one of xAxis or yAxis");
          return;
        }
        const dim = dims[0];
        let idx = 0;
        if (line[`${dim}Index`] !== undefined) {
          const rawIdx = line[`${dim}Index`];
          if (!Number.isInteger(rawIdx) || rawIdx < 0 || rawIdx > 1) {
            add(`${p}.${dim}Index`, "must be 0 or 1");
            return;
          }
          idx = rawIdx;
        }
        const axis = axes(option[dim])[idx];
        if (!axis) {
          add(p, "reference lines require a matching axis");
          return;
        }
        if (axis.type === "value") numeric(line[dim], p);
        else if (axis.type === "time") {
          if (!epochMilliseconds(line[dim]))
            add(p, "time coordinates must be valid epoch milliseconds");
        } else add(p, "reference lines require a value or time axis");
      });
    }
  }
  return errors;
}

const pick = (object, keys) =>
  Object.fromEntries(
    keys
      .filter((key) => object[key] !== undefined)
      .map((key) => [key, object[key]]),
  );
const treeCopy = (node) => ({
  name: node.name,
  ...pick(node, ["value"]),
  ...(node.children ? { children: node.children.map(treeCopy) } : {}),
});

/** Below this chart width the plot takes the space side labels would. */
export const NARROW_CHART_WIDTH = 480;

/**
 * Constructs fresh renderer options. This is the only path from report to
 * ECharts. `narrow` lays the chart out for a phone-width container.
 */
export function buildReportChartOption(
  data,
  appearance = {},
  { narrow = false } = {},
) {
  if (validateReportChart(data).length) return null;
  const input = data.option;
  const theme = {
    fg: "#e8ebf1",
    muted: "#a1a7b4",
    line: "#2a2f3d",
    strong: "#3a4050",
    panel: "#161922",
    bg: "#0b0d12",
  };
  for (const key of Object.keys(theme)) {
    if (
      typeof appearance[key] === "string" &&
      /^#[0-9a-f]{6}$/i.test(appearance[key])
    )
      theme[key] = appearance[key];
  }
  const colors = reportSeriesColors(data.palette ?? "ocean", theme.bg);
  const neutralColor = neutralSeriesColor(theme.bg);
  const seriesColorMap = assignSeriesColors(
    input.series.map((s, i) => String(s?.name ?? `Series ${i + 1}`)),
    colors,
    { neutralColor },
  );
  // Legend placement moved out of the canvas; `reportLegendModel` decides
  // whether one renders and what it lists.
  const axisTooltip = input.series.some(
    (series) =>
      ["line", "bar"].includes(series.type) &&
      !series.data.some((point) => Array.isArray(point)),
  );
  const hasBar = input.series.some((series) => series.type === "bar");
  const crosshairPointer = {
    type: "line",
    lineStyle: { color: theme.strong, width: 1, type: "dashed" },
  };
  const horizontal = axes(input.yAxis)[0]?.type === "category";
  const yNamed = axes(input.yAxis).some((axis) => axis.name);
  // A rotated name costs a phone a fifth of its plot, so there it sits flat
  // above the axis instead.
  const flatName = (axis, index) => ({
    nameLocation: axis.inverse ? "start" : "end",
    nameRotate: 0,
    nameGap: 10,
    nameTextStyle: {
      color: theme.muted,
      fontSize: 11,
      align: axis.position ?? (index ? "right" : "left"),
    },
    nameTruncate: { maxWidth: 140, ellipsis: "…" },
  });
  const timeFormatter = {
    year: "{MMM} {d}",
    month: "{MMM} {d}",
    day: "{MMM} {d}",
    hour: "{HH}:{mm}",
    minute: "{HH}:{mm}",
  };
  const chartAxis = (axis, index, isY) => ({
    ...pick(axis, ["type", "name", "position", "inverse", "min", "max"]),
    ...(axis.data ? { data: axis.data.map(String) } : {}),
    position: axis.position,
    nameLocation: "middle",
    nameGap: 36,
    nameTextStyle: { color: theme.muted, fontSize: 11 },
    ...(narrow && isY ? flatName(axis, index) : {}),
    ...(narrow && !isY ? { nameGap: 28, splitNumber: 4 } : {}),
    ...(!isY && !hasBar && !axisTooltip && index === 0
      ? {
          axisPointer: {
            show: true,
            ...crosshairPointer,
            label: { show: false },
          },
        }
      : {}),
    axisLine: { lineStyle: { color: theme.strong } },
    axisTick: { show: false },
    axisLabel: {
      color: theme.muted,
      fontSize: narrow ? 10 : 11,
      hideOverlap: true,
      width: narrow ? 84 : 110,
      overflow: "truncate",
      ...(!isY && axis.type === "time" ? { formatter: timeFormatter } : {}),
      ...pick(axis.axisLabel ?? {}, ["show", "rotate", "formatter"]),
    },
    splitLine: {
      show: axis.type !== "category" && index === 0,
      lineStyle: { color: theme.line, type: "dashed" },
    },
    scale: axis.scale === true,
  });
  const option = {
    animation: false,
    // Local zone, same as every other time on the page.
    useUTC: false,
    backgroundColor: "transparent",
    color: colors,
    textStyle: { fontFamily: "Inter, sans-serif", color: theme.fg },
    aria: { enabled: true, decal: { show: false } },
    tooltip: {
      trigger: axisTooltip ? "axis" : "item",
      axisPointer: hasBar
        ? {
            type: "shadow",
            shadowStyle: { color: "rgba(255, 255, 255, 0.04)" },
          }
        : crosshairPointer,
      // `html` lets the formatter return a built element rather than a string.
      // Series names are agent-authored, so the builder sets `textContent` and
      // never assembles markup: report strings stay data, never code. The old
      // `richText` mode could not draw a swatch or a two-column row at all.
      renderMode: "html",
      appendToBody: false,
      confine: true,
      backgroundColor: theme.panel,
      borderColor: theme.strong,
      textStyle: { color: theme.fg, fontSize: 12 },
    },
    // The legend is rendered in Svelte, outside the canvas: it has to wrap
    // rather than paginate, its items have to be real buttons, and clicking
    // one has to pin and highlight a series instead of hiding it. None of
    // those are things the built-in legend does.
    legend: { show: false },
    /*
     * Padding for what is actually drawn. These were fixed at the size a
     * named-and-rotated axis label needs on both sides, so a chart with no
     * axis names — which is every series-bound one — spent 80px of a 280px
     * box on empty margin, and on a phone that left a line in a letterbox.
     */
    grid: {
      ...(narrow
        ? {
            // Tick labels and names are laid out inside these bounds, so
            // each gutter is exactly as wide as they need.
            top: yNamed ? 4 : 16,
            right: 10,
            bottom: 4,
            left: 2,
          }
        : {
            top: 16,
            right: 20,
            bottom: axes(input.xAxis)[0]?.name ? 52 : 30,
            left: axes(input.yAxis)[0]?.name ? 52 : 44,
          }),
      outerBoundsMode: "same",
      outerBoundsContain: "all",
    },
    series: (() => {
      const cutoffsByAxis = new Map();
      const spansByAxis = new Map();
      const trackX = (axisIdx, x) => {
        if (typeof x !== "number" || !Number.isFinite(x)) return;
        const prev = spansByAxis.get(axisIdx);
        spansByAxis.set(
          axisIdx,
          prev ? [Math.min(prev[0], x), Math.max(prev[1], x)] : [x, x],
        );
      };
      axes(input.xAxis).forEach((axis, idx) => {
        trackX(idx, axis?.min);
        trackX(idx, axis?.max);
      });
      for (const s of input.series) {
        const idx = s.xAxisIndex ?? 0;
        if (s.type === "line" && typeof s.dashedAfter === "number") {
          if (!cutoffsByAxis.has(idx)) cutoffsByAxis.set(idx, new Set());
          cutoffsByAxis.get(idx).add(s.dashedAfter);
          trackX(idx, s.dashedAfter);
        }
        if (Array.isArray(s.data)) {
          for (const pt of s.data) {
            if (Array.isArray(pt)) trackX(idx, pt[0]);
          }
        }
        if (s.markLine?.data) {
          for (const line of s.markLine.data) trackX(idx, line.xAxis);
        }
      }
      for (const line of input.referenceLines ?? []) {
        if (line.xAxis !== undefined) {
          trackX(line.xAxisIndex ?? 0, line.xAxis);
        }
      }
      const markedFutureAxes = new Set();
      const built = input.series.flatMap((series, seriesIdx) => {
        const seriesColor =
          seriesColorMap.get(String(series?.name ?? `Series ${seriesIdx + 1}`)) ??
          colors[seriesIdx % colors.length];
        const base = { type: series.type, name: series.name, animation: false };
        if (["line", "bar", "scatter", "heatmap"].includes(series.type)) {
          Object.assign(
            base,
            pick(series, [
              "xAxisIndex",
              "yAxisIndex",
              "stack",
              "smooth",
              "step",
              "symbolSize",
              "barWidth",
            ]),
          );
          if (series.markLine)
            base.markLine = {
              silent: true,
              symbol: ["none", "none"],
              lineStyle: {
                color: theme.muted,
                type: "dashed",
                width: 1,
                opacity: 0.7,
              },
              label: {
                color: theme.muted,
                fontSize: 10,
                formatter: "{b}",
                position: "insideEndTop",
                backgroundColor: theme.panel,
                padding: [2, 4],
                borderRadius: 3,
              },
              data: series.markLine.data.map((line) =>
                pick(line, ["name", "xAxis", "yAxis"]),
              ),
            };
          base.data = series.data.map((point) => {
            if (!Array.isArray(point)) return point;
            if (series.type === "heatmap") return [...point];
            const selected = [
              axes(input.xAxis)[series.xAxisIndex ?? 0],
              axes(input.yAxis)[series.yAxisIndex ?? 0],
            ];
            return point.map((value, index) =>
              selected[index]?.type === "category" && value !== null
                ? String(value)
                : value,
            );
          });
          if (series.type === "line") {
            base.connectNulls = false;
            base.showSymbol = series.data.length <= 60;
            base.symbol = "circle";
            base.lineStyle = { width: 2.5 };
            // Hovering/clicking anywhere along a line highlights/pins its whole
            // series; see reportChartEmphasis.js for why ECharts' focus cannot.
            base.triggerEvent = true;
            if (series.areaStyle) base.areaStyle = { opacity: 0.17 };
          }
          if (series.type === "bar") {
            base.barMaxWidth = 44;
            if (!series.stack)
              base.itemStyle = {
                borderRadius: horizontal ? [0, 3, 3, 0] : [3, 3, 0, 0],
              };
          }
          if (series.type === "scatter")
            base.symbolSize = series.symbolSize ?? 9;
          if (series.type !== "heatmap") {
            base.itemStyle = { ...(base.itemStyle ?? {}), color: seriesColor };
            if (series.type === "line")
              base.lineStyle = { ...base.lineStyle, color: seriesColor };
          }
          if (series.type === "line" && series.dashedAfter !== undefined) {
            const cutoff = series.dashedAfter;
            const xIdx = series.xAxisIndex ?? 0;
            const xAxis = axes(input.xAxis)[xIdx];
            const yAxis = axes(input.yAxis)[series.yAxisIndex ?? 0];
            const yCategories =
              yAxis?.type === "category" && Array.isArray(yAxis.data)
                ? yAxis.data.map(String)
                : null;
            const observed = [];
            const projectedTail = [];
            let maxX = -Infinity;
            base.data.forEach((rawPt, idx) => {
              const pt =
                !Array.isArray(rawPt) && yCategories && idx < yCategories.length
                  ? [rawPt, yCategories[idx]]
                  : rawPt;
              if (!Array.isArray(pt) || typeof pt[0] !== "number") return;
              if (pt[0] > maxX) maxX = pt[0];
              if (pt[0] <= cutoff) observed.push(pt);
              else projectedTail.push(pt);
            });
            const futureEnd =
              typeof xAxis?.max === "number" && xAxis.max > cutoff
                ? xAxis.max
                : maxX > cutoff
                  ? maxX
                  : null;
            if (futureEnd !== null && !markedFutureAxes.has(xIdx)) {
              markedFutureAxes.add(xIdx);
              base.markArea = {
                silent: true,
                itemStyle: { color: theme.muted, opacity: 0.05 },
                data: [[{ xAxis: cutoff }, { xAxis: futureEnd }]],
              };
            }
            if (projectedTail.length > 0 && observed.length > 0) {
              const lastObs = observed.at(-1);
              const projected =
                lastObs && lastObs[1] !== null && lastObs[1] !== undefined
                  ? [lastObs, ...projectedTail]
                  : projectedTail;
              base.data = observed;
              base.lineStyle = {
                width: 2,
                type: "solid",
                color: seriesColor,
              };
              const dashed = {
                type: "line",
                name: series.name,
                animation: false,
                ...pick(series, [
                  "xAxisIndex",
                  "yAxisIndex",
                  "smooth",
                  "step",
                  "symbolSize",
                ]),
                connectNulls: false,
                showSymbol: false,
                symbol: "circle",
                data: projected,
                itemStyle: { color: seriesColor },
                lineStyle: {
                  width: 1.5,
                  type: "dashed",
                  opacity: 0.85,
                  color: seriesColor,
                },
                ...(series.areaStyle ? { areaStyle: { opacity: 0.08 } } : {}),
                triggerEvent: true,
              };
              return [base, dashed];
            }
            if (projectedTail.length > 0 && observed.length === 0) {
              base.data = projectedTail;
              base.showSymbol = false;
              base.lineStyle = {
                width: 1.5,
                type: "dashed",
                opacity: 0.85,
                color: seriesColor,
              };
              if (series.areaStyle) base.areaStyle = { opacity: 0.08 };
            }
          }
          if (series.type === "heatmap") {
          base.data = base.data.filter((point) => point[2] !== null);
          base.itemStyle = {
            borderColor: theme.panel,
            borderWidth: 2,
            borderRadius: 3,
          };
          base.label = {
            show: series.showValues ?? series.data.length <= 60,
            color: theme.fg,
            fontSize: 10,
            textShadowColor: "rgba(0, 0, 0, 0.7)",
            textShadowBlur: 3,
          };
        }
      } else if (series.type === "pie") {
        const sliceNames = series.data.map((point, idx) =>
          String(point?.name ?? `Slice ${idx + 1}`),
        );
        const sliceColors = assignSeriesColors(sliceNames, colors, {
          neutralColor,
        });
        base.data = series.data.map((point, idx) => ({
          name: point.name,
          value: point.value,
          itemStyle: {
            color:
              sliceColors.get(sliceNames[idx]) ?? colors[idx % colors.length],
          },
        }));
        Object.assign(base, pick(series, ["roseType"]));
        base.radius = Array.isArray(series.radius)
          ? [...series.radius]
          : (series.radius ?? ["42%", "69%"]);
        base.center = series.center ? [...series.center] : ["50%", "45%"];
        base.stillShowZeroSum = false;
        base.avoidLabelOverlap = true;
        base.label = {
          color: theme.muted,
          fontSize: 11,
          width: 95,
          overflow: "truncate",
          formatter: "{b}  {d}%",
        };
        // The legend under a phone's donut names each slice already, and
        // full labels would run off both sides.
        if (narrow && (input.legend?.show ?? series.data.length > 1))
          Object.assign(base.label, { width: 44, formatter: "{d}%" });
        base.itemStyle = {
          borderColor: theme.panel,
          borderWidth: 3,
          borderRadius: 4,
        };
      } else if (series.type === "graph") {
        base.data = series.data.map((node) => ({
          ...pick(node, [
            "id",
            "name",
            "value",
            "x",
            "y",
            "symbolSize",
            "category",
          ]),
        }));
        if (series.categories) {
          const catNames = series.categories.map((entry, idx) =>
            String(entry?.name ?? `Group ${idx + 1}`),
          );
          const catColors = assignSeriesColors(catNames, colors, {
            neutralColor,
          });
          base.categories = series.categories.map((entry, idx) => ({
            name: entry.name,
            itemStyle: {
              color:
                catColors.get(catNames[idx]) ?? colors[idx % colors.length],
            },
          }));
        }
        base.links = series.links.map((link) =>
          pick(link, ["source", "target", "value"]),
        );
        base.layout = series.layout;
        base.symbolSize = series.symbolSize ?? 20;
        base.roam = false;
        base.draggable = false;
        base.edgeSymbol = ["none", "arrow"];
        base.edgeSymbolSize = 7;
        base.lineStyle = { color: theme.muted, opacity: 0.45, curveness: 0.12 };
        base.itemStyle = { borderColor: theme.panel, borderWidth: 2 };
        base.emphasis = {
          focus: "adjacency",
          lineStyle: { color: theme.fg, opacity: 0.8, width: 2 },
        };
        base.label = {
          show: true,
          position: "right",
          color: theme.fg,
          width: 100,
          overflow: "truncate",
          fontSize: 11,
        };
        base.labelLayout = { hideOverlap: true };
        base.top = "14%";
        base.bottom = "10%";
        base.left = "14%";
        base.right = 128;
      } else if (series.type === "sankey") {
        base.data = series.data.map((node) => ({ name: node.name }));
        base.links = series.links.map((link) =>
          pick(link, ["source", "target", "value"]),
        );
        base.orient = series.orient ?? "horizontal";
        base.draggable = false;
        base.layoutIterations = 24;
        // Bound total spacing independently of node count. A fixed gap can
        // exceed the entire plot height and make ECharts emit negative sizes.
        base.nodeWidth = Math.min(16, 120 / series.data.length);
        base.nodeGap = Math.min(18, 60 / series.data.length);
        base.lineStyle = { color: "gradient", opacity: 0.32, curveness: 0.5 };
        base.itemStyle = { borderWidth: 0, borderRadius: 2 };
        base.emphasis = { focus: "adjacency", lineStyle: { opacity: 0.6 } };
        base.label = {
          color: theme.fg,
          fontSize: 11,
          width: 100,
          overflow: "truncate",
        };
        base.left = "3%";
        base.right = 112;
        base.top = "10%";
        base.bottom = "8%";
      } else if (series.type === "treemap") {
        base.data = series.data.map(treeCopy);
        base.roam = false;
        base.nodeClick = false;
        base.breadcrumb = { show: false };
        base.top = 10;
        base.bottom = 4;
        base.left = 0;
        base.right = 0;
        base.label = { color: theme.fg, fontSize: 12, overflow: "truncate" };
        base.upperLabel = {
          show: true,
          height: 24,
          color: theme.fg,
          fontWeight: 600,
        };
        base.itemStyle = {
          borderColor: theme.panel,
          borderWidth: 2,
          gapWidth: 3,
          borderRadius: 3,
        };
        // Each branch keeps its palette hue; siblings step through translucent
        // tints so light labels stay readable and hierarchy stays visible.
        base.levels = [
          { itemStyle: { borderWidth: 0, gapWidth: 6 } },
          {
            colorAlpha: [0.55, 0.85],
            itemStyle: {
              borderColor: theme.panel,
              borderWidth: 3,
              gapWidth: 3,
            },
          },
          { colorAlpha: [0.45, 0.8], itemStyle: { gapWidth: 2 } },
        ];
      }
      return [base];
      });
      if (input.referenceLines?.length) {
        const makeMarkLine = (lines) => ({
          silent: true,
          symbol: ["none", "none"],
          lineStyle: {
            color: theme.muted,
            type: "dashed",
            width: 1,
            opacity: 0.7,
          },
          label: {
            color: theme.muted,
            fontSize: 10,
            formatter: "{b}",
            position: "insideEndTop",
            backgroundColor: theme.panel,
            padding: [2, 4],
            borderRadius: 3,
          },
          data: lines,
        });
        for (const ref of input.referenceLines) {
          const target =
            built.find(
              (entry) =>
                ["line", "bar", "scatter"].includes(entry.type) &&
                (ref.xAxis !== undefined
                  ? (entry.xAxisIndex ?? 0) === (ref.xAxisIndex ?? 0)
                  : (entry.yAxisIndex ?? 0) === (ref.yAxisIndex ?? 0)),
            ) ??
            built.find((entry) =>
              ["line", "bar", "scatter"].includes(entry.type),
            );
          if (!target) continue;
          const datum = {
            ...pick(ref, ["name", "xAxis", "yAxis"]),
            _structural: true,
          };
          if (target.markLine) {
            target.markLine.data.push(datum);
          } else {
            target.markLine = makeMarkLine([datum]);
          }
        }
      }
      // Suppress colliding vertical xAxis markLine labels in the default
      // overview (within 3% of the axis span), giving structural cutoffs
      // (e.g. "Now") first priority so they stay visible. Selecting a series
      // always reveals its label via seriesEmphasisPatch.
      const labeledByAxis = new Map();
      const verticalLines = [];
      for (const entry of built) {
        if (!entry.markLine?.data?.length) continue;
        const axisIdx = entry.xAxisIndex ?? 0;
        const cutoffs = cutoffsByAxis.get(axisIdx);
        for (const line of entry.markLine.data) {
          if (typeof line.xAxis !== "number") continue;
          const structural =
            Boolean(line._structural) || Boolean(cutoffs?.has(line.xAxis));
          if (!structural) line.lineStyle = { opacity: 0.55 };
          verticalLines.push({ axisIdx, line, structural });
        }
      }
      verticalLines.sort((a, b) => Number(b.structural) - Number(a.structural));
      for (const { axisIdx, line } of verticalLines) {
        const bounds = spansByAxis.get(axisIdx);
        const threshold =
          bounds && bounds[1] > bounds[0] ? (bounds[1] - bounds[0]) * 0.03 : 0;
        const labeled = labeledByAxis.get(axisIdx) ?? [];
        if (
          threshold > 0 &&
          labeled.some((x) => Math.abs(line.xAxis - x) <= threshold)
        ) {
          line.label = { show: false };
        } else {
          labeled.push(line.xAxis);
          labeledByAxis.set(axisIdx, labeled);
        }
      }
      return built;
    })(),
  };
  if (input.series.some((series) => CARTESIAN.includes(series.type))) {
    option.xAxis = axes(input.xAxis).map((axis, i) => chartAxis(axis, i, false));
    option.yAxis = axes(input.yAxis).map((axis, i) => chartAxis(axis, i, true));
  }
  if (input.series[0].type === "heatmap") {
    const values = input.series[0].data.map((point) => point[2]).filter(number);
    const min = Math.min(0, ...values),
      max = Math.max(0, ...values);
    option.visualMap = {
      min,
      max: max === min ? min + 1 : max,
      orient: "horizontal",
      left: "center",
      bottom: 0,
      calculable: false,
      itemWidth: 10,
      itemHeight: 160,
      text: [String(max === min ? min + 1 : max), String(min)],
      textGap: 8,
      textStyle: { color: theme.muted, fontSize: 10 },
      inRange: { color: ["#24334d", colors[1], colors[0]] },
    };
    option.legend.show = false;
    option.grid.bottom = 78;
  }
  return option;
}

/** An ordinary semantic table is always available, including without JavaScript. */
export function reportChartRows(data) {
  const columns = ["Series", "Item / relationship", "X", "Y", "Value"];
  if (validateReportChart(data).length) return { columns, rows: [] };
  const rows = [];
  const display = (value) =>
    value === null || value === undefined ? "No observation" : String(value);
  for (const series of data.option.series) {
    const x = axes(data.option.xAxis)[series.xAxisIndex ?? 0];
    const y = axes(data.option.yAxis)[series.yAxisIndex ?? 0];
    if (series.type === "treemap") {
      const visit = (nodes, parents = []) =>
        nodes.forEach((node) => {
          const names = [...parents, node.name];
          rows.push([
            series.name,
            names.join(" / "),
            "",
            "",
            node.value === undefined ? "Sum of children" : display(node.value),
          ]);
          if (node.children) visit(node.children, names);
        });
      visit(series.data);
    } else if (series.type === "sankey" || series.type === "graph") {
      const names = new Map(
        series.data.map((node) => [node.id ?? node.name, node.name]),
      );
      series.data.forEach((node) =>
        rows.push([
          series.name,
          node.category === undefined
            ? node.name
            : `${node.name} (${series.categories[node.category].name})`,
          node.x === undefined ? "" : display(node.x),
          node.y === undefined ? "" : display(node.y),
          node.value === undefined ? "" : display(node.value),
        ]),
      );
      series.links.forEach((link) =>
        rows.push([
          series.name,
          `${names.get(link.source)} → ${names.get(link.target)}`,
          "",
          "",
          link.value === undefined ? "" : display(link.value),
        ]),
      );
    } else {
      series.data.forEach((point, index) => {
        if (series.type === "pie")
          rows.push([series.name, point.name, "", "", display(point.value)]);
        else if (series.type === "heatmap")
          rows.push([
            series.name,
            "",
            display(x.data[point[0]]),
            display(y.data[point[1]]),
            display(point[2]),
          ]);
        else if (Array.isArray(point))
          rows.push([
            series.name,
            String(index + 1),
            display(point[0]),
            display(point[1]),
            "",
          ]);
        else if (y?.type === "category")
          rows.push([
            series.name,
            String(index + 1),
            display(point),
            display(y.data[index]),
            "",
          ]);
        else
          rows.push([
            series.name,
            String(index + 1),
            display(x?.data?.[index] ?? index + 1),
            display(point),
            "",
          ]);
      });
    }
    for (const line of series.markLine?.data ?? [])
      rows.push([
        series.name,
        `Reference: ${line.name}`,
        line.xAxis === undefined ? "" : display(line.xAxis),
        line.yAxis === undefined ? "" : display(line.yAxis),
        "",
      ]);
  }
  for (const line of data.option.referenceLines ?? [])
    rows.push([
      "Chart",
      `Reference: ${line.name}`,
      line.xAxis === undefined ? "" : display(line.xAxis),
      line.yAxis === undefined ? "" : display(line.yAxis),
      "",
    ]);
  return { columns, rows };
}
