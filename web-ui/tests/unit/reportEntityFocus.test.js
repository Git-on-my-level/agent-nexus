// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { getInstanceByDom } from "echarts/core";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import SnapshotReport from "../../src/lib/components/reports/SnapshotReport.svelte";
import { seriesEmphasisPatch } from "../../src/lib/reportChartEmphasis.js";
import {
  assignSeriesColors,
  reportSeriesColors,
} from "../../src/lib/visualReportCharts.js";
import { validateSnapshotReport } from "../../src/lib/visualReports.js";

const NOW = 1798497600000;
const HOUR = 3_600_000;
const CLAUDE_WEEKLY = "claude-1 (weekly)";
const CLAUDE_5H = "claude-1 (5h)";
const CODEX_WEEKLY = "codex-2 (weekly)";
const OTHER_SERIES = "disk-used";

const colors = reportSeriesColors("ocean", "#0b0d12");
const USAGE_NAMES = [CLAUDE_WEEKLY, CLAUDE_5H, CODEX_WEEKLY];
const CLAUDE_W_COLOR = assignSeriesColors(USAGE_NAMES, colors).get(
  CLAUDE_WEEKLY,
);
const CLAUDE_5H_COLOR = assignSeriesColors(USAGE_NAMES, colors).get(CLAUDE_5H);
const CODEX_W_COLOR = assignSeriesColors(USAGE_NAMES, colors).get(CODEX_WEEKLY);
const OTHER_COLOR = assignSeriesColors([OTHER_SERIES, "disk-free"], colors).get(
  OTHER_SERIES,
);

function linkedReport() {
  return {
    kind: "anx.visual-report",
    schema_version: 1,
    title: "Fleet Capacity & Limits",
    summary: "Cross-panel entity highlighting report.",
    generated_at: "2026-12-31T12:00:00Z",
    projects: [
      {
        id: "fleet",
        title: "Fleet",
        summary: "Quota and infra telemetry",
        outcome: "Healthy",
      },
    ],
    sources: [
      {
        id: "s1",
        label: "Telemetry",
        kind: "metrics",
        url: "https://example.com/telemetry",
        observed_at: "2026-12-31T12:00:00Z",
      },
    ],
    panels: [
      {
        id: "kpis",
        project_id: "fleet",
        type: "metric-strip",
        title: "Headlines",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          items: [
            {
              label: "Closest",
              value: "92%",
              detail: "claude-1 weekly",
              entity: "claude-1",
            },
            {
              label: "Headroom",
              value: "86%",
              detail: "codex-2 weekly",
              entity: "codex-2",
            },
          ],
        },
      },
      {
        id: "usage-chart",
        project_id: "fleet",
        type: "chart",
        title: "Usage limits",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          option: {
            xAxis: { type: "time" },
            yAxis: { type: "value", name: "Used (%)", min: 0, max: 100 },
            series: [
              {
                type: "line",
                name: CLAUDE_WEEKLY,
                entity: "claude-1",
                dashedAfter: NOW,
                markLine: {
                  data: [{ name: "claude reset", xAxis: NOW + 2 * HOUR }],
                },
                data: [40, 60, 78, 86, 92].map((v, i) => [
                  NOW + (i - 2) * HOUR,
                  v,
                ]),
              },
              {
                type: "line",
                name: CLAUDE_5H,
                entity: "claude-1",
                dashedAfter: NOW,
                data: [15, 25, 35, 42, 48].map((v, i) => [
                  NOW + (i - 2) * HOUR,
                  v,
                ]),
              },
              {
                type: "line",
                name: CODEX_WEEKLY,
                entity: "codex-2",
                dashedAfter: NOW,
                data: [5, 8, 10, 12, 14].map((v, i) => [
                  NOW + (i - 2) * HOUR,
                  v,
                ]),
              },
            ],
          },
        },
      },
      {
        id: "resets-table",
        project_id: "fleet",
        type: "table",
        title: "Account resets",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          columns: ["Account", "Used", "Reset"],
          rows: [
            {
              cells: ["claude-1", "92%", "2h"],
              source_ids: ["s1"],
              entity: "claude-1",
            },
            {
              cells: ["codex-2", "14%", "5d"],
              source_ids: ["s1"],
              entity: "codex-2",
            },
          ],
        },
      },
      {
        id: "unrelated-chart",
        project_id: "fleet",
        type: "chart",
        title: "Disk usage",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          option: {
            xAxis: { type: "category", data: ["Mon", "Tue"] },
            yAxis: { type: "value" },
            series: [
              {
                type: "line",
                name: OTHER_SERIES,
                entity: "disk-host",
                data: [50, 55],
              },
              {
                type: "line",
                name: "disk-free",
                entity: "disk-free",
                data: [50, 45],
              },
            ],
          },
        },
      },
      {
        id: "unrelated-table",
        project_id: "fleet",
        type: "table",
        title: "Machines",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          columns: ["Host", "Status"],
          rows: [
            {
              cells: ["build-node-1", "online"],
              source_ids: ["s1"],
              entity: "build-node-1",
            },
          ],
        },
      },
    ],
  };
}

function linesByColor(panelEl, hex) {
  return [...panelEl.querySelectorAll(".chart-surface svg path")]
    .filter(
      (path) =>
        path.getAttribute("stroke")?.toLowerCase() === hex.toLowerCase() &&
        path.getAttribute("fill") === "none",
    )
    .map((path) => ({
      dashed: path.hasAttribute("stroke-dasharray"),
      width: Number(path.getAttribute("stroke-width")),
      opacity:
        Number(path.getAttribute("opacity") ?? 1) *
        Number(path.getAttribute("stroke-opacity") ?? 1),
    }));
}

async function renderReport(report = linkedReport()) {
  const view = render(SnapshotReport, { report });
  await waitFor(
    () => {
      const surfaces = view.container.querySelectorAll(".chart-surface");
      expect(surfaces.length).toBeGreaterThan(0);
      for (const surface of surfaces) {
        expect(surface.querySelector("svg")).toBeTruthy();
      }
    },
    { timeout: 10000 },
  );
  const charts = [...view.container.querySelectorAll(".chart-surface")].map(
    (s) => getInstanceByDom(s),
  );
  const settle = async () => {
    await Promise.resolve();
    await new Promise((r) => setTimeout(r));
    for (const c of charts) c?.getZr().flush();
  };
  await settle();
  return { view, charts, settle };
}

beforeEach(() => {
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("visual report entity validator parity", () => {
  it("accepts optional entity on table, evidence-table, metric-strip, comparison, cartesian, pie, and graph", () => {
    const report = linkedReport();
    report.panels.push(
      {
        id: "cmp",
        project_id: "fleet",
        type: "comparison",
        title: "Comparison",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          items: [
            {
              title: "Claude",
              summary: "Primary",
              verdict: "recommended",
              entity: "claude-1",
              attributes: [{ label: "Used", value: "92%" }],
            },
            {
              title: "Codex",
              summary: "Secondary",
              verdict: "neutral",
              entity: "codex-2",
              attributes: [{ label: "Used", value: "14%" }],
            },
          ],
        },
      },
      {
        id: "pie",
        project_id: "fleet",
        type: "chart",
        title: "Share",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          option: {
            series: [
              {
                type: "pie",
                name: "Share",
                data: [
                  { name: "Claude", value: 60, entity: "claude-1" },
                  { name: "Codex", value: 40, entity: "codex-2" },
                ],
              },
            ],
          },
        },
      },
      {
        id: "graph",
        project_id: "fleet",
        type: "chart",
        title: "Graph",
        author: "agent",
        provenance: "reported",
        observed_at: "2026-12-31T12:00:00Z",
        freshness: "current",
        source_ids: ["s1"],
        data: {
          option: {
            series: [
              {
                type: "graph",
                name: "Deps",
                layout: "circular",
                categories: [{ name: "Claude", entity: "claude-1" }],
                data: [{ id: "a", name: "A", category: 0 }],
                links: [],
              },
            ],
          },
        },
      },
    );
    const res = validateSnapshotReport(JSON.stringify(report));
    expect(res.errors).toEqual([]);
    expect(res.valid).toBe(true);
  });

  it("rejects blank, >80-char, or non-string entity values", () => {
    for (const bad of ["", "   ", "x".repeat(81), 123, null]) {
      const report = linkedReport();
      report.panels[2].data.rows[0].entity = bad;
      expect(validateSnapshotReport(JSON.stringify(report)).valid).toBe(false);

      const chartBad = linkedReport();
      chartBad.panels[1].data.option.series[0].entity = bad;
      expect(validateSnapshotReport(JSON.stringify(chartBad)).valid).toBe(
        false,
      );
    }
  });

  it("seriesEmphasisPatch highlights a Set of multiple series sharing one entity", () => {
    const patch = seriesEmphasisPatch(
      {
        color: ["#111", "#222", "#333"],
        series: [
          { type: "line", name: "a-w", lineStyle: { width: 2, type: "solid" } },
          { type: "line", name: "a-5", lineStyle: { width: 2, type: "solid" } },
          { type: "line", name: "b-w", lineStyle: { width: 2, type: "solid" } },
        ],
      },
      new Set(["a-w", "a-5"]),
    );
    expect(patch[0].lineStyle.opacity).toBe(1);
    expect(patch[1].lineStyle.opacity).toBe(1);
    expect(patch[2].lineStyle.opacity).toBeCloseTo(0.22, 5);
  });
});

describe("cross-panel entity highlighting (real ECharts SVG)", () => {
  it("hovering a table row highlights all matching chart series (both dashedAfter halves) and never dims unrelated panels", async () => {
    const { view, settle } = await renderReport();
    const usagePanel = view.container.querySelector(
      '[data-report-panel="usage-chart"]',
    );
    const unrelatedChart = view.container.querySelector(
      '[data-report-panel="unrelated-chart"]',
    );
    const resetsTable = view.container.querySelector(
      '[data-report-panel="resets-table"]',
    );
    const unrelatedTable = view.container.querySelector(
      '[data-report-panel="unrelated-table"]',
    );
    const kpiPanel = view.container.querySelector('[data-report-panel="kpis"]');

    const claudeRow = resetsTable.querySelector('tr[data-entity="claude-1"]');
    const codexRow = resetsTable.querySelector('tr[data-entity="codex-2"]');
    const otherRow = unrelatedTable.querySelector('tr[data-entity="build-node-1"]');
    const claudeKpi = kpiPanel.querySelector('[data-entity="claude-1"]');
    const codexKpi = kpiPanel.querySelector('[data-entity="codex-2"]');

    await fireEvent.pointerEnter(claudeRow, { pointerType: "mouse" });
    await settle();

    // Both claude-1 series (weekly + 5h, including dashedAfter halves) are crisp; codex-2 is dimmed.
    const claudeW = linesByColor(usagePanel, CLAUDE_W_COLOR);
    const claude5 = linesByColor(usagePanel, CLAUDE_5H_COLOR);
    const codexW = linesByColor(usagePanel, CODEX_W_COLOR);
    expect(claudeW.length).toBeGreaterThanOrEqual(2);
    expect(claude5.length).toBeGreaterThanOrEqual(2);
    for (const seg of [...claudeW, ...claude5]) {
      expect(seg.opacity).toBeGreaterThanOrEqual(0.8);
    }
    for (const seg of codexW) {
      expect(seg.opacity).toBeCloseTo(0.22, 5);
    }

    // Matching row & KPI highlight and pick up the chart's swatch color; siblings dim.
    expect(claudeRow.classList.contains("entity-active")).toBe(true);
    expect(claudeRow.style.getPropertyValue("--entity-color").toLowerCase()).toBe(
      CLAUDE_W_COLOR.toLowerCase(),
    );
    expect(codexRow.classList.contains("entity-dimmed")).toBe(true);
    expect(claudeKpi.classList.contains("entity-active")).toBe(true);
    expect(codexKpi.classList.contains("entity-dimmed")).toBe(true);

    // Unrelated chart and unrelated table MUST stay completely untouched.
    const otherLines = linesByColor(unrelatedChart, OTHER_COLOR);
    expect(otherLines.length).toBeGreaterThan(0);
    for (const seg of otherLines) {
      expect(seg.opacity).toBeGreaterThanOrEqual(0.8);
    }
    expect(otherRow.classList.contains("entity-dimmed")).toBe(false);

    // Leaving restores cleanly.
    await fireEvent.pointerLeave(claudeRow, { pointerType: "mouse" });
    await settle();
    expect(claudeRow.classList.contains("entity-active")).toBe(false);
    expect(codexRow.classList.contains("entity-dimmed")).toBe(false);
    for (const seg of linesByColor(usagePanel, CODEX_W_COLOR)) {
      expect(seg.opacity).toBeGreaterThanOrEqual(0.8);
    }
  });

  it("pins across panels via click, keyboard Enter, and chart legend; clears on Escape and empty canvas tap", async () => {
    const { view, charts, settle } = await renderReport();
    const usagePanel = view.container.querySelector(
      '[data-report-panel="usage-chart"]',
    );
    const resetsTable = view.container.querySelector(
      '[data-report-panel="resets-table"]',
    );
    const kpiPanel = view.container.querySelector('[data-report-panel="kpis"]');

    const claudeRow = resetsTable.querySelector('tr[data-entity="claude-1"]');
    const codexKpi = kpiPanel.querySelector('[data-entity="codex-2"]');
    const claudeLegend = usagePanel.querySelector(
      'button[data-entity="claude-1"]',
    );

    // Pin from table click.
    await fireEvent.click(claudeRow);
    await settle();
    expect(claudeRow.getAttribute("aria-pressed")).toBe("true");
    expect(claudeLegend.getAttribute("aria-pressed")).toBe("true");
    for (const seg of linesByColor(usagePanel, CODEX_W_COLOR)) {
      expect(seg.opacity).toBeCloseTo(0.22, 5);
    }

    // Pressing Escape clears the pin across every panel.
    await fireEvent.keyDown(window, { key: "Escape" });
    await settle();
    expect(claudeRow.getAttribute("aria-pressed")).toBe("false");
    expect(claudeLegend.getAttribute("aria-pressed")).toBe("false");
    for (const seg of linesByColor(usagePanel, CODEX_W_COLOR)) {
      expect(seg.opacity).toBeGreaterThanOrEqual(0.8);
    }

    // Pin from metric-strip tile via keyboard Enter.
    await fireEvent.keyDown(codexKpi, { key: "Enter" });
    await settle();
    expect(codexKpi.getAttribute("aria-pressed")).toBe("true");
    const codexRow = resetsTable.querySelector('tr[data-entity="codex-2"]');
    expect(codexRow.getAttribute("aria-pressed")).toBe("true");
    expect(claudeRow.classList.contains("entity-dimmed")).toBe(true);

    // Tapping empty chart canvas clears the shared pin.
    charts[0].getZr().trigger("click", {});
    await settle();
    expect(codexKpi.getAttribute("aria-pressed")).toBe("false");
    expect(codexRow.getAttribute("aria-pressed")).toBe("false");

    // Clicking a chart legend pill highlights the linked table row and dims siblings.
    await fireEvent.click(claudeLegend);
    await settle();
    expect(claudeRow.getAttribute("aria-pressed")).toBe("true");
    expect(claudeRow.classList.contains("entity-pinned")).toBe(true);
    expect(codexRow.classList.contains("entity-dimmed")).toBe(true);

    // Active text selection inside a row does not accidentally unpin/toggle it.
    vi.spyOn(window, "getSelection").mockReturnValue({ toString: () => "claude-1" });
    await fireEvent.click(claudeRow);
    await settle();
    expect(claudeRow.getAttribute("aria-pressed")).toBe("true");
  });
});
