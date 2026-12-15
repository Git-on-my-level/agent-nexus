/**
 * Docs state & transition catalog: the list (search, filters, empty, error
 * and retry, create form), the reader (more-actions menu, version history,
 * an old revision, the editor), the threaded doc's discussion rail, the
 * settings page, the revision resolver, detail error + retry, and
 * stale-response safety when switching documents mid-flight.
 */

import { expect } from "@playwright/test";

import {
  deferred,
  installWorkspaceApi,
} from "../../helpers/workspaceApiMock.js";
import { waitForAppReady } from "../../helpers/pageReady.js";
import { DOCS_PATH, installDocsApi } from "../fixtures/docs.js";

const docHeading = (page, title) =>
  page.getByRole("heading", { name: title, exact: true }).first();
const searchBox = (page) =>
  page.getByRole("searchbox", { name: "Search documents" });
const rowLink = (page, title) =>
  page.locator("a.doc-row-link").filter({ hasText: title });

async function openDoc(page, id) {
  await page.goto(`${DOCS_PATH}/${id}`);
  await waitForAppReady(page);
}

export default {
  id: "docs",
  title: "Docs",
  initial: "list",
  async setup(ctx) {
    ctx.api = await installDocsApi(ctx.page, installWorkspaceApi);
    await ctx.page.goto(DOCS_PATH);
    await waitForAppReady(ctx.page);
  },
  states: {
    list: {
      label: "Docs list",
      async check({ page }) {
        await expect(rowLink(page, "Meeting notes")).toBeVisible();
      },
    },
    searchHits: {
      label: "Search with results",
      async check({ page }) {
        await expect(rowLink(page, "Meeting notes")).toBeVisible();
      },
    },
    noMatch: {
      label: "Search with no matches",
      async check({ page }) {
        await expect(page.getByText("No matching docs")).toBeVisible();
      },
    },
    filters: {
      label: "Filter panel open",
      async check({ page }) {
        await expect(page.getByTestId("docs-filter-panel")).toBeVisible();
      },
    },
    listError: {
      label: "List failed to load",
      async check({ page }) {
        await expect(page.getByText(/index unavailable/)).toBeVisible();
      },
    },
    empty: {
      label: "No docs yet",
      async check({ page }) {
        await expect(page.getByText("No docs yet")).toBeVisible();
      },
    },
    create: {
      label: "New doc form",
      async check({ page }) {
        await expect(
          page.getByRole("textbox", { name: "Head content (Markdown) *" }),
        ).toBeVisible();
      },
    },
    reader: {
      label: "Plain doc reader",
      async check({ page }) {
        await expect(docHeading(page, "Meeting notes")).toBeVisible();
      },
    },
    moreMenu: {
      label: "More actions menu",
      async check({ page }) {
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    history: {
      label: "Version history open",
      async check({ page }) {
        await expect(page.getByText("Current version")).toBeVisible();
      },
    },
    oldRevision: {
      label: "Viewing an old revision",
      async check({ page }) {
        await expect(page.getByText(/Viewing version 1/)).toBeVisible();
      },
    },
    editor: {
      label: "Editing a new version",
      async check({ page }) {
        await expect(
          page.getByRole("textbox", { name: "Content (Markdown)" }),
        ).toBeVisible();
      },
    },
    threaded: {
      label: "Threaded doc with discussion rail",
      async check({ page }) {
        await expect(docHeading(page, "Launch readiness")).toBeVisible();
      },
    },
    archived: {
      label: "Archived doc",
      async check({ page }) {
        await expect(
          page.getByText(/This document was archived/),
        ).toBeVisible();
      },
    },
    detailError: {
      label: "Detail failed to load",
      async check({ page }) {
        await expect(
          page.getByText(/document store unavailable/),
        ).toBeVisible();
      },
    },
    settings: {
      label: "Doc settings page",
      async check({ page }) {
        await expect(
          page.getByRole("textbox", { name: "Short description" }),
        ).toBeVisible();
      },
    },
  },
  transitions: [
    {
      id: "search-hits",
      from: "list",
      to: "searchHits",
      async run({ page, api }) {
        api.searchResults = [api.docList[0]];
        await searchBox(page).fill("meeting");
        await page.getByRole("button", { name: "Search", exact: true }).click();
      },
      async check({ api }) {
        await expect
          .poll(() => api.calls.some((c) => c.name === "searchDocuments"))
          .toBe(true);
      },
    },
    {
      id: "search-no-match",
      from: "searchHits",
      to: "noMatch",
      async run({ page, api }) {
        api.searchResults = [];
        await searchBox(page).fill("zz-no-such-doc");
        await page.getByRole("button", { name: "Search", exact: true }).click();
      },
    },
    {
      id: "clear-search",
      from: "noMatch",
      to: "list",
      async run({ page, api }) {
        api.searchResults = null;
        await searchBox(page).fill("");
        await searchBox(page).press("Enter");
      },
    },
    {
      id: "open-filters",
      from: "list",
      to: "filters",
      async run({ page }) {
        await page.getByTestId("docs-filters-toggle").click();
      },
    },
    {
      id: "filter-archived",
      from: "filters",
      to: "filters",
      async run({ page }) {
        await page.getByRole("checkbox", { name: "Archived" }).check();
      },
      async check({ page }) {
        await expect(page).toHaveURL(/state=archived/);
        await expect(rowLink(page, "Release runbook")).toBeVisible();
      },
    },
    {
      id: "list-fails",
      from: "list",
      to: "listError",
      async run({ page, api }) {
        api.fail.listDocuments = { message: "document index unavailable" };
        await page.reload();
      },
    },
    {
      id: "list-retry-recovers",
      from: "listError",
      to: "list",
      async run({ page, api }) {
        delete api.fail.listDocuments;
        await page.getByRole("button", { name: "Retry" }).click();
      },
      async check({ page }) {
        await expect(page.getByText(/index unavailable/)).toHaveCount(0);
      },
    },
    {
      id: "list-empty",
      from: "list",
      to: "empty",
      async run({ page, api }) {
        api.savedDocList = api.docList;
        api.docList = [];
        await page.reload();
      },
    },
    {
      id: "empty-to-list",
      from: "empty",
      to: "list",
      async run({ page, api }) {
        api.docList = api.savedDocList;
        await page.reload();
      },
    },
    {
      id: "open-create",
      from: "list",
      to: "create",
      async run({ page }) {
        await page.getByRole("button", { name: "New doc" }).click();
      },
    },
    {
      id: "create-validation",
      from: "create",
      to: "create",
      async run({ page }) {
        await page.getByRole("button", { name: "Create doc" }).click();
      },
      async check({ page }) {
        await expect(page.getByText("Title is required.")).toBeVisible();
      },
    },
    {
      id: "open-reader",
      from: "list",
      to: "reader",
      async run({ page }) {
        await rowLink(page, "Meeting notes").click();
      },
      async check({ page }) {
        await expect(page).toHaveURL(/\/docs\/doc-plain-notes$/);
      },
    },
    {
      id: "open-more-menu",
      from: "reader",
      to: "moreMenu",
      async run({ page }) {
        await page.getByRole("button", { name: "More actions" }).click();
      },
    },
    {
      id: "escape-more-menu",
      from: "moreMenu",
      to: "reader",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page }) {
        await expect(page.getByRole("menu")).toHaveCount(0);
        await expect(
          page.getByRole("button", { name: "More actions" }),
        ).toBeFocused();
      },
    },
    {
      id: "open-history",
      from: "moreMenu",
      to: "history",
      async run({ page }) {
        await page.getByRole("menuitem", { name: "Version history" }).click();
      },
    },
    {
      id: "view-old-revision",
      from: "history",
      to: "oldRevision",
      async run({ page }) {
        await page.getByRole("button", { name: /Version 1/ }).click();
      },
    },
    {
      id: "return-to-current",
      from: "oldRevision",
      to: "history",
      async run({ page }) {
        await page.getByRole("button", { name: "Return to current" }).click();
      },
      async check({ page }) {
        await expect(page.getByText(/Viewing version 1/)).toHaveCount(0);
      },
    },
    {
      id: "close-history",
      from: "history",
      to: "reader",
      async run({ page }) {
        await page.getByRole("button", { name: "Close history" }).click();
      },
      async check({ page }) {
        await expect(page.getByText("Current version")).toHaveCount(0);
      },
    },
    {
      // A failed history read must say so, not claim there is no history.
      id: "history-fails",
      from: "reader",
      to: "reader",
      async run({ page, api }) {
        api.fail.getDocumentHistory = { message: "history store unavailable" };
        await page.getByRole("button", { name: "More actions" }).click();
        await page.getByRole("menuitem", { name: "Version history" }).click();
        await expect(
          page.getByText("Version history didn’t load"),
        ).toBeVisible();
        await expect(page.getByText("No earlier revisions found.")).toHaveCount(
          0,
        );
        delete api.fail.getDocumentHistory;
        await page.getByRole("button", { name: "Retry" }).click();
        await expect(page.getByText("Current version")).toBeVisible();
        await page.getByRole("button", { name: "Close history" }).click();
      },
    },
    {
      id: "open-editor",
      from: "reader",
      to: "editor",
      async run({ page }) {
        await page.getByRole("button", { name: "Edit", exact: true }).click();
      },
    },
    {
      id: "editor-modes-dirty",
      from: "editor",
      to: "editor",
      async run({ page }) {
        await page.getByRole("tab", { name: "Preview" }).click();
        await page.getByRole("tab", { name: "Write" }).click();
        await page
          .getByRole("textbox", { name: "Content (Markdown)" })
          .fill("# Meeting notes\n\nRevised.");
      },
      async check({ page }) {
        await expect(page.getByText("Unsaved changes")).toBeVisible();
      },
    },
    {
      id: "save-version",
      from: "editor",
      to: "reader",
      async run({ page }) {
        await page
          .getByRole("textbox", { name: "Content (Markdown)" })
          .fill("# Meeting notes\n\nRevised after review.");
        await page.getByRole("button", { name: "Save version" }).click();
      },
      async check({ page, api }) {
        await expect(page.getByText("Revised after review.")).toBeVisible();
        expect(
          api.calls.filter((c) => c.name === "updateDocument"),
        ).toHaveLength(1);
      },
    },
    {
      // Leave a doc whose read is still in flight and open another: the late
      // answer must not paint over the doc now shown.
      id: "stale-doc-ignored",
      from: "list",
      to: "threaded",
      async run({ page, api }) {
        const gate = deferred();
        api.hold["getDocument:doc-plain-notes"] = gate;
        await rowLink(page, "Meeting notes").click();
        await expect(page.locator(".doc-loading")).toBeVisible();
        await page.goBack();
        await rowLink(page, "Launch readiness").click();
        await expect(docHeading(page, "Launch readiness")).toBeVisible();
        delete api.hold["getDocument:doc-plain-notes"];
        gate.resolve();
        await page.waitForTimeout(300);
      },
      async check({ page }) {
        await expect(docHeading(page, "Meeting notes")).toHaveCount(0);
        await expect(page).toHaveURL(/\/docs\/doc-launch$/);
      },
    },
    {
      id: "rail-versions-tab",
      from: "threaded",
      to: "threaded",
      async run({ page }) {
        await page.getByRole("tab", { name: "Versions" }).click();
        await expect(page.getByText("Current version")).toBeVisible();
        await page.getByRole("tab", { name: /^Discussion/ }).click();
      },
      async check({ page }) {
        await expect(
          page.getByText("Keep support handoff visible in the intro."),
        ).toBeVisible();
      },
    },
    {
      // Select a phrase in the body: the Comment pill opens the rail composer
      // with the quote, and posting sends one anchored comment.
      id: "selection-comment",
      from: "threaded",
      to: "threaded",
      async run({ page, api }) {
        await page.evaluate(() => {
          const root = document.querySelector(".js-doc-markdown-body");
          const target = Array.from(root.querySelectorAll("p")).find((el) =>
            el.textContent.includes("Check the callback copy"),
          );
          target.scrollIntoView({ block: "center", behavior: "instant" });
          const range = document.createRange();
          range.selectNodeContents(target);
          const selection = window.getSelection();
          selection.removeAllRanges();
          selection.addRange(range);
          root.dispatchEvent(new MouseEvent("mouseup", { bubbles: true }));
        });
        await page.getByRole("button", { name: "Comment" }).click();
        await expect(page.locator(".msg-composer")).toContainText(
          "Check the callback copy",
        );
        await page.locator("#message-text").fill("Tighten this sentence.");
        await page
          .locator(".msg-composer")
          .getByRole("button", { name: "Comment", exact: true })
          .click();
        await expect
          .poll(() => api.calls.filter((c) => c.name === "postEvent").length)
          .toBe(1);
      },
      async check({ page }) {
        await expect(page.locator("#message-text")).toHaveValue("");
      },
    },
    {
      id: "open-archived",
      from: "threaded",
      to: "archived",
      async run({ page }) {
        await openDoc(page, "doc-runbook");
      },
    },
    {
      id: "unarchive",
      from: "archived",
      to: "archived",
      async run({ page }) {
        await page.getByRole("button", { name: "Unarchive" }).click();
        await expect(page.getByText(/This document was archived/)).toHaveCount(
          0,
        );
        // Back to archived for the state check.
        await page.getByRole("button", { name: "More actions" }).click();
        await page.getByRole("menuitem", { name: "Archive" }).click();
        const confirm = page.getByRole("dialog");
        if (await confirm.count())
          await confirm.getByRole("button", { name: "Archive" }).click();
      },
    },
    {
      id: "detail-fails",
      from: "reader",
      to: "detailError",
      async run({ page, api }) {
        api.fail["getDocument:doc-plain-notes"] = {
          message: "document store unavailable",
        };
        await page.reload();
      },
    },
    {
      id: "detail-retry-recovers",
      from: "detailError",
      to: "reader",
      async run({ page, api }) {
        delete api.fail["getDocument:doc-plain-notes"];
        await page.getByRole("button", { name: "Retry" }).click();
      },
    },
    {
      id: "open-settings",
      from: "reader",
      to: "settings",
      async run({ page }) {
        await page.goto(`${DOCS_PATH}/doc-plain-notes/edit`);
      },
    },
    {
      id: "revision-resolver",
      from: "settings",
      to: "oldRevision",
      async run({ page }) {
        await page.goto(`${DOCS_PATH}/revisions/rev-doc-plain-notes-1`);
      },
      async check({ page }) {
        await expect(page).toHaveURL(
          /\/docs\/doc-plain-notes\?revision=rev-doc-plain-notes-1$/,
        );
      },
    },
  ],
};
