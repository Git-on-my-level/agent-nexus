import { expect, test } from "@playwright/test";

import { nextPaint } from "../helpers/pageReady.js";
import { installWorkspaceApi } from "../helpers/workspaceApiMock.js";

/**
 * Docs search paints its first page as soon as it arrives
 * (`docsSearchPages.js`): later pages append, and a newer query drops pages
 * still in flight for an older one.
 */
const DOCS = "/o/local/w/local/docs";

function doc(id, title) {
  return {
    id,
    handle: id,
    ref: `document:${id}`,
    title,
    state: "active",
    head_revision_number: 1,
    updated_at: "2026-12-09T10:00:00Z",
    created_at: "2026-12-09T10:00:00Z",
  };
}

/**
 * Serve `/docs/search` from `pages[q]`, one array per page. Every page after
 * the first waits for `release(q)`.
 */
async function routeSearch(page, pages) {
  const gates = new Map();
  const gate = (q) => {
    if (!gates.has(q)) gates.set(q, Promise.withResolvers());
    return gates.get(q);
  };
  const requests = [];
  await page.route(/\/docs\/search(\?|$)/, async (route) => {
    const url = new URL(route.request().url());
    const q = url.searchParams.get("q") ?? "";
    const cursor = url.searchParams.get("cursor") ?? "";
    const index = cursor ? Number(cursor) : 0;
    requests.push({ q, index });
    if (index > 0) await gate(q).promise;
    const all = pages[q] ?? [[]];
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        documents: all[index] ?? [],
        next_cursor: index + 1 < all.length ? String(index + 1) : "",
      }),
    });
  });
  return { requests, release: (q) => gate(q).resolve() };
}

test("search shows page 1 before page 2 resolves", async ({ page }) => {
  await installWorkspaceApi(page, { documents: [] });
  const { requests, release } = await routeSearch(page, {
    release: [
      [doc("d1", "Release checklist"), doc("d2", "Release notes")],
      [doc("d3", "Release retro")],
    ],
  });
  await page.goto(`${DOCS}?q=release`);
  await expect(page.getByText("Release checklist")).toBeVisible();
  await expect(page.getByText("Release notes")).toBeVisible();
  // Page 2 was requested and is still held, yet page 1 is on screen.
  await expect
    .poll(() => requests.filter((r) => r.q === "release").length)
    .toBe(2);
  await expect(page.getByText("Release retro")).toHaveCount(0);
  release("release");
  await expect(page.getByText("Release retro")).toBeVisible();
  await expect(page.getByText("Release checklist")).toBeVisible();
});

test("a changed query discards the old query's late pages", async ({
  page,
}) => {
  await installWorkspaceApi(page, { documents: [] });
  const { requests, release } = await routeSearch(page, {
    alpha: [[doc("a1", "Alpha plan")], [doc("a2", "Alpha late page")]],
    beta: [[doc("b1", "Beta plan")]],
  });
  await page.goto(`${DOCS}?q=alpha`);
  await expect(page.getByText("Alpha plan")).toBeVisible();
  await expect
    .poll(() => requests.filter((r) => r.q === "alpha").length)
    .toBe(2);
  const box = page.getByRole("searchbox", { name: "Search documents" });
  await box.fill("beta");
  await box.press("Enter");
  await expect(page.getByText("Beta plan")).toBeVisible();
  const lateAlpha = page.waitForResponse((response) => {
    const url = new URL(response.url());
    return (
      /\/docs\/search(\?|$)/.test(`${url.pathname}${url.search}`) &&
      url.searchParams.get("q") === "alpha" &&
      url.searchParams.get("cursor") === "1"
    );
  });
  release("alpha");
  // The late page has arrived. A leaked row would be painted by the next
  // frame; its absence then is the drop.
  const late = await lateAlpha;
  await late.finished();
  await nextPaint(page);
  await expect(page.getByText("Alpha late page")).toHaveCount(0);
  await expect(page.getByText("Alpha plan")).toHaveCount(0);
  await expect(page.getByText("Beta plan")).toBeVisible();
});
