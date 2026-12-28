import { describe, expect, it } from "vitest";

import { slicePanelData } from "../../src/lib/reportSources.js";
import {
  buildReportChartOption,
  validateReportChart,
} from "../../src/lib/visualReportCharts.js";
import { validateSnapshotReport } from "../../src/lib/visualReports.js";
import {
  VISUAL_REPORT_EXAMPLE_OBSERVED_AT,
  visualReportExample,
  visualReportExampleContent,
} from "../fixtures/visualReportExample.js";
const copy = () => JSON.parse(visualReportExampleContent);
const panelOf = (report, type) =>
  report.panels.find((panel) => panel.type === type);
describe("snapshot reports", () => {
  it("checks named views, exclusive bindings and static fallback data", () => {
    const report = copy();
    const panel = panelOf(report, "evidence-table");
    report.panels = [panel];
    const valid = () => validateSnapshotReport(report).valid;
    panel.fallback = { as_of: report.generated_at, data: panel.data };
    panel.data = {};
    expect(valid()).toBe(true);
    const ctx = { circle: "team/dev-1", view: "open_items" };
    panel.source = { ctx };
    expect(validateSnapshotReport(JSON.stringify(report)).valid).toBe(true);
    panel.fallback.data = {};
    expect(valid()).toBe(false);
    delete panel.fallback;
    expect(valid()).toBe(true);
    for (const source of [
      { series: "events", ctx },
      { ctx: null },
      { ctx: { ...ctx, sql: "x" } },
      ...["", "SELECT", "a.b", "v;", "v()", "'v'", "x y", "a".repeat(64)].map(
        (view) => ({ ctx: { ...ctx, view } }),
      ),
      ...["", "/x", "a/", "a/../b", "A", "a".repeat(128)].map((circle) => ({
        ctx: { ...ctx, circle },
      })),
    ]) {
      panel.source = source;
      expect(valid()).toBe(false);
    }
    panel.source = { series: "events" };
    expect(valid()).toBe(false);
  });
  it("excludes v1 previews and live queries", () => {
    const report = copy();
    report.panels = [panelOf(report, "artifact-preview")];
    expect(validateSnapshotReport(report).valid).toBe(false);
    Object.assign(report.panels[0], {
      type: "live-collection",
      data: { collection: "loops" },
    });
    expect(validateSnapshotReport(report).valid).toBe(false);
  });

  it("validates switch, fold, and meter/pill table cells", () => {
    const base = {
      kind: "anx.visual-report",
      schema_version: 1,
      title: "Fleet",
      summary: "Summary",
      generated_at: "2026-12-28T12:00:00Z",
      projects: [
        {
          id: "fleet",
          title: "Fleet",
          summary: "Telemetry",
          outcome: "Healthy",
        },
      ],
      sources: [],
      panels: [
        {
          id: "cost",
          project_id: "fleet",
          type: "metric",
          title: "Cost",
          author: "fleetctl",
          provenance: "reported",
          observed_at: "2026-12-28T12:00:00Z",
          freshness: "current",
          source_ids: [],
          data: { value: 42, unit: "USD" },
        },
        {
          id: "tokens",
          project_id: "fleet",
          type: "metric",
          title: "Tokens",
          author: "fleetctl",
          provenance: "reported",
          observed_at: "2026-12-28T12:00:00Z",
          freshness: "current",
          source_ids: [],
          data: { value: 1200, unit: "tok" },
        },
        {
          id: "quota",
          project_id: "fleet",
          type: "table",
          title: "Quotas",
          author: "fleetctl",
          provenance: "reported",
          observed_at: "2026-12-28T12:00:00Z",
          freshness: "current",
          source_ids: [],
          data: {
            columns: ["Account", "5h", "Status"],
            rows: [
              {
                cells: [
                  "codex",
                  { meter: 0.9, label: "90%", tone: "danger" },
                  { pill: "limit first", tone: "danger" },
                ],
                source_ids: [],
              },
              {
                cells: ["claude", { meter: 0 }, { pill: "ok" }],
                source_ids: [],
              },
            ],
          },
        },
      ],
      layout: {
        type: "stack",
        children: [
          {
            type: "switch",
            id: "window",
            label: "Window",
            default: "14d",
            items: [
              { id: "7d", label: "7d", slice_last: 7 },
              { id: "14d", label: "14d", slice_last: 14 },
            ],
            children: [
              {
                type: "switch",
                id: "mode",
                items: [
                  {
                    id: "cost",
                    label: "Cost",
                    children: [{ type: "panel", panel_id: "cost" }],
                  },
                  {
                    id: "tokens",
                    label: "Tokens",
                    children: [{ type: "panel", panel_id: "tokens" }],
                  },
                ],
              },
            ],
          },
          {
            type: "fold",
            label: "Account quota details",
            description: "1 account near cap",
            badge: "1 warning",
            tone: "warning",
            open: false,
            children: [{ type: "panel", panel_id: "quota" }],
          },
        ],
      },
    };
    expect(validateSnapshotReport(base)).toMatchObject({ valid: true });

    // Reject invalid meter bounds, dual meter+pill, bad fold tone, conflicting switch children
    const badMeter = structuredClone(base);
    badMeter.panels[2].data.rows[0].cells[1] = { meter: 1.2 };
    expect(validateSnapshotReport(badMeter).valid).toBe(false);

    const dualCell = structuredClone(base);
    dualCell.panels[2].data.rows[0].cells[1] = { meter: 0.5, pill: "both" };
    expect(validateSnapshotReport(dualCell).valid).toBe(false);

    const badFold = structuredClone(base);
    badFold.layout.children[1].tone = "neutral";
    expect(validateSnapshotReport(badFold).valid).toBe(false);

    const badSwitch = structuredClone(base);
    badSwitch.layout.children[0].items[0].children = [
      { type: "panel", panel_id: "quota" },
    ];
    expect(validateSnapshotReport(badSwitch).valid).toBe(false);
  });

  it("slices metric-chart and single-category chart series without mutating input", () => {
    const mc = {
      label: "Spend",
      points: [
        { label: "D1", value: 1 },
        { label: "D2", value: 2 },
        { label: "D3", value: 3 },
      ],
    };
    const slicedMc = slicePanelData("metric-chart", mc, 2);
    expect(slicedMc.points.map((p) => p.label)).toEqual(["D2", "D3"]);
    expect(mc.points).toHaveLength(3);

    const chart = {
      option: {
        xAxis: { type: "category", data: ["D1", "D2", "D3", "D4"] },
        yAxis: { type: "value" },
        series: [
          { type: "line", name: "USD", data: [10, 20, 30, 40] },
          {
            type: "scatter",
            name: "Pairs",
            data: [
              ["D1", 1],
              ["D3", 3],
              ["D4", 4],
            ],
          },
        ],
      },
    };
    const slicedChart = slicePanelData("chart", chart, 2);
    expect(slicedChart.option.xAxis.data).toEqual(["D3", "D4"]);
    expect(slicedChart.option.series[0].data).toEqual([30, 40]);
    expect(slicedChart.option.series[1].data).toEqual([
      ["D3", 3],
      ["D4", 4],
    ]);
    expect(chart.option.xAxis.data).toHaveLength(4);

    // Two category axes (heatmap) are left untouched
    const heatmap = {
      option: {
        xAxis: { type: "category", data: ["A", "B", "C"] },
        yAxis: { type: "category", data: ["X", "Y"] },
        series: [{ type: "heatmap", data: [[0, 0, 1]] }],
      },
    };
    expect(slicePanelData("chart", heatmap, 2)).toBe(heatmap);

    // Shorter positional series slice by category offset; empty windows stay chart-valid
    const shortAndSparse = {
      option: {
        xAxis: [
          { type: "category", data: ["D1", "D2", "D3", "D4"] },
          { type: "value" },
        ],
        yAxis: { type: "value" },
        series: [
          { type: "line", name: "Three", data: [10, 20, 30] },
          { type: "line", name: "Two", data: [10, 20] },
          { type: "scatter", name: "Early", data: [["D1", 99]] },
          {
            type: "scatter",
            name: "ValueAxis",
            xAxisIndex: 1,
            data: [[100, 5]],
          },
        ],
      },
    };
    const slicedEdge = slicePanelData("chart", shortAndSparse, 2);
    expect(slicedEdge.option.xAxis[0].data).toEqual(["D3", "D4"]);
    expect(slicedEdge.option.series[0].data).toEqual([30]);
    expect(slicedEdge.option.series[1].data).toEqual([null]);
    expect(slicedEdge.option.series[2].data).toEqual([["D3", null]]);
    expect(slicedEdge.option.series[3].data).toEqual([[100, 5]]);
    expect(validateReportChart(slicedEdge)).toEqual([]);
    expect(buildReportChartOption(slicedEdge)).not.toBeNull();

    // Numeric category labels match string tuple coordinates
    const numericCats = {
      option: {
        xAxis: { type: "category", data: [1, 2, 3] },
        yAxis: { type: "value" },
        series: [
          {
            type: "scatter",
            name: "Pts",
            data: [
              ["1", 10],
              ["2", 20],
              ["3", 30],
            ],
          },
        ],
      },
    };
    const slicedNum = slicePanelData("chart", numericCats, 2);
    expect(slicedNum.option.xAxis.data).toEqual([2, 3]);
    expect(slicedNum.option.series[0].data).toEqual([
      ["2", 20],
      ["3", 30],
    ]);
    expect(validateReportChart(slicedNum)).toEqual([]);
    expect(buildReportChartOption(slicedNum)).not.toBeNull();
  });
});
