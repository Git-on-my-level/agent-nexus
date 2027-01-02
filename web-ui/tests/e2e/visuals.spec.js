import { test, expect, proposal } from "./desk.js";

const visuals = [
  {
    type: "metric-strip",
    title: "Release health",
    data: {
      items: [
        { label: "Error rate", value: "0.4%", detail: "last hour", entity: "canary", delta: "-0.1%", delta_tone: "positive" },
        { label: "p95 latency", value: "212 ms", detail: "last hour", entity: "stable" },
      ],
    },
  },
  {
    type: "chart",
    title: "Errors by track",
    data: {
      option: {
        xAxis: { type: "category", data: ["Mon", "Tue", "Wed"] },
        yAxis: { type: "value" },
        series: [
          { type: "line", name: "Canary", entity: "canary", data: [4, 3, 2] },
          { type: "line", name: "Stable", entity: "stable", data: [5, 5, 6] },
        ],
      },
    },
  },
  {
    type: "table",
    title: "Checks",
    data: {
      columns: ["Track", "Status", "Ask"],
      rows: ["canary", "stable"].map((entity) => ({
        entity,
        source_ids: [],
        cells: [
          entity,
          { pill: "Needs you", tone: "warning" },
          { link: "/hosted/inbox?open=local/t", label: "Decide" },
        ],
      })),
    },
  },
];

for (const [name, viewport] of [
  ["desktop", { width: 1440, height: 900 }],
  ["phone", { width: 390, height: 844 }],
]) {
  test(`shows dashboards and linked visuals in an ask on ${name}`, async ({ page, desk }) => {
    await page.setViewportSize(viewport);
    await desk.ask({
      ...proposal,
      visuals,
      dashboard_links: [{ slug: "release", label: "Release dashboard", entity: "canary", panel_id: "errors" }],
    });
    await desk.open();
    if (name === "phone") await page.getByRole("listitem").getByRole("button").click();
    const card = page.getByRole("region", { name: "Proposal" });
    await expect(card.getByRole("link", { name: "Release dashboard" })).toHaveAttribute(
      "href",
      "/?dashboard=release&workspace=local&entity=canary#errors",
    );
    await expect(card.locator("[data-report-panel]")).toHaveCount(3);
    await expect(card.locator(".chart-surface svg")).toBeVisible();
    await card.getByRole("row", { name: /^canary/ }).getByText("Needs you").click();
    await expect(card.locator(".metric.entity-pinned")).toContainText("Error rate");
    const clipped = await card.evaluate((root) =>
      [root, ...root.querySelectorAll("[data-ask-visuals]")]
        .filter((el) => el.scrollWidth > el.clientWidth + 1)
        .map((el) => el.className),
    );
    expect(clipped).toEqual([]);
  });
}
