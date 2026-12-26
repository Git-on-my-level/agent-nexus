// @vitest-environment jsdom
import { readFileSync, statSync } from "node:fs";
import { basename, dirname, resolve } from "node:path";
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";
import SnapshotReport from "../../src/lib/components/reports/SnapshotReport.svelte";

vi.mock("../../src/lib/components/reports/reportChartRenderer.js", () => ({
  createReportChart: () => ({
    setOption() {},
    on() {},
    dispose() {},
    dispatchAction() {},
  }),
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("keeps the entire snapshot import graph independent of workspace reads", () => {
  const lib = resolve("src/lib");
  const seen = new Set();
  function visit(file) {
    if (seen.has(file)) return;
    seen.add(file);
    expect(basename(file).split(".")[0], file).not.toMatch(
      /^(anxCoreClient|coreClient|LiveReportPanel|SeriesReportPanel|LiveInitiativeDetails)$/,
    );
    const imports =
      /\b(?:from\s*|import\s*(?:\(\s*)?)["']((?:\.\.?\/|\$lib\/)[^"']+)["']/g;
    for (const [, spec] of readFileSync(file, "utf8").matchAll(imports)) {
      const path = spec.startsWith("$lib/")
        ? resolve(lib, spec.slice(5))
        : resolve(dirname(file), spec);
      const target = ["", ".js", ".svelte", ".ts", "/index.js"]
        .map((ext) => path + ext)
        .find((p) => statSync(p, { throwIfNoEntry: false })?.isFile());
      expect(target, spec).toBeDefined();
      visit(target);
    }
  }
  for (const root of [
    "components/reports/SnapshotReport.svelte",
    "components/reports/DataPanel.svelte",
    "reportSources.js",
  ])
    visit(resolve(lib, root));
  expect(
    seen.has(resolve(lib, "components/reports/ReportDetails.svelte")),
  ).toBe(true);
});

const panel = (type, data, props = {}) => ({
  id: type,
  title: type,
  type,
  data,
  ...props,
});

it("renders placed and remaining panels without reading the workspace", async () => {
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  const report = {
    title: "Daily snapshot",
    layout: {
      type: "section",
      title: "Totals",
      children: [{ type: "panel", panel_id: "metric" }],
    },
    sources: [{ id: "a", label: "Ledger" }],
    panels: [
      panel(
        "metric",
        { value: 0, unit: "USD" },
        {
          freshness: "stale",
          observed_at: "2026-01-01T11:00:00Z",
          source_ids: ["a"],
        },
      ),
      panel("metric-strip", { items: [{ label: "Pending", value: null }] }),
      panel("chart", {
        caption: "Daily counts",
        option: {
          xAxis: { type: "category", data: ["Mon", "Tue"] },
          yAxis: { type: "value" },
          series: [{ type: "line", name: "Count", data: [1, 2] }],
        },
      }),
      panel("metric-chart", {
        label: "Rate",
        unit: "%",
        points: [
          { label: "Wed", value: null },
          { label: "Thu", value: 5 },
        ],
      }),
      panel(
        "table",
        { columns: ["City"], rows: [{ cells: ["Paris"] }] },
        { truncated: true },
      ),
      panel("callout", { tone: "info", text: "Review complete" }),
      panel("metric", { value: 999 }, { id: "offline", status: "unavailable" }),
    ],
  };
  const { container, findByText } = render(SnapshotReport, {
    report,
    now: Date.parse("2026-01-01T12:00:00Z"),
  });
  expect(container.querySelectorAll("[data-report-panel]")).toHaveLength(
    report.panels.length,
  );
  expect(container.querySelectorAll("[data-report-chart]")).toHaveLength(2);
  expect(container.querySelector("[data-unavailable]").textContent).toBe("—");
  for (const text of [
    "Totals",
    "0 USD",
    "Stale · 1h ago · Ledger",
    "Pending",
    "Daily counts",
    "No observation",
    "Paris",
    "Truncated",
    "Review complete",
    "Unavailable",
  ])
    expect(container.textContent).toContain(text);
  expect(container.textContent).not.toContain("999");
  await findByText("Review complete");
  expect(fetch).not.toHaveBeenCalled();
});

it("uses an injected resolver even when only the resolver changes", async () => {
  const { default: VisualReport } =
    await import("../../src/lib/components/reports/VisualReport.svelte");
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  const report = {
    title: "Notes",
    projects: [],
    sources: [],
    panels: [
      panel("explanation", { text: "See card:release" }, { source_ids: [] }),
    ],
  };
  const first = vi.fn().mockResolvedValue({ items: [] });
  const second = vi.fn().mockResolvedValue({ items: [] });
  const { rerender } = render(VisualReport, {
    report,
    previewObservations: [],
    resolveRefs: first,
  });
  expect(first).toHaveBeenCalledWith(["card:release"]);
  await rerender({ resolveRefs: second });
  expect(second).toHaveBeenCalledWith(["card:release"]);
  expect(fetch).not.toHaveBeenCalled();
});
