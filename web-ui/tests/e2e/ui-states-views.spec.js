import { expect, test } from "@playwright/test";

import { WS, defineStateMatrix, deferred } from "../helpers/uiStateHarness.js";
import { installViewApi, rosterAgent, work } from "../helpers/uiStateRoutes.js";

/**
 * Watch, Initiatives and Agents state & transition matrices. Each view's
 * states and transitions live in `tests/ui-states/catalog.js`; this file
 * only says how to reach and recognise them in a browser.
 */

const firstPaint = { timeout: 20_000 };

/* ---------------------------------------------------------------- Watch -- */

const OBSERVABILITY = work("observability", "Observability", {
  plan: { steps: [{ id: "image", title: "Bake the base image" }] },
  plan_state: { next_steps: ["image"], critical_path: ["image"] },
});
const watchRow = (page) =>
  page.locator('[data-collection-row="card:observability"]');

defineStateMatrix(test, "watch", {
  async setup(page, guards) {
    const api = await installViewApi(page, { work: [OBSERVABILITY] });
    api.allow404 = guards.allow404;
    return { api };
  },
  enter: {
    async loading(page, ctx) {
      ctx.api.hold.brief = deferred();
      await page.goto(`${WS}/watch`);
    },
    async error(page, ctx) {
      // 5xx other than 502-504: transient codes retry for 30s by design.
      ctx.api.fail.brief = { status: 500, message: "Brief failed" };
      await page.goto(`${WS}/watch`);
    },
    async empty(page, ctx) {
      ctx.api.brief = {
        ...ctx.api.brief,
        initiatives: [],
        loops: [],
        daily_digest: [],
      };
      await page.goto(`${WS}/watch`);
    },
  },
  states: {
    async loading(page) {
      await expect(page.getByRole("heading", { name: "Watch" })).toBeVisible(
        firstPaint,
      );
      await expect(page.locator("[data-collection-row]")).toHaveCount(0);
    },
    async error(page) {
      await expect(page.getByRole("button", { name: "Retry" })).toBeVisible(
        firstPaint,
      );
    },
    async empty(page) {
      await expect(page.locator("[data-watch-empty]")).toBeVisible(firstPaint);
    },
    async list(page) {
      await expect(watchRow(page)).toBeVisible(firstPaint);
      await expect(page.getByRole("button", { name: "Retry" })).toHaveCount(0);
      await expect(
        watchRow(page).locator("[data-collection-toggle]"),
      ).toHaveAttribute("aria-expanded", "false");
    },
    async "row.expanded"(page) {
      const row = watchRow(page);
      await expect(row.locator("[data-collection-details]")).toBeVisible();
      await expect(row.locator("[data-collection-toggle]")).toHaveAttribute(
        "aria-expanded",
        "true",
      );
    },
    async lanes(page) {
      await expect(page.locator("[data-swimlane-board]")).toBeVisible();
      await expect(page).toHaveURL(/view=lanes/);
    },
    async loops(page) {
      await expect(page).toHaveURL(/tab=loops/);
      await expect(page.locator('[data-watch-tab="loops"]')).toHaveAttribute(
        "aria-selected",
        "true",
      );
    },
    async initiative(page) {
      await expect(
        page.getByRole("heading", { name: "Observability" }).first(),
      ).toBeVisible(firstPaint);
    },
  },
  transitions: {
    async "loading>list"(_page, ctx) {
      ctx.api.hold.brief.resolve();
      delete ctx.api.hold.brief;
    },
    async "error>list"(page, ctx) {
      delete ctx.api.fail.brief;
      await page.getByRole("button", { name: "Retry" }).click();
    },
    async "empty>lanes"(page) {
      await page.locator('[data-watch-view="lanes"]').click();
    },
    async "list>row.expanded"(page) {
      await watchRow(page).locator("[data-collection-toggle]").click();
    },
    async "row.expanded>list"(page) {
      await watchRow(page).locator("[data-collection-toggle]").click();
    },
    async "row.expanded>initiative"(page) {
      await watchRow(page).locator("[data-details-open]").click();
    },
    async "initiative>list"(page) {
      await page.goBack();
    },
    async "list>lanes"(page) {
      await page.locator('[data-watch-view="lanes"]').click();
    },
    async "lanes>loops"(page) {
      await page.locator('[data-watch-tab="loops"]').click();
    },
    async "loops>list"(page) {
      await page.locator('[data-watch-tab="initiatives"]').click();
      await page.locator('[data-watch-view="list"]').click();
    },
  },
});

/* ---------------------------------------------------------- Initiatives -- */

const WORK = [
  work("release", "Release candidate"),
  work("docs", "Document the outcome", { phase: "review" }),
  work("vendor", "Vendor acknowledgement", { phase: "blocked" }),
];

defineStateMatrix(test, "initiatives", {
  async setup(page, guards) {
    const api = await installViewApi(page, {
      work: WORK.map((w) => ({ ...w })),
    });
    api.allow404 = guards.allow404;
    return { api };
  },
  enter: {
    async loading(page, ctx) {
      ctx.api.hold.work = deferred();
      await page.goto(`${WS}/initiatives`);
    },
    async error(page, ctx) {
      ctx.api.fail.work = { status: 500, message: "Read failed upstream" };
      await page.goto(`${WS}/initiatives`);
    },
    async empty(page, ctx) {
      ctx.later = ctx.api.work;
      ctx.api.work = [];
      await page.goto(`${WS}/initiatives`);
    },
  },
  states: {
    async loading(page) {
      await expect(page.getByText("Loading initiatives…")).toBeVisible(
        firstPaint,
      );
    },
    async error(page) {
      await expect(
        page.getByText("Initiatives could not be refreshed"),
      ).toBeVisible(firstPaint);
      await expect(
        page.getByRole("button", { name: "Retry", exact: true }),
      ).toBeEnabled();
    },
    async empty(page) {
      await expect(page.getByText("Nothing tracked yet")).toBeVisible(
        firstPaint,
      );
    },
    async table(page) {
      await expect(
        page.getByRole("link", { name: "Release candidate" }).first(),
      ).toBeVisible(firstPaint);
      await expect(page.getByText("Loading initiatives…")).toHaveCount(0);
    },
    async "no-match"(page) {
      await expect(page.getByText("No matching initiatives")).toBeVisible();
    },
    async board(page) {
      await expect(page).toHaveURL(/view=board/);
      await expect(
        page.locator('[data-work-ref="card:release"]'),
      ).toBeVisible();
    },
    async detail(page) {
      await expect(
        page.getByRole("heading", { name: "Release candidate" }).first(),
      ).toBeVisible(firstPaint);
    },
    async "detail.missing"(page) {
      await expect(page.getByText("Initiative not found")).toBeVisible(
        firstPaint,
      );
      await expect(page.getByRole("button", { name: "Retry" })).toHaveCount(0);
    },
  },
  transitions: {
    async "loading>table"(_page, ctx) {
      ctx.api.hold.work.resolve();
      delete ctx.api.hold.work;
    },
    async "error>table"(page, ctx) {
      delete ctx.api.fail.work;
      await page.getByRole("button", { name: "Retry", exact: true }).click();
    },
    async "empty>table"(page, ctx) {
      ctx.api.work = ctx.later;
      await page.reload();
    },
    async "table>no-match"(page) {
      const search = page.getByRole("searchbox", {
        name: "Search initiatives",
      });
      await search.fill("zzz-no-such-initiative");
      await search.press("Enter");
    },
    async "no-match>table"(page) {
      const search = page.getByRole("searchbox", {
        name: "Search initiatives",
      });
      await search.fill("");
      await search.press("Enter");
    },
    async "table>board"(page) {
      await page.getByRole("link", { name: "By placement" }).click();
    },
    async "board>table"(page) {
      await page.getByRole("link", { name: "Table", exact: true }).click();
    },
    async "table>detail"(page) {
      await page
        .getByRole("link", { name: "Release candidate" })
        .first()
        .click();
    },
    async "detail>table"(page) {
      await page.goBack();
    },
    async "table>detail.missing"(page) {
      await page.goto(`${WS}/initiatives/card%3Amissing`);
    },
    async "detail.missing>table"(page) {
      await page.getByRole("button", { name: "Back to initiatives" }).click();
    },
  },
});

/* --------------------------------------------------------------- Agents -- */

const ROSTER = [
  rosterAgent("builder", "build-node-01", "working"),
  rosterAgent("builder", "build-node-02", "idle"),
  rosterAgent("reviewer", "alex-notebook-pro", "waiting_on_human", {
    open_asks_count: 1,
  }),
];

defineStateMatrix(test, "agents", {
  async setup(page, guards) {
    const api = await installViewApi(page, { roster: ROSTER });
    api.allow404 = guards.allow404;
    return { api };
  },
  enter: {
    async empty(page, ctx) {
      ctx.api.roster = [];
      await page.goto(`${WS}/agents`);
    },
    async roster(page) {
      await page.goto(`${WS}/agents`);
    },
  },
  states: {
    async empty(page) {
      await expect(
        page.getByRole("heading", { name: "Connect an agent" }),
      ).toBeVisible(firstPaint);
    },
    async roster(page) {
      const roster = page.locator("[data-agents-roster]");
      await expect(roster).toBeVisible(firstPaint);
      // Same name on two machines: both rows, each told apart by its host.
      await expect(
        page.locator('[data-agent-row="builder.build-node-01"]'),
      ).toBeVisible();
      await expect(
        page.locator('[data-agent-row="builder.build-node-02"]'),
      ).toBeVisible();
    },
    async filtered(page) {
      await expect(
        page.locator('[data-agent-row="reviewer.alex-notebook-pro"]'),
      ).toBeVisible();
      await expect(
        page.locator('[data-agent-row="builder.build-node-01"]'),
      ).toHaveCount(0);
    },
    async "no-match"(page) {
      await expect(page.locator("[data-agent-row]")).toHaveCount(0);
    },
    async detail(page) {
      await expect(page).toHaveURL(/\/agents\/builder\.build-node-01$/);
      await expect(
        page.getByRole("heading", { name: "builder", exact: true }),
      ).toBeVisible(firstPaint);
    },
  },
  transitions: {
    async "empty>roster"(page, ctx) {
      ctx.api.roster = ROSTER;
      await page.reload();
    },
    async "roster>filtered"(page) {
      await page
        .getByRole("searchbox", { name: "Filter agents" })
        .fill("review");
    },
    async "filtered>no-match"(page) {
      await page
        .getByRole("searchbox", { name: "Filter agents" })
        .fill("zzz-nobody");
    },
    async "no-match>roster"(page) {
      const filter = page.getByRole("searchbox", { name: "Filter agents" });
      await filter.press("Escape");
      await expect(filter).toHaveValue("");
    },
    async "roster>detail"(page) {
      await page
        .locator('[data-agent-row="builder.build-node-01"]')
        .getByRole("link")
        .first()
        .click();
    },
    async "detail>roster"(page) {
      await page.goBack();
    },
  },
});
