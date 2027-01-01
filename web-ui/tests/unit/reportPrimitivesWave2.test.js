// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { getInstanceByDom } from "echarts/core";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import SnapshotReport from "../../src/lib/components/reports/SnapshotReport.svelte";
import { seriesEmphasisPatch } from "../../src/lib/reportChartEmphasis.js";
import { reportTooltipModel } from "../../src/lib/reportChartInteraction.js";
import {
  applyAxisFormatters,
  formatAxisValue,
  seriesValueFormatsByName,
} from "../../src/lib/reportFormat.js";
import {
  filterTableRows,
  parseSortableValue,
  sortTableRows,
  sparklineGeometry,
} from "../../src/lib/reportTable.js";
import {
  buildReportChartOption,
  validateReportChart,
} from "../../src/lib/visualReportCharts.js";
import { validateSnapshotReport } from "../../src/lib/visualReports.js";

const NOW = 1798497600000;
const HOUR = 3_600_000;

function baseReport(panels) {
  return {
    kind: "anx.visual-report",
    schema_version: 1,
    title: "Capacity Overview",
    summary: "Wave 2 primitives test report.",
    generated_at: "2026-12-31T12:00:00Z",
    projects: [
      {
        id: "fleet",
        title: "Fleet",
        summary: "Telemetry",
        outcome: "Healthy",
      },
    ],
    sources: [
      {
        id: "s1",
        label: "Telemetry",
        kind: "metrics",
        url: "https://example.com/metrics",
        observed_at: "2026-12-31T12:00:00Z",
      },
    ],
    panels,
  };
}

function panel(id, type, data) {
  return {
    id,
    project_id: "fleet",
    type,
    title: id,
    author: "agent",
    provenance: "reported",
    observed_at: "2026-12-31T12:00:00Z",
    freshness: "current",
    source_ids: ["s1"],
    data,
  };
}

describe("Wave 2 validator parity", () => {
  it("accepts spark cells, metric-strip delta, value axis format, and chart referenceLines", () => {
    const report = baseReport([
      panel("kpis", "metric-strip", {
        items: [
          {
            label: "Monthly Spend",
            value: "$30.6k",
            detail: "30d rolling",
            delta: "+18% WoW",
            delta_tone: "positive",
            entity: "claude-1",
          },
        ],
      }),
      panel("tbl", "table", {
        columns: ["Account", "7d Trend", "Budget"],
        rows: [
          {
            entity: "claude-1",
            source_ids: ["s1"],
            cells: [
              "claude-1",
              {
                spark: [12, 18, 15, 29, 44],
                label: "+24%",
                tone: "positive",
              },
              { meter: 0.72, label: "72%", tone: "warning" },
            ],
          },
        ],
      }),
      panel("spend-chart", "chart", {
        option: {
          xAxis: { type: "time" },
          yAxis: { type: "value", format: "usd" },
          referenceLines: [
            { name: "Now", xAxis: NOW },
            { name: "Budget cap", yAxis: 35000 },
          ],
          series: [
            {
              type: "line",
              name: "claude-1",
              entity: "claude-1",
              data: [
                [NOW - 2 * HOUR, 18000],
                [NOW - HOUR, 24000],
                [NOW, 30625],
              ],
            },
          ],
        },
      }),
    ]);

    const res = validateSnapshotReport(report);
    expect(res.errors).toEqual([]);
    expect(res.valid).toBe(true);
  });

  it("rejects invalid spark, delta, format, and referenceLines payloads", () => {
    const bad = baseReport([
      panel("kpis", "metric-strip", {
        items: [
          {
            label: "Spend",
            value: "$10",
            detail: "x",
            delta_tone: "positive",
          },
        ],
      }),
      panel("tbl", "table", {
        columns: ["Trend"],
        rows: [
          {
            source_ids: ["s1"],
            cells: [{ spark: [1], label: "x" }],
          },
        ],
      }),
      panel("chart-bad-fmt", "chart", {
        option: {
          xAxis: { type: "category", data: ["Mon"], format: "usd" },
          yAxis: {
            type: "value",
            format: "usd",
            axisLabel: { formatter: "${value}" },
          },
          referenceLines: [{ name: "Bad", xAxis: 1, yAxis: 2 }],
          series: [{ type: "bar", name: "S", data: [10] }],
        },
      }),
    ]);
    const res = validateSnapshotReport(bad);
    expect(res.valid).toBe(false);
    const errors = res.errors.join("\n");
    expect(errors).toMatch(/delta_tone/);
    expect(errors).toMatch(/2–30/);
    expect(errors).toMatch(/value axes only/);
    expect(errors).toMatch(/axisLabel\.formatter/);
    expect(errors).toMatch(/exactly one of xAxis or yAxis/);

    const pieRefErrs = validateReportChart({
      option: {
        referenceLines: [{ name: "Cap", yAxis: 50 }],
        series: [
          { type: "pie", name: "Share", data: [{ name: "A", value: 1 }] },
        ],
      },
    });
    expect(pieRefErrs.join("\n")).toMatch(/cartesian chart/);
  });
});

describe("Wave 2 pure table sorting, filtering, sparkline, and value formatting", () => {
  it("smart-parses currency, compact counts, percentages, meters, sparks, bytes, durations, dates, and keeps missing last", () => {
    expect(parseSortableValue("$14.8k")).toEqual({ kind: "num", value: 14800 });
    expect(parseSortableValue("≥$6,231")).toEqual({ kind: "num", value: 6231 });
    expect(parseSortableValue("107.5B")).toEqual({
      kind: "num",
      value: 107.5e9,
    });
    expect(parseSortableValue("450M")).toEqual({ kind: "num", value: 450e6 });
    expect(parseSortableValue("96.9%")).toEqual({ kind: "num", value: 96.9 });
    expect(parseSortableValue({ meter: 0.42, label: "42%" })).toEqual({
      kind: "num",
      value: 0.42,
    });
    expect(parseSortableValue({ spark: [1, 5, 9], label: "+80%" })).toEqual({
      kind: "num",
      value: 9,
    });
    expect(parseSortableValue("14.2 GiB").value).toBeCloseTo(14.2 * 1024 ** 3);
    expect(parseSortableValue("1h 20m")).toEqual({ kind: "num", value: 4800 });
    expect(parseSortableValue("2026-12-31").value).toBeGreaterThan(
      parseSortableValue("2026-12-01").value,
    );
    expect(parseSortableValue("Dec 31").value).toBeGreaterThan(
      parseSortableValue("Dec 2").value,
    );
    expect(parseSortableValue("—")).toEqual({ missing: true });
    expect(parseSortableValue("no data")).toEqual({ missing: true });

    const rows = [
      { id: "missing", cells: ["no data"] },
      { id: "high", cells: ["$14.8k"] },
      { id: "mid", cells: ["≥$6,231"] },
      { id: "dash", cells: ["—"] },
      { id: "low", cells: ["$420"] },
    ];
    expect(sortTableRows(rows, 0, "asc").map((r) => r.id)).toEqual([
      "low",
      "mid",
      "high",
      "missing",
      "dash",
    ]);
    expect(sortTableRows(rows, 0, "desc").map((r) => r.id)).toEqual([
      "high",
      "mid",
      "low",
      "missing",
      "dash",
    ]);
  });

  it("filters across visible text, pills, meters, and spark labels", () => {
    const entries = [
      {
        entity: "worker-1",
        cells: [
          "worker-1",
          { pill: "degraded", tone: "warning" },
          { meter: 0.91, label: "91%" },
          { spark: [10, 20], label: "+100%" },
        ],
      },
      {
        entity: "worker-2",
        cells: [
          "worker-2",
          { pill: "healthy", tone: "positive" },
          { meter: 0.25, label: "25%" },
          { spark: [5, 4], label: "-20%" },
        ],
      },
    ];
    expect(filterTableRows(entries, "degraded")).toHaveLength(1);
    expect(filterTableRows(entries, "91%")).toHaveLength(1);
    expect(filterTableRows(entries, "+100%")).toHaveLength(1);
    expect(filterTableRows(entries, "worker-2")).toHaveLength(1);
  });

  it("computes bounded inline sparkline geometry for flat and varying series", () => {
    const g = sparklineGeometry([10, 20, 15, 30]);
    expect(g.points.split(" ")).toHaveLength(4);
    expect(g.lastX).toBe(57.5);
    expect(g.lastY).toBe(2.5);

    const flat = sparklineGeometry([5, 5, 5]);
    expect(flat.lastY).toBe(9);
  });

  it("formats semantic value axes and tooltips across all five formats", () => {
    expect(formatAxisValue(30625, "usd")).toBe("$30.6k");
    expect(formatAxisValue(450_000_000, "compact")).toBe("450M");
    expect(formatAxisValue(92, "percent")).toBe("92%");
    expect(formatAxisValue(14.2 * 1024 ** 3, "bytes")).toBe("14.2 GiB");
    expect(formatAxisValue(4800, "duration")).toBe("1h 20m");
    expect(formatAxisValue(0, "usd")).toBe("$0");
    expect(formatAxisValue(-2500, "usd")).toBe("-$2.5k");

    const chartData = {
      option: {
        xAxis: { type: "time" },
        yAxis: { type: "value", format: "usd" },
        series: [
          {
            type: "line",
            name: "Spend",
            dashedAfter: NOW,
            data: [
              [NOW - HOUR, 25000],
              [NOW, 30625],
              [NOW + HOUR, 36000],
            ],
          },
        ],
      },
    };
    const formats = seriesValueFormatsByName(chartData);
    // Series index 1 is the projected dashed half (same name "Spend")
    const model = reportTooltipModel({
      points: [
        {
          seriesIndex: 1,
          seriesName: "Spend",
          color: "#4ea1ff",
          value: [NOW + HOUR, 36000],
          dataIndex: 1,
          axisValueLabel: "Dec 31 13:00",
        },
      ],
      previous: { 1: 30625 },
      formats,
    });
    expect(model.lead.valueText).toBe("$36k");
    expect(model.lead.delta.text).toContain("+$5.4k");

    const built = buildReportChartOption(chartData);
    // buildReportChartOption stays pure (no function formatter yet)
    expect(typeof built.yAxis[0].axisLabel.formatter).not.toBe("function");
    const withFormatters = applyAxisFormatters(built, chartData);
    expect(withFormatters.yAxis[0].axisLabel.formatter(30625)).toBe("$30.6k");
  });
});

describe("Wave 2 DOM & real ECharts SVG integration", () => {
  const originalOffsetWidth = Object.getOwnPropertyDescriptor(
    HTMLElement.prototype,
    "offsetWidth",
  );
  const originalOffsetHeight = Object.getOwnPropertyDescriptor(
    HTMLElement.prototype,
    "offsetHeight",
  );
  const originalClientWidth = Object.getOwnPropertyDescriptor(
    HTMLElement.prototype,
    "clientWidth",
  );
  const originalClientHeight = Object.getOwnPropertyDescriptor(
    HTMLElement.prototype,
    "clientHeight",
  );
  const originalResizeObserver = globalThis.ResizeObserver;

  beforeEach(() => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    Object.defineProperties(HTMLElement.prototype, {
      offsetWidth: { configurable: true, value: 640 },
      offsetHeight: { configurable: true, value: 320 },
      clientWidth: { configurable: true, value: 640 },
      clientHeight: { configurable: true, value: 320 },
    });
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
      x: 0,
      y: 0,
      width: 640,
      height: 320,
      top: 0,
      left: 0,
      right: 640,
      bottom: 320,
      toJSON: () => ({}),
    });
    globalThis.ResizeObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    if (originalResizeObserver === undefined) {
      delete globalThis.ResizeObserver;
    } else {
      globalThis.ResizeObserver = originalResizeObserver;
    }
    if (originalOffsetWidth)
      Object.defineProperty(
        HTMLElement.prototype,
        "offsetWidth",
        originalOffsetWidth,
      );
    if (originalOffsetHeight)
      Object.defineProperty(
        HTMLElement.prototype,
        "offsetHeight",
        originalOffsetHeight,
      );
    if (originalClientWidth)
      Object.defineProperty(
        HTMLElement.prototype,
        "clientWidth",
        originalClientWidth,
      );
    if (originalClientHeight)
      Object.defineProperty(
        HTMLElement.prototype,
        "clientHeight",
        originalClientHeight,
      );
  });

  it("sorts tables in 3 states, renders spark SVGs, delta pills, sticky pinned chip, and auto-search at >=12 rows", async () => {
    const smallRows = [
      {
        entity: "claude-1",
        source_ids: ["s1"],
        cells: [
          "claude-1",
          "$14.8k",
          { spark: [12, 18, 15, 29, 44], label: "+24%", tone: "positive" },
        ],
      },
      {
        entity: "codex-2",
        source_ids: ["s1"],
        cells: [
          "codex-2",
          "—",
          { spark: [40, 32, 20], label: "-50%", tone: "warning" },
        ],
      },
      {
        entity: "provider-c",
        source_ids: ["s1"],
        cells: [
          "provider-c",
          "≥$6,231",
          { spark: [5, 5, 5], label: "0%", tone: "neutral" },
        ],
      },
    ];
    const largeRows = Array.from({ length: 12 }, (_, idx) => ({
      source_ids: ["s1"],
      cells: [
        `worker-${String(idx + 1).padStart(2, "0")}`,
        { pill: idx === 11 ? "degraded" : "healthy", tone: idx === 11 ? "danger" : "positive" },
      ],
    }));

    const report = baseReport([
      panel("kpis", "metric-strip", {
        items: [
          {
            label: "Monthly Spend",
            value: "$30.6k",
            detail: "30d total",
            delta: "+18% WoW",
            delta_tone: "positive",
            entity: "claude-1",
          },
          {
            label: "Error Rate",
            value: "1.2%",
            detail: "Gateway",
            delta: "+0.4%",
            delta_tone: "negative",
          },
        ],
      }),
      panel("small-table", "table", {
        columns: ["Account", "Spend", "7d Trend"],
        rows: smallRows,
      }),
      panel("large-table", "evidence-table", {
        columns: ["Host", "Status"],
        rows: largeRows,
      }),
    ]);

    const { container } = render(SnapshotReport, { report });

    // 1. Metric strip delta pills
    const deltas = container.querySelectorAll(".metric-delta");
    expect(deltas).toHaveLength(2);
    expect(deltas[0].textContent).toBe("+18% WoW");
    expect(deltas[0].dataset.tone).toBe("positive");
    expect(deltas[1].dataset.tone).toBe("negative");

    // 2. Small table (<12 rows) has NO filter input, renders spark SVGs, and sorts 3-state
    const smallPanel = container.querySelector('[data-report-panel="small-table"]');
    expect(smallPanel.querySelector(".report-table-filter")).toBeNull();
    const sparks = smallPanel.querySelectorAll(".cell-spark svg polyline");
    expect(sparks).toHaveLength(3);
    expect(smallPanel.querySelectorAll(".cell-spark svg circle")).toHaveLength(3);
    expect(smallPanel.querySelector(".cell-spark-label").textContent).toBe("+24%");

    const spendHeader = smallPanel.querySelectorAll("thead th")[1];
    const spendBtn = spendHeader.querySelector("button.table-sort-btn");
    const rowOrder = () =>
      [...smallPanel.querySelectorAll("tbody tr")].map(
        (tr) => tr.querySelector("td").textContent.trim(),
      );

    expect(rowOrder()).toEqual(["claude-1", "codex-2", "provider-c"]);
    await fireEvent.click(spendBtn);
    expect(spendHeader.getAttribute("aria-sort")).toBe("ascending");
    expect(rowOrder()).toEqual(["provider-c", "claude-1", "codex-2"]);

    await fireEvent.click(spendBtn);
    expect(spendHeader.getAttribute("aria-sort")).toBe("descending");
    expect(rowOrder()).toEqual(["claude-1", "provider-c", "codex-2"]);

    await fireEvent.click(spendBtn);
    expect(spendHeader.getAttribute("aria-sort")).toBe("none");
    expect(rowOrder()).toEqual(["claude-1", "codex-2", "provider-c"]);

    // 3. Large table (>=12 rows) auto-renders filter input and filters rows
    const largePanel = container.querySelector('[data-report-panel="large-table"]');
    const filterInput = largePanel.querySelector("input.report-table-filter");
    expect(filterInput).not.toBeNull();
    expect(largePanel.querySelectorAll("tbody tr")).toHaveLength(12);

    await fireEvent.input(filterInput, { target: { value: "degraded" } });
    expect(largePanel.querySelectorAll("tbody tr")).toHaveLength(1);
    expect(largePanel.querySelector(".report-table-count").textContent.trim()).toBe(
      "1 of 12",
    );

    await fireEvent.input(filterInput, { target: { value: "no-such-host" } });
    expect(largePanel.querySelector(".report-table-empty").textContent).toContain(
      "No matching rows",
    );

    // 4. Sticky Pinned chip appears on entity pin and clears on click
    expect(container.querySelector(".report-pinned-bar")).toBeNull();
    const claudeRow = smallPanel.querySelector('tbody tr[data-entity="claude-1"]');
    await fireEvent.click(claudeRow);

    const pinnedBar = container.querySelector(".report-pinned-bar");
    expect(pinnedBar).not.toBeNull();
    expect(pinnedBar.textContent).toContain("Pinned:");
    expect(pinnedBar.textContent).toContain("claude-1");
    expect(claudeRow.classList.contains("entity-pinned")).toBe(true);

    await fireEvent.click(pinnedBar.querySelector("button.report-pinned-clear"));
    expect(container.querySelector(".report-pinned-bar")).toBeNull();
    expect(claudeRow.classList.contains("entity-pinned")).toBe(false);
  });

  it("renders formatted value-axis ticks and structural chart referenceLines in real ECharts SVG", async () => {
    const report = baseReport([
      panel("spend-chart", "chart", {
        option: {
          xAxis: { type: "time" },
          yAxis: { type: "value", format: "usd", min: 0, max: 40000 },
          referenceLines: [
            { name: "Now", xAxis: NOW },
            { name: "Budget cap", yAxis: 35000 },
          ],
          series: [
            {
              type: "line",
              name: "claude-1",
              entity: "claude-1",
              data: [
                [NOW - 2 * HOUR, 12000],
                [NOW - HOUR, 22000],
                [NOW, 30625],
              ],
            },
            {
              type: "line",
              name: "codex-2",
              entity: "codex-2",
              data: [
                [NOW - 2 * HOUR, 5000],
                [NOW - HOUR, 8000],
                [NOW, 11000],
              ],
            },
          ],
        },
      }),
    ]);

    const { container } = render(SnapshotReport, { report });
    const chartSurface = container.querySelector(".chart-surface");

    await waitFor(
      () => {
        expect(getInstanceByDom(chartSurface)).toBeTruthy();
      },
      { timeout: 10000 },
    );

    const svgText = chartSurface.innerHTML;
    // Formatted USD tick labels on value axis (e.g. "$10k", "$20k", "$30k", "$40k")
    expect(svgText).toContain("$40k");
    expect(svgText).toContain("$20k");
    // Structural referenceLines rendered in SVG
    expect(svgText).toContain("Now");
    expect(svgText).toContain("Budget cap");

    // Verify chart-level referenceLines stay structural/neutral when highlighting another series
    const built = buildReportChartOption(report.panels[0].data);
    const patch = seriesEmphasisPatch(built, "codex-2");
    const refData = patch[0].markLine.data;
    expect(refData.every((l) => l.lineStyle.opacity === 0.45)).toBe(true);
    expect(refData.every((l) => l.label.show === true)).toBe(true);
  });

  it("validates, sorts, filters, and renders https-only link table cells", () => {
    const valid = baseReport([
      panel("company", "table", {
        columns: ["Initiative", "Go to"],
        rows: [
          {
            entity: "churn",
            cells: [
              "Churn",
              {
                link: "https://app.t3.codes/threads/env1/thread-1",
                label: "SCA-10465",
              },
            ],
            source_ids: ["s1"],
          },
          {
            entity: "battery",
            cells: [
              "Battery",
              {
                link: "https://multica.example/issues/SCA-11606",
                label: "SCA-11606",
              },
            ],
            source_ids: ["s1"],
          },
        ],
      }),
    ]);
    expect(validateSnapshotReport(valid).valid).toBe(true);

    const badHttp = baseReport([
      panel("company", "table", {
        columns: ["Go to"],
        rows: [
          {
            cells: [{ link: "http://example.com/a", label: "Insecure" }],
            source_ids: ["s1"],
          },
        ],
      }),
    ]);
    const badRes = validateSnapshotReport(badHttp);
    expect(badRes.valid).toBe(false);
    expect(badRes.errors.join(" ")).toMatch(/HTTPS URL/i);

    const badIdn = baseReport([
      panel("company", "table", {
        columns: ["Go to"],
        rows: [
          {
            cells: [
              { link: "https://xn--exmple-cua.com/a", label: "Punycode" },
            ],
            source_ids: ["s1"],
          },
        ],
      }),
    ]);
    expect(validateSnapshotReport(badIdn).valid).toBe(false);

    const rows = valid.panels[0].data.rows.map((row) => ({
      row,
      cells: row.cells,
    }));
    expect(filterTableRows(rows, "SCA-10465")).toHaveLength(1);
    expect(sortTableRows(rows, 1, "desc")[0].cells[1].label).toBe("SCA-11606");

    const { container } = render(SnapshotReport, { report: valid });
    const links = [...container.querySelectorAll("a.cell-link")];
    expect(links).toHaveLength(2);
    expect(links[0].getAttribute("href")).toBe(
      "https://app.t3.codes/threads/env1/thread-1",
    );
    expect(links[0].getAttribute("rel")).toBe("noopener noreferrer");
    expect(links[0].textContent).toBe("SCA-10465");
  });
});
