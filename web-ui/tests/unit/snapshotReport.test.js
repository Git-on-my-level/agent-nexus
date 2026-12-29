// @vitest-environment jsdom
import { readFileSync, statSync } from "node:fs";
import { basename, dirname, resolve } from "node:path";
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { afterEach, expect, it, vi } from "vitest";
import DataPanel from "../../src/lib/components/reports/DataPanel.svelte";
import SnapshotReport from "../../src/lib/components/reports/SnapshotReport.svelte";

const setOptionCalls = [];
const dispatchActionCalls = [];
vi.mock("../../src/lib/components/reports/reportChartRenderer.js", () => ({
  createReportChart: () => ({
    setOption(option) {
      setOptionCalls.push(option);
    },
    on() {},
    dispose() {},
    dispatchAction(action) {
      dispatchActionCalls.push(action);
    },
  }),
}));

afterEach(() => {
  setOptionCalls.length = 0;
  dispatchActionCalls.length = 0;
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

it("renders interactive switch branches, slice_last windowing, and collapsed fold", async () => {
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  const report = {
    title: "Fleet Spend",
    layout: {
      type: "stack",
      children: [
        {
          type: "switch",
          id: "window",
          label: "Window",
          default: "30d",
          items: [
            { id: "2d", label: "2d", slice_last: 2 },
            { id: "30d", label: "30d", slice_last: 30 },
          ],
          children: [
            {
              type: "switch",
              id: "metric",
              label: "View",
              default: "cost",
              items: [
                {
                  id: "cost",
                  label: "Cost ($)",
                  children: [{ type: "panel", panel_id: "cost-chart" }],
                },
                {
                  id: "tokens",
                  label: "Tokens",
                  children: [{ type: "panel", panel_id: "tokens-metric" }],
                },
              ],
            },
          ],
        },
        {
          type: "fold",
          label: "Raw accounts & caps",
          description: "2 warnings",
          badge: "2 flags",
          tone: "warning",
          open: false,
          children: [{ type: "panel", panel_id: "accounts" }],
        },
      ],
    },
    sources: [],
    panels: [
      panel("chart", {
        option: {
          xAxis: { type: "category", data: ["D1", "D2", "D3", "D4"] },
          yAxis: { type: "value" },
          series: [{ type: "line", name: "USD", data: [1, 2, 3, 4] }],
        },
      }, { id: "cost-chart", title: "Daily Cost" }),
      panel("metric", { value: 9876, unit: "tok" }, { id: "tokens-metric", title: "Total Tokens" }),
      panel(
        "table",
        {
          columns: ["Account", "5h", "Status"],
          rows: [
            {
              cells: [
                "codex-main",
                { meter: 0.9, label: "90%", tone: "danger" },
                { pill: "limit first", tone: "danger" },
              ],
            },
          ],
        },
        { id: "accounts", title: "Accounts" },
      ),
    ],
  };

  const view = render(SnapshotReport, { report });

  const xCategories = (opt) =>
    (Array.isArray(opt.xAxis) ? opt.xAxis[0] : opt.xAxis)?.data;

  // Initially shows cost-chart with all 4 categories and fold collapsed
  await waitFor(() => expect(setOptionCalls.length).toBeGreaterThan(0));
  expect(xCategories(setOptionCalls.at(-1))).toEqual(["D1", "D2", "D3", "D4"]);
  expect(view.queryByText("9876 tok")).toBeNull();
  const foldEl = view.container.querySelector("[data-report-fold]");
  expect(foldEl.open).toBe(false);
  expect(view.getByText("2 flags").getAttribute("data-tone")).toBe("warning");

  // Clicking 2d slices the shared chart to the trailing 2 categories
  await fireEvent.click(view.getByRole("tab", { name: "2d" }));
  await waitFor(() =>
    expect(xCategories(setOptionCalls.at(-1))).toEqual(["D3", "D4"]),
  );
  expect(setOptionCalls.at(-1).series[0].data).toEqual([3, 4]);

  // Clicking Tokens switches the inner branch to tokens-metric
  await fireEvent.click(view.getByRole("tab", { name: "Tokens" }));
  expect(view.getByText("9876 tok")).toBeTruthy();
  expect(view.queryByText("Daily Cost")).toBeNull();

  // Meter and pill cells render inside the table
  const meter = view.getByRole("progressbar", { name: "90%" });
  expect(meter.getAttribute("aria-valuenow")).toBe("90");
  expect(meter.getAttribute("data-tone")).toBe("danger");
  expect(view.getByText("limit first").getAttribute("data-tone")).toBe("danger");

  expect(fetch).not.toHaveBeenCalled();
});

it("highlights any hovered or clicked legend series after downplaying others", async () => {
  const report = {
    title: "Usage limits",
    sources: [],
    panels: [
      panel(
        "chart",
        {
          option: {
            xAxis: { type: "category", data: ["Mon", "Tue", "Wed"] },
            yAxis: { type: "value" },
            series: [
              { type: "line", name: "codex (5h)", data: [20, 40, 60] },
              { type: "line", name: "claude (5h)", data: [10, 30, 50] },
              { type: "line", name: "antigravity (weekly)", data: [5, 15, 25] },
            ],
          },
        },
        { id: "limits", title: "Usage limits" },
      ),
    ],
  };

  const view = render(SnapshotReport, { report });
  await waitFor(() => expect(setOptionCalls.length).toBeGreaterThan(0));

  const first = view.getByRole("button", { name: "codex (5h)" });
  const middle = view.getByRole("button", { name: "claude (5h)" });

  // Hovering series 0 must downplay others first and finish with highlight on 0.
  dispatchActionCalls.length = 0;
  await fireEvent.mouseEnter(first);
  await waitFor(() => expect(dispatchActionCalls.length).toBe(3));
  expect(dispatchActionCalls).toEqual([
    { type: "downplay", seriesName: "claude (5h)" },
    { type: "downplay", seriesName: "antigravity (weekly)" },
    { type: "highlight", seriesName: "codex (5h)" },
  ]);

  // Clicking series 0 pins it with highlight last; hovering middle switches to 1.
  dispatchActionCalls.length = 0;
  await fireEvent.mouseLeave(first);
  await waitFor(() => expect(dispatchActionCalls.length).toBe(3));
  expect(dispatchActionCalls.every((a) => a.type === "downplay")).toBe(true);

  dispatchActionCalls.length = 0;
  await fireEvent.click(first);
  await waitFor(() => expect(dispatchActionCalls.length).toBe(3));
  expect(dispatchActionCalls.at(-1)).toEqual({
    type: "highlight",
    seriesName: "codex (5h)",
  });

  dispatchActionCalls.length = 0;
  await fireEvent.mouseEnter(middle);
  await waitFor(() => expect(dispatchActionCalls.length).toBe(3));
  expect(dispatchActionCalls).toEqual([
    { type: "downplay", seriesName: "codex (5h)" },
    { type: "downplay", seriesName: "antigravity (weekly)" },
    { type: "highlight", seriesName: "claude (5h)" },
  ]);
});

it("deduplicates shared panel provenance while preserving stale and distinct panels", () => {
  const observed = "2026-01-01T11:00:00Z";
  const report = {
    title: "Usage limits",
    sources: [
      { id: "prom", label: "Prometheus" },
      { id: "other", label: "Other source" },
    ],
    panels: [
      panel(
        "metric-strip",
        { items: [{ label: "Tightest", value: "claude-1 · 92%", detail: "5h" }] },
        {
          id: "summary",
          provenance: "verified",
          author: "fleet-plans-sync",
          observed_at: observed,
          source_ids: ["prom"],
        },
      ),
      panel(
        "metric",
        { value: 12, unit: "%" },
        {
          id: "p2",
          provenance: "verified",
          author: "fleet-plans-sync",
          observed_at: observed,
          source_ids: ["prom"],
        },
      ),
      panel(
        "metric",
        { value: 99, unit: "%" },
        {
          id: "stale-panel",
          freshness: "stale",
          provenance: "verified",
          author: "fleet-plans-sync",
          observed_at: observed,
          source_ids: ["prom"],
        },
      ),
      panel(
        "metric",
        { value: 5, unit: "%" },
        {
          id: "other-panel",
          provenance: "reported",
          author: "manual",
          observed_at: observed,
          source_ids: ["other"],
        },
      ),
    ],
  };

  const view = render(SnapshotReport, {
    report,
    now: Date.parse("2026-01-01T12:00:00Z"),
  });
  const shared = view.container.querySelector("[data-report-provenance]");
  expect(shared?.textContent?.trim()).toBe(
    "1h ago · verified · fleet-plans-sync · Prometheus",
  );
  // Matching normal panels omit per-panel meta
  expect(
    view.container.querySelector(
      '[data-report-panel="summary"] .report-panel-meta',
    ),
  ).toBeNull();
  expect(
    view.container.querySelector('[data-report-panel="p2"] .report-panel-meta'),
  ).toBeNull();
  // Stale and distinct-source panels keep their per-panel meta
  expect(
    view.container.querySelector(
      '[data-report-panel="stale-panel"] .report-panel-meta',
    )?.textContent,
  ).toContain("Stale");
  expect(
    view.container.querySelector(
      '[data-report-panel="other-panel"] .report-panel-meta',
    )?.textContent,
  ).toContain("Other source");
});

it("renders layout tabs interactively instead of stacked sections", async () => {
  const fetch = vi.fn();
  vi.stubGlobal("fetch", fetch);
  const report = {
    title: "Fleet Health",
    sources: [],
    layout: {
      type: "tabs",
      id: "fleet-tabs",
      items: [
        {
          id: "overview",
          label: "Overview",
          children: [{ type: "panel", panel_id: "ov" }],
        },
        {
          id: "hosts",
          label: "Hosts",
          children: [{ type: "panel", panel_id: "hs" }],
        },
      ],
    },
    panels: [
      panel("metric", { value: 4, unit: "hosts" }, { id: "ov", title: "Online" }),
      panel("callout", { tone: "info", text: "All hosts reachable" }, { id: "hs", title: "Host status" }),
    ],
  };

  const view = render(SnapshotReport, { report });
  expect(view.getByText("4 hosts")).toBeTruthy();
  expect(view.queryByText("All hosts reachable")).toBeNull();

  await fireEvent.click(view.getByRole("tab", { name: "Hosts" }));
  expect(view.getByText("All hosts reachable")).toBeTruthy();
  expect(view.queryByText("4 hosts")).toBeNull();
  expect(fetch).not.toHaveBeenCalled();
});
