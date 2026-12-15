/**
 * Watch state & transition catalog: Initiatives (rows open inline, Done
 * fold, navigation into a linked initiative), the tab row by mouse and by
 * arrow keys, Loops with state filters, Trends, the Lanes layout, a cold
 * load, a failed first read (banner + Retry, never the raw body), a failed
 * refresh over cached data, and the empty set.
 */

import { expect } from "@playwright/test";

import { waitForAppReady } from "../../helpers/pageReady.js";
import {
  deferred,
  installWorkspaceApi,
} from "../../helpers/workspaceApiMock.js";
import {
  EMPTY_BRIEF,
  WATCH_PATH,
  briefBody,
  installWatchApi,
} from "../fixtures/watch.js";

const tab = (page, key) => page.locator(`[data-watch-tab="${key}"]`);
const rowOf = (page, ref) => page.locator(`[data-collection-row="${ref}"]`);
const observability = (page) => rowOf(page, "card:observability");

/** Reload with no session view cache, as a first visit in a new tab. */
async function coldReload(page) {
  await page.evaluate(() => sessionStorage.clear());
  await page.reload();
}

async function expectTab(page, key) {
  await expect(tab(page, key)).toHaveAttribute("aria-selected", "true");
}

export default {
  id: "watch",
  title: "Watch",
  initial: "initiatives",
  async setup(ctx) {
    ctx.api = await installWatchApi(ctx.page, installWorkspaceApi);
    await ctx.page.goto(WATCH_PATH);
    await waitForAppReady(ctx.page);
  },
  states: {
    initiatives: {
      label: "Initiatives list",
      async check({ page }) {
        await expectTab(page, "initiatives");
        await expect(observability(page)).toBeVisible();
        await expect(page.locator("[data-watch-summary]")).toContainText(
          "open",
        );
      },
    },
    rowOpen: {
      label: "Initiative row open inline",
      async check({ page }) {
        const row = observability(page);
        await expect(row.locator("[data-collection-toggle]")).toHaveAttribute(
          "aria-expanded",
          "true",
        );
        await expect(
          row.locator("[data-collection-details] [data-details-steps]"),
        ).toContainText("Bake the base image");
      },
    },
    doneShown: {
      label: "Done fold opened",
      async check({ page }) {
        await expect(rowOf(page, "card:docs-refresh")).toBeVisible();
      },
    },
    loops: {
      label: "Loops tab",
      async check({ page }) {
        await expectTab(page, "loops");
        await expect(page).toHaveURL(/tab=loops/);
      },
    },
    trends: {
      label: "Trends tab",
      async check({ page }) {
        await expectTab(page, "trends");
      },
    },
    lanes: {
      label: "Lanes layout",
      async check({ page }) {
        await expect(page).toHaveURL(/view=lanes/);
        await expect(page.locator('[data-watch-view="lanes"]')).toHaveAttribute(
          "aria-pressed",
          "true",
        );
      },
    },
    failed: {
      label: "First read failed",
      async check({ page }) {
        // The brief client retries a gateway timeout with backoff first.
        await expect(page.getByText("Couldn't load Watch.")).toBeVisible({
          timeout: 20_000,
        });
        await expect(page.getByText("upstream-gateway-error-body")).toHaveCount(
          0,
        );
      },
    },
    stale: {
      label: "Refresh failed over cached data",
      async check({ page }) {
        await expect(page.getByText(/Couldn't refresh/)).toBeVisible({
          timeout: 20_000,
        });
        await expect(observability(page)).toBeVisible();
      },
    },
    empty: {
      label: "No initiatives",
      async check({ page }) {
        await expect(page.locator("[data-watch-empty]")).toBeVisible();
      },
    },
    initiative: {
      label: "Linked initiative page",
      async check({ page }) {
        await expect(page).toHaveURL(/\/initiatives\/observability$/);
      },
    },
  },
  transitions: [
    {
      id: "row-open-click",
      from: "initiatives",
      to: "rowOpen",
      async run({ page }) {
        await observability(page).locator("[data-collection-toggle]").click();
      },
    },
    {
      id: "row-close-keyboard",
      from: "rowOpen",
      to: "initiatives",
      async run({ page }) {
        const toggle = observability(page).locator("[data-collection-toggle]");
        await toggle.focus();
        await page.keyboard.press("Enter");
      },
      async check({ page }) {
        const toggle = observability(page).locator("[data-collection-toggle]");
        await expect(toggle).toHaveAttribute("aria-expanded", "false");
        await expect(toggle).toBeFocused();
        await expect(
          observability(page).locator("[data-collection-details]"),
        ).toHaveCount(0);
      },
    },
    {
      id: "open-linked-initiative",
      from: "rowOpen",
      to: "initiative",
      async run({ page }) {
        await observability(page).locator("[data-details-open]").click();
      },
    },
    {
      id: "back-to-watch",
      from: "initiative",
      to: "initiatives",
      async run({ page }) {
        await page.goBack();
      },
    },
    {
      id: "open-done-fold",
      from: "initiatives",
      to: "doneShown",
      async run({ page }) {
        await page.locator("[data-collection-folded]").click();
      },
    },
    {
      id: "tab-loops-click",
      from: ["initiatives", "doneShown"],
      to: "loops",
      async run({ page }) {
        await tab(page, "loops").click();
      },
    },
    {
      // A tablist with a roving tabindex has to answer the arrow keys, or
      // every tab but the selected one is unreachable from the keyboard.
      id: "tab-arrow-keys",
      from: "loops",
      to: "trends",
      async run({ page }) {
        await tab(page, "loops").focus();
        await page.keyboard.press("ArrowRight");
      },
      async check({ page }) {
        await expect(tab(page, "trends")).toBeFocused();
      },
    },
    {
      id: "tab-home-key",
      from: "trends",
      to: "initiatives",
      async run({ page }) {
        await tab(page, "trends").focus();
        await page.keyboard.press("Home");
      },
      async check({ page }) {
        await expect(tab(page, "initiatives")).toBeFocused();
      },
    },
    {
      id: "loops-filter",
      from: "loops",
      to: "loops",
      async run({ page, data }) {
        const pill = page.locator("[data-collection-filter]").first();
        data.pill = (await pill.count()) ? pill : null;
        if (data.pill) await data.pill.click();
      },
      async check({ data }) {
        if (!data.pill) return;
        await expect(data.pill).toHaveAttribute("aria-pressed", "true");
        await data.pill.click();
        await expect(data.pill).toHaveAttribute("aria-pressed", "false");
      },
    },
    {
      id: "view-lanes",
      from: "initiatives",
      to: "lanes",
      async run({ page }) {
        await page.locator('[data-watch-view="lanes"]').click();
      },
    },
    {
      id: "view-list",
      from: "lanes",
      to: "initiatives",
      async run({ page }) {
        await page.locator('[data-watch-view="list"]').click();
      },
    },
    {
      // A held first read shows the skeleton; rows replace it.
      id: "cold-load",
      from: "initiatives",
      to: "initiatives",
      async run({ page, api }) {
        const gate = deferred();
        api.hold.brief = gate;
        await coldReload(page);
        await expect(observability(page)).toHaveCount(0);
        delete api.hold.brief;
        gate.resolve();
      },
    },
    {
      id: "first-read-fails",
      from: "initiatives",
      to: "failed",
      async run({ page, api }) {
        api.fail.brief = true;
        await coldReload(page);
      },
    },
    {
      id: "retry-recovers",
      from: "failed",
      to: "initiatives",
      async run({ page, api }) {
        delete api.fail.brief;
        await page.getByRole("button", { name: "Retry" }).click();
      },
    },
    {
      id: "refresh-fails-keeps-data",
      from: "initiatives",
      to: "stale",
      async run({ page, api }) {
        api.fail.brief = true;
        // A reload paints the session's cached brief, then re-reads it.
        await page.reload();
      },
    },
    {
      id: "stale-retry",
      from: "stale",
      to: "initiatives",
      async run({ page, api }) {
        delete api.fail.brief;
        await page.getByRole("button", { name: "Retry" }).click();
      },
      async check({ page }) {
        await expect(page.getByText(/Couldn't refresh/)).toHaveCount(0);
      },
    },
    {
      id: "empty-set",
      from: "initiatives",
      to: "empty",
      async run({ page, api }) {
        api.brief = briefBody(EMPTY_BRIEF);
        await coldReload(page);
      },
    },
  ],
};
