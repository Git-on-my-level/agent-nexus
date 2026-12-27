// @vitest-environment jsdom
import { readFileSync, statSync } from "node:fs";
import { basename, dirname, resolve } from "node:path";
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";
import DataPanel from "../../src/lib/components/reports/DataPanel.svelte";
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

it("prefers a live zero and switches to the snapshot when stale", async () => {
  const metric = panel(
    "metric",
    { value: 0, unit: "USD" },
    {
      fallback: { data: { value: 42, unit: "USD" } },
    },
  );
  const view = render(DataPanel, { panel: metric });
  expect(view.getByText("0 USD")).toBeTruthy();
  expect(view.queryByText(/Fallback snapshot/)).toBeNull();
  await view.rerender({ panel: { ...metric, stale: true } });
  expect(view.getByText("42 USD")).toBeTruthy();
  expect(view.getByText("Fallback snapshot")).toBeTruthy();
  expect(view.queryByText("0 USD")).toBeNull();
});

it("renders a dated fallback in an empty table", () => {
  const as_of = "2026-01-01T12:00:00Z";
  const data = { columns: ["City"], rows: [["Paris"]] };
  const view = render(DataPanel, {
    panel: panel(
      "table",
      { columns: ["City"], rows: [] },
      { fallback: { as_of, data } },
    ),
  });
  expect(view.getByRole("cell", { name: "Paris" })).toBeTruthy();
  expect(view.getByText(`Fallback snapshot · ${as_of}`)).toBeTruthy();
});

it("passes missing live data through to fallback details", () => {
  const view = render(DataPanel, {
    panel: panel("callout", undefined, {
      unavailable: true,
      fallback: { data: { text: "Last reading", tone: "info" } },
    }),
  });
  expect(view.getByText("Last reading")).toBeTruthy();
});

it("keeps the empty state without a fallback", () => {
  const view = render(DataPanel, { panel: panel("table", {}) });
  expect(view.getByText("No data available")).toBeTruthy();
  expect(view.queryByText(/Fallback snapshot/)).toBeNull();
});
