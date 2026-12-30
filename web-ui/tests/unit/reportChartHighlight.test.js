// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/svelte";
import { getInstanceByDom } from "echarts/core";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ReportChart from "../../src/lib/components/reports/ReportChart.svelte";
import { formatMarkLineTime } from "../../src/lib/reportChartEmphasis.js";
import {
  REPORT_CHART_PALETTES,
  buildReportChartOption,
  contrastRatio,
  reportSeriesColors,
} from "../../src/lib/visualReportCharts.js";

// The real renderer draws into jsdom here: the regression these guard against
// lived in how ECharts resolves highlights, which a mocked chart cannot show.

const NOW = 1798497600000;
const HOUR = 3_600_000;
const CODEX = "codex-2 (weekly)";
const CLAUDE = "claude-1 (weekly)";

const line = (name, values, split = true) => ({
  type: "line",
  name,
  ...(split ? { dashedAfter: NOW } : {}),
  data: values.map((value, i) => [NOW + (i - 2) * HOUR, value]),
});
const limits = (...extra) => ({
  option: {
    xAxis: { type: "time" },
    yAxis: { type: "value", name: "Used (%)", min: 0, max: 100 },
    series: [
      line(CODEX, [20, 40, 60, 75, 90]),
      line(CLAUDE, [10, 20, 30, 35, 40]),
      ...extra,
    ],
  },
});

const colors = reportSeriesColors("ocean", "#0b0d12");

/** The drawn line paths of one series, by its palette colour. */
function linesOf(view, index) {
  return [...view.container.querySelectorAll(".chart-surface svg path")]
    .filter(
      (path) =>
        path.getAttribute("stroke")?.toLowerCase() ===
          colors[index].toLowerCase() && path.getAttribute("fill") === "none",
    )
    .map((path) => ({
      dashed: path.hasAttribute("stroke-dasharray"),
      width: Number(path.getAttribute("stroke-width")),
      opacity:
        Number(path.getAttribute("opacity") ?? 1) *
        Number(path.getAttribute("stroke-opacity") ?? 1),
    }));
}

async function draw(data) {
  const view = render(ReportChart, { data, title: "Usage limits" });
  const surface = view.container.querySelector(".chart-surface");
  await waitFor(() => expect(surface.querySelector("svg")).toBeTruthy());
  const chart = getInstanceByDom(surface);
  /** Let Svelte apply the state, then draw without waiting for a frame. */
  const settle = async () => {
    await Promise.resolve();
    await new Promise((resolve) => setTimeout(resolve));
    chart.getZr().flush();
  };
  await settle();
  return { view, chart, settle };
}

const expectWhole = (lines, check) => {
  expect(lines.map((entry) => entry.dashed).sort()).toEqual([false, true]);
  for (const entry of lines) check(entry);
};
const crisp = ({ opacity, width }) => {
  expect(opacity).toBeGreaterThanOrEqual(0.8);
  expect(width).toBeGreaterThanOrEqual(2.5);
};
const muted = ({ opacity }) => expect(opacity).toBeCloseTo(0.22, 5);

/** What iOS Safari sends for one tap on a button. */
async function tap(button) {
  await fireEvent.pointerEnter(button, { pointerType: "touch" });
  await fireEvent.pointerLeave(button, { pointerType: "touch" });
  await fireEvent.mouseEnter(button);
  await fireEvent.focus(button);
  await fireEvent.click(button);
}

beforeEach(() => {
  // jsdom has no canvas; ECharts then estimates text widths.
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("dashedAfter highlight", () => {
  it("keeps both halves of the selected series and dims the rest", async () => {
    const { view, settle } = await draw(limits());
    const before = [linesOf(view, 0), linesOf(view, 1)];
    for (const lines of before)
      expectWhole(lines, ({ opacity }) =>
        expect(opacity).toBeGreaterThanOrEqual(0.8),
      );

    const button = view.getByRole("button", { name: CODEX });
    await fireEvent.click(button);
    await settle();
    expect(button.getAttribute("aria-pressed")).toBe("true");
    expectWhole(linesOf(view, 0), crisp);
    expectWhole(linesOf(view, 1), muted);

    await fireEvent.click(button);
    await settle();
    expect([linesOf(view, 0), linesOf(view, 1)]).toEqual(before);
  });

  it("previews another series over a pin, then returns to the pin", async () => {
    const { view, settle } = await draw(limits());
    await fireEvent.click(view.getByRole("button", { name: CODEX }));
    const other = view.getByRole("button", { name: CLAUDE });
    await fireEvent.pointerEnter(other, { pointerType: "mouse" });
    await settle();
    expectWhole(linesOf(view, 0), muted);
    expectWhole(linesOf(view, 1), crisp);

    await fireEvent.pointerLeave(other, { pointerType: "mouse" });
    await settle();
    expectWhole(linesOf(view, 0), crisp);
    expectWhole(linesOf(view, 1), muted);
  });

  it("previews a legend item under the mouse and an unsplit sibling", async () => {
    const { view, settle } = await draw(
      limits(line("baseline", [50, 50, 50, 50, 50], false)),
    );
    const button = view.getByRole("button", { name: "baseline" });
    await fireEvent.pointerEnter(button, { pointerType: "mouse" });
    await settle();
    expect(linesOf(view, 2)).toHaveLength(1);
    crisp(linesOf(view, 2)[0]);
    expectWhole(linesOf(view, 0), muted);

    await fireEvent.pointerLeave(button, { pointerType: "mouse" });
    await settle();
    expect(linesOf(view, 0)[0].opacity).toBeGreaterThanOrEqual(0.8);
  });

  it.each(["observed", "projected"])(
    "hovering the %s half on the canvas keeps its other half",
    async (half) => {
      const { view, chart, settle } = await draw(limits());
      const type = half === "observed" ? "solid" : "dashed";
      const path = chart
        .getZr()
        .storage.getDisplayList(true)
        .find(
          (el) =>
            el.type === "ec-polyline" &&
            el.style.stroke === colors[0] &&
            el.style.lineDash === type,
        );
      expect(path).toBeTruthy();
      const { handler } = chart.getZr();
      handler.dispatchToElement({ target: path }, "mouseover", {});
      await settle();
      expectWhole(linesOf(view, 0), crisp);
      expectWhole(linesOf(view, 1), muted);

      handler.dispatchToElement({ target: path }, "mouseout", {});
      await settle();
      expect(linesOf(view, 1)[0].opacity).toBeGreaterThanOrEqual(0.8);
    },
  );
});

describe("touch", () => {
  it("pins on the first tap and lets go on the second", async () => {
    const { view, settle } = await draw(limits());
    const before = linesOf(view, 1);
    const button = view.getByRole("button", { name: CODEX });
    await tap(button);
    await settle();
    expect(button.getAttribute("aria-pressed")).toBe("true");
    expectWhole(linesOf(view, 1), muted);

    await tap(button);
    await settle();
    expect(button.getAttribute("aria-pressed")).toBe("false");
    expect(linesOf(view, 1)).toEqual(before);
  });

  it("unpins when empty chart space is tapped, not a mark", async () => {
    const { view, chart, settle } = await draw(limits());
    const button = view.getByRole("button", { name: CODEX });
    await tap(button);
    chart.getZr().trigger("click", { target: {} });
    await settle();
    expect(button.getAttribute("aria-pressed")).toBe("true");

    chart.getZr().trigger("click", {});
    await settle();
    expect(button.getAttribute("aria-pressed")).toBe("false");
    expect(linesOf(view, 1)[0].opacity).toBeGreaterThanOrEqual(0.8);
  });

  it("pinning a legend item overrides any lingering canvas hover", async () => {
    const { view, chart, settle } = await draw(limits());
    const path = chart
      .getZr()
      .storage.getDisplayList(true)
      .find(
        (el) =>
          el.type === "ec-polyline" &&
          el.style.stroke === colors[1] &&
          el.style.lineDash === "solid",
      );
    chart.getZr().handler.dispatchToElement({ target: path }, "mouseover", {});
    await settle();
    expectWhole(linesOf(view, 1), crisp);
    expectWhole(linesOf(view, 0), muted);

    await tap(view.getByRole("button", { name: CODEX }));
    await settle();
    expectWhole(linesOf(view, 0), crisp);
    expectWhole(linesOf(view, 1), muted);
  });
});

describe("other chart types", () => {
  it.each(["bar", "scatter"])("dims the other %s series", async (type) => {
    const { view, chart, settle } = await draw({
      option: {
        xAxis: { type: "category", data: ["Mon", "Tue"] },
        yAxis: { type: "value" },
        series: [
          { type, name: "Opened", data: [3, 5] },
          { type, name: "Closed", data: [2, 4] },
        ],
      },
    });
    const opacities = () =>
      chart.getOption().series.map((entry) => entry.itemStyle.opacity ?? 1);
    const button = view.getByRole("button", { name: "Closed" });
    await fireEvent.click(button);
    await settle();
    expect(opacities()).toEqual([0.22, 1]);
    await fireEvent.click(button);
    await settle();
    expect(opacities()).toEqual([1, 1]);
  });

  it("still highlights a pie slice through ECharts", async () => {
    const { view, chart, settle } = await draw({
      option: {
        series: [
          {
            type: "pie",
            name: "State",
            data: [
              { name: "Done", value: 3 },
              { name: "Open", value: 2 },
            ],
          },
        ],
      },
    });
    const dispatch = vi.spyOn(chart, "dispatchAction");
    const button = view.getByRole("button", { name: "Open" });
    await fireEvent.click(button);
    await settle();
    expect(dispatch.mock.calls.map(([action]) => action)).toEqual([
      { type: "downplay", seriesIndex: 0, name: "Done" },
      { type: "highlight", seriesIndex: 0, name: "Open" },
    ]);
    dispatch.mockClear();
    await fireEvent.click(button);
    await settle();
    expect(dispatch.mock.calls.every(([a]) => a.type === "downplay")).toBe(
      true,
    );
  });
});

describe("narrow container", () => {
  it("trades the rotated axis name and side gutters for plot width", () => {
    const wide = buildReportChartOption(limits());
    const narrow = buildReportChartOption(limits(), {}, { narrow: true });
    expect(wide.yAxis[0].nameLocation).toBe("middle");
    expect(wide.grid.left).toBe(52);
    expect(narrow.yAxis[0]).toMatchObject({
      name: "Used (%)",
      nameLocation: "end",
      nameRotate: 0,
    });
    expect(narrow.yAxis[0].nameTextStyle.align).toBe("left");
    expect(narrow.grid.left).toBeLessThanOrEqual(36);
    expect(narrow.grid.right).toBeLessThanOrEqual(10);
    expect(narrow.series).toEqual(wide.series);
  });

  it("labels donut slices by share, since the legend names them", () => {
    const pie = (legend) => ({
      option: {
        ...legend,
        series: [
          {
            type: "pie",
            name: "Spend",
            data: [
              { name: "Claude", value: 1 },
              { name: "Codex", value: 2 },
            ],
          },
        ],
      },
    });
    const label = (data) =>
      buildReportChartOption(data, {}, { narrow: true }).series[0].label;
    expect(label(pie()).formatter).toBe("{d}%");
    expect(label(pie({ legend: { show: false } })).formatter).toContain("{b}");
  });

  it("switches on the measured chart width", async () => {
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(340);
    const { chart } = await draw(limits());
    expect(chart.getOption().yAxis[0].nameLocation).toBe("end");
  });
});

describe("bidirectional chart to legend highlight", () => {
  it("enables line stroke events on observed and projected halves", () => {
    const built = buildReportChartOption(limits());
    expect(built.series).toHaveLength(4);
    for (const s of built.series) expect(s.triggerEvent).toBe(true);
  });

  it.each(["observed", "projected"])(
    "hovering and clicking the %s half of a dashedAfter line highlights and pins its legend pill",
    async (half) => {
      const { view, chart, settle } = await draw(limits());
      const codexBtn = view.getByRole("button", { name: CODEX });
      const claudeBtn = view.getByRole("button", { name: CLAUDE });
      const type = half === "observed" ? "solid" : "dashed";
      const path = chart
        .getZr()
        .storage.getDisplayList(true)
        .find(
          (el) =>
            el.type === "ec-polyline" &&
            el.style.stroke === colors[0] &&
            el.style.lineDash === type,
        );
      expect(path).toBeTruthy();

      const { handler } = chart.getZr();
      handler.dispatchToElement({ target: path }, "mouseover", {});
      await settle();
      expect(codexBtn.classList.contains("chart-legend__item--active")).toBe(
        true,
      );
      expect(claudeBtn.classList.contains("chart-legend__item--muted")).toBe(
        true,
      );

      handler.dispatchToElement({ target: path }, "mouseout", {});
      await settle();
      expect(codexBtn.classList.contains("chart-legend__item--active")).toBe(
        false,
      );
      expect(claudeBtn.classList.contains("chart-legend__item--muted")).toBe(
        false,
      );

      handler.dispatchToElement({ target: path }, "click", {});
      await settle();
      expect(codexBtn.getAttribute("aria-pressed")).toBe("true");
      expect(codexBtn.classList.contains("chart-legend__item--active")).toBe(
        true,
      );
      expect(claudeBtn.classList.contains("chart-legend__item--muted")).toBe(
        true,
      );
      expectWhole(linesOf(view, 0), crisp);
      expectWhole(linesOf(view, 1), muted);

      // Clicking the same line again unpins cleanly.
      handler.dispatchToElement({ target: path }, "click", {});
      await settle();
      expect(codexBtn.getAttribute("aria-pressed")).toBe("false");
      expect(codexBtn.classList.contains("chart-legend__item--active")).toBe(
        false,
      );
      expect(claudeBtn.classList.contains("chart-legend__item--muted")).toBe(
        false,
      );
    },
  );

  it("syncs bar hover and click to the matching legend pill", async () => {
    const { view, chart, settle } = await draw({
      option: {
        xAxis: { type: "category", data: ["Mon", "Tue"] },
        yAxis: { type: "value" },
        series: [
          { type: "bar", name: "Opened", data: [3, 5] },
          { type: "bar", name: "Closed", data: [2, 4] },
        ],
      },
    });
    const openedBtn = view.getByRole("button", { name: "Opened" });
    const closedBtn = view.getByRole("button", { name: "Closed" });
    const rect = chart
      .getZr()
      .storage.getDisplayList(true)
      .find(
        (el) =>
          el.type === "rect" &&
          el.style?.fill?.toLowerCase() === colors[1].toLowerCase(),
      );
    expect(rect).toBeTruthy();

    const { handler } = chart.getZr();
    handler.dispatchToElement({ target: rect }, "mouseover", {});
    await settle();
    expect(closedBtn.classList.contains("chart-legend__item--active")).toBe(
      true,
    );
    expect(openedBtn.classList.contains("chart-legend__item--muted")).toBe(
      true,
    );

    handler.dispatchToElement({ target: rect }, "click", {});
    await settle();
    expect(closedBtn.getAttribute("aria-pressed")).toBe("true");
    expect(
      chart.getOption().series.map((entry) => entry.itemStyle.opacity ?? 1),
    ).toEqual([0.22, 1]);

    handler.dispatchToElement({ target: rect }, "click", {});
    await settle();
    expect(closedBtn.getAttribute("aria-pressed")).toBe("false");
    expect(
      chart.getOption().series.map((entry) => entry.itemStyle.opacity ?? 1),
    ).toEqual([1, 1]);
  });

  it("syncs pie slice hover and click to the matching legend pill", async () => {
    const { view, chart, settle } = await draw({
      option: {
        series: [
          {
            type: "pie",
            name: "State",
            data: [
              { name: "Done", value: 3 },
              { name: "Open", value: 2 },
            ],
          },
        ],
      },
    });
    const doneBtn = view.getByRole("button", { name: "Done" });
    const openBtn = view.getByRole("button", { name: "Open" });
    const sector = chart
      .getZr()
      .storage.getDisplayList(true)
      .find(
        (el) =>
          el.type === "sector" &&
          el.style?.fill?.toLowerCase() === colors[1].toLowerCase(),
      );
    expect(sector).toBeTruthy();

    const { handler } = chart.getZr();
    handler.dispatchToElement({ target: sector }, "mouseover", {});
    await settle();
    expect(openBtn.classList.contains("chart-legend__item--active")).toBe(true);
    expect(doneBtn.classList.contains("chart-legend__item--muted")).toBe(true);

    handler.dispatchToElement({ target: sector }, "click", {});
    await settle();
    expect(openBtn.getAttribute("aria-pressed")).toBe("true");
    expect(openBtn.classList.contains("chart-legend__item--active")).toBe(true);
    expect(doneBtn.classList.contains("chart-legend__item--muted")).toBe(true);

    handler.dispatchToElement({ target: sector }, "click", {});
    await settle();
    expect(openBtn.getAttribute("aria-pressed")).toBe("false");
    expect(openBtn.classList.contains("chart-legend__item--active")).toBe(
      false,
    );
  });

  it("syncs graph node hover and click to its category legend pill", async () => {
    const { view, chart, settle } = await draw({
      option: {
        series: [
          {
            type: "graph",
            name: "Deps",
            layout: "none",
            categories: [{ name: "Core" }, { name: "UI" }],
            data: [
              { id: "api", name: "api", x: 10, y: 10, category: 0 },
              { id: "web", name: "web", x: 80, y: 10, category: 1 },
            ],
            links: [{ source: "api", target: "web" }],
          },
        ],
      },
    });
    const coreBtn = view.getByRole("button", { name: "Core" });
    const uiBtn = view.getByRole("button", { name: "UI" });
    const node = chart
      .getZr()
      .storage.getDisplayList(true)
      .find(
        (el) =>
          el.type !== "tspan" &&
          el.style?.fill?.toLowerCase() === colors[1].toLowerCase(),
      );
    expect(node).toBeTruthy();

    const { handler } = chart.getZr();
    handler.dispatchToElement({ target: node }, "mouseover", {});
    await settle();
    expect(uiBtn.classList.contains("chart-legend__item--active")).toBe(true);
    expect(coreBtn.classList.contains("chart-legend__item--muted")).toBe(true);

    handler.dispatchToElement({ target: node }, "click", {});
    await settle();
    expect(uiBtn.getAttribute("aria-pressed")).toBe("true");
    expect(uiBtn.classList.contains("chart-legend__item--active")).toBe(true);

    handler.dispatchToElement({ target: node }, "click", {});
    await settle();
    expect(uiBtn.getAttribute("aria-pressed")).toBe("false");
  });
});

describe("chart ergonomics upgrades", () => {
  const RESET_CODEX = NOW + 18 * HOUR;
  const RESET_CODEX2 = NOW + 18 * HOUR + 60_000; // 1 min later -> collides in default overview
  const RESET_CLAUDE = NOW + 48 * HOUR;

  const limitsWithResets = () => ({
    option: {
      xAxis: { type: "time", min: NOW - 48 * HOUR, max: NOW + 72 * HOUR },
      yAxis: { type: "value", name: "Used (%)", min: 0, max: 100 },
      series: [
        {
          ...line(CODEX, [20, 40, 60, 75, 90]),
          markLine: {
            data: [
              { name: "Now", xAxis: NOW },
              { name: "100% limit", yAxis: 100 },
              { name: "codex resets", xAxis: RESET_CODEX },
            ],
          },
        },
        {
          ...line("codex-2", [15, 30, 50, 65, 80]),
          markLine: {
            data: [{ name: "codex-2 resets", xAxis: RESET_CODEX2 }],
          },
        },
        {
          ...line(CLAUDE, [10, 20, 30, 35, 40]),
          markLine: {
            data: [{ name: "claude-1 resets", xAxis: RESET_CLAUDE }],
          },
        },
      ],
    },
  });

  it("suppresses colliding default markLine labels within 3% span while keeping structural lines", () => {
    const built = buildReportChartOption(limitsWithResets());
    // Series 0 base has Now (structural), 100% limit (structural), codex resets (labeled)
    const s0 = built.series[0].markLine.data;
    expect(s0[0]).toEqual({ name: "Now", xAxis: NOW });
    expect(s0[1]).toEqual({ name: "100% limit", yAxis: 100 });
    expect(s0[2].label).toBeUndefined();
    expect(s0[2].lineStyle.opacity).toBe(0.55);
    // Series 1 ("codex-2") base is at index 2 (after series 0's solid + dashed)
    const s1 = built.series[2].markLine.data;
    expect(s1[0].label).toEqual({ show: false });
    // Series 2 ("claude-1") base is at index 4, far from codex -> keeps label
    const s2 = built.series[4].markLine.data;
    expect(s2[0].label).toBeUndefined();
  });

  it("highlights active series markLine in series color with localized time, dims muted, keeps structural neutral", async () => {
    const { view, chart, settle } = await draw(limitsWithResets());
    // Select "codex-2" (whose default label was suppressed due to collision!)
    const codex2Btn = view.getByRole("button", { name: "codex-2" });
    await fireEvent.click(codex2Btn);
    await settle();

    const activeSeries = chart.getOption().series;
    // Structural lines on series 0 stay muted neutral (opacity 0.45), while codex's event line is dimmed & hidden
    const s0Ml = activeSeries[0].markLine.data;
    expect(s0Ml[0].lineStyle.opacity).toBe(0.45);
    expect(s0Ml[0].label.show).toBe(true);
    expect(s0Ml[1].lineStyle.opacity).toBe(0.45);
    expect(s0Ml[2].lineStyle.opacity).toBe(0.12);
    expect(s0Ml[2].label.show).toBe(false);

    // Active series ("codex-2", series index 2) markLine is colored, thick, z=10, and reveals localized time!
    const expectedTime = formatMarkLineTime(RESET_CODEX2);
    const s1Ml = activeSeries[2].markLine;
    expect(s1Ml.z).toBe(10);
    expect(s1Ml.data[0].lineStyle).toMatchObject({
      color: colors[1],
      width: 2,
      opacity: 1,
    });
    expect(s1Ml.data[0].label).toMatchObject({
      show: true,
      color: colors[1],
      fontWeight: 600,
      formatter: `codex-2 resets · ${expectedTime}`,
    });

    // Verify rendered SVG actually contains the localized timestamp label
    const svgText = view.container.querySelector(".chart-surface svg").textContent;
    expect(svgText).toContain(`codex-2 resets · ${expectedTime}`);
    expect(svgText).not.toContain("claude-1 resets");

    // Muted series ("claude-1", series index 4) markLine is dimmed & label hidden
    const s2Ml = activeSeries[4].markLine.data[0];
    expect(s2Ml.lineStyle.opacity).toBe(0.12);
    expect(s2Ml.label.show).toBe(false);

    // Pressing Escape unpins and restores default markLine overview (re-hiding colliding codex-2 label)
    await fireEvent.keyDown(window, { key: "Escape" });
    await settle();
    expect(codex2Btn.getAttribute("aria-pressed")).toBe("false");
    const restored = chart.getOption().series;
    expect(restored[0].markLine.data[0].lineStyle.opacity).toBe(0.7);
    expect(restored[0].markLine.data[2].lineStyle.opacity).toBe(0.55);
    expect(restored[0].markLine.data[2].label.show).toBe(true);
    expect(restored[2].markLine.data[0].label.show).toBe(false);
    expect(restored[4].markLine.data[0].label.show).toBe(true);
  });

  it("expands every palette to 12 unique WCAG >= 3:1 colors so 9-series charts never collide", () => {
    for (const [name, ramps] of Object.entries(REPORT_CHART_PALETTES)) {
      for (const [mode, bgs] of [
        ["dark", ["#0b0d12", "#161922"]],
        ["light", ["#ffffff", "#f7f6f2"]],
      ]) {
        const ramp = ramps[mode];
        expect(ramp.length, `${name}.${mode}`).toBe(12);
        expect(new Set(ramp).size, `${name}.${mode} unique`).toBe(12);
        for (const hex of ramp) {
          for (const bg of bgs) {
            expect(
              contrastRatio(hex, bg),
              `${name}.${mode} ${hex} vs ${bg}`,
            ).toBeGreaterThanOrEqual(3);
          }
        }
      }
    }
    const nineSeries = {
      option: {
        xAxis: { type: "time" },
        yAxis: { type: "value" },
        series: Array.from({ length: 9 }, (_, i) =>
          line(`plan-${i + 1}`, [10 + i, 20 + i, 30 + i, 40 + i], false),
        ),
      },
    };
    const built = buildReportChartOption(nineSeries);
    expect(new Set(built.color.slice(0, 9)).size).toBe(9);
  });

  it("uses dashed crosshair axisPointer on line/scatter, shadow on bar, and clean month+day time ticks", () => {
    const lineOpt = buildReportChartOption(limitsWithResets());
    expect(lineOpt.tooltip.axisPointer).toMatchObject({
      type: "line",
      lineStyle: { width: 1, type: "dashed" },
    });
    expect(lineOpt.xAxis[0].axisPointer).toMatchObject({
      show: true,
      type: "line",
      lineStyle: { width: 1, type: "dashed" },
    });
    expect(lineOpt.xAxis[0].axisLabel.formatter).toMatchObject({
      year: "{MMM} {d}",
      month: "{MMM} {d}",
      day: "{MMM} {d}",
    });

    const barOpt = buildReportChartOption({
      option: {
        xAxis: { type: "category", data: ["Mon", "Tue"] },
        yAxis: { type: "value" },
        series: [{ type: "bar", name: "Count", data: [2, 4] }],
      },
    });
    expect(barOpt.tooltip.axisPointer.type).toBe("shadow");
  });
});
