import { expect, test } from "@playwright/test";

import { WS, defineStateMatrix, deferred } from "../helpers/uiStateHarness.js";
import { documentRow, installViewApi } from "../helpers/uiStateRoutes.js";

/**
 * Docs and global chrome (sidebar, command palette, account menu) state &
 * transition matrices. Catalog: `tests/ui-states/catalog.js`.
 */

const firstPaint = { timeout: 20_000 };
const heading = (page, name) =>
  page.getByRole("heading", { name, exact: true }).first();

/** A real in-app link click, so SvelteKit navigates on the client. */
async function clientNavigate(page, href) {
  await page.evaluate((target) => {
    const a = document.createElement("a");
    a.href = target;
    a.textContent = "matrix-nav";
    document.body.append(a);
    a.click();
    a.remove();
  }, href);
}

/* ----------------------------------------------------------------- Docs -- */

const DOCS = [
  documentRow("doc-release", "Release runbook"),
  documentRow("doc-notes", "Meeting notes"),
  documentRow("doc-slow", "Slow archive"),
];

defineStateMatrix(test, "docs", {
  async setup(page, guards) {
    const api = await installViewApi(page, {
      documents: DOCS.map((d) => ({ ...d })),
    });
    api.allow404 = guards.allow404;
    return { api };
  },
  enter: {
    async loading(page, ctx) {
      ctx.api.hold.listDocuments = deferred();
      await page.goto(`${WS}/docs`);
    },
    async error(page, ctx) {
      ctx.api.fail.listDocuments = { message: "Document index unavailable" };
      await page.goto(`${WS}/docs`);
    },
    async empty(page, ctx) {
      ctx.later = ctx.api.documents;
      ctx.api.documents = [];
      await page.goto(`${WS}/docs`);
    },
  },
  states: {
    async loading(page) {
      await expect(heading(page, "Docs")).toBeVisible(firstPaint);
      await expect(page.getByText("Release runbook")).toHaveCount(0);
    },
    async error(page) {
      await expect(page.getByText(/Document index unavailable/)).toBeVisible(
        firstPaint,
      );
      await expect(page.getByRole("button", { name: /Retry/ })).toBeEnabled();
    },
    async empty(page) {
      await expect(page.getByText("No docs yet")).toBeVisible(firstPaint);
    },
    async list(page) {
      await expect(page.getByText("Release runbook").first()).toBeVisible(
        firstPaint,
      );
      await expect(page.getByText("Meeting notes").first()).toBeVisible();
    },
    async "search.results"(page) {
      await expect(page.getByText("Release runbook").first()).toBeVisible();
      await expect(page.getByText("Meeting notes")).toHaveCount(0);
    },
    async "search.none"(page) {
      await expect(page.getByText("No matching docs")).toBeVisible();
    },
    async reader(page) {
      await expect(heading(page, "Release runbook")).toBeVisible(firstPaint);
      await expect(
        page.getByText("Current body for Release runbook.").first(),
      ).toBeVisible();
      await expect(page.getByText(/Viewing version 1/)).toHaveCount(0);
    },
    async "reader.history"(page) {
      await expect(page.getByText("Current version").first()).toBeVisible();
    },
    async "reader.old-revision"(page) {
      await expect(page.getByText(/Viewing version 1/).first()).toBeVisible();
      await expect(page.getByText("First draft body.").first()).toBeVisible();
    },
    async "reader.other"(page) {
      await expect(page).toHaveURL(/\/docs\/doc-notes$/);
      await expect(heading(page, "Meeting notes")).toBeVisible(firstPaint);
      // The slow doc's late answer must never paint over the open one.
      await expect(
        page.getByText("Current body for Slow archive."),
      ).toHaveCount(0);
      await expect(heading(page, "Slow archive")).toHaveCount(0);
    },
    async edit(page) {
      await expect(
        page.getByRole("textbox", { name: "Content (Markdown)" }),
      ).toBeVisible(firstPaint);
    },
  },
  transitions: {
    async "loading>list"(_page, ctx) {
      ctx.api.hold.listDocuments.resolve();
      delete ctx.api.hold.listDocuments;
    },
    async "error>list"(page, ctx) {
      delete ctx.api.fail.listDocuments;
      await page.getByRole("button", { name: /Retry/ }).click();
    },
    async "empty>list"(page, ctx) {
      ctx.api.documents = ctx.later;
      await page.reload();
    },
    async "list>search.results"(page) {
      await page
        .getByRole("searchbox", { name: "Search documents" })
        .fill("runbook");
      await page.getByRole("button", { name: "Search", exact: true }).click();
    },
    async "search.results>search.none"(page) {
      await page
        .getByRole("searchbox", { name: "Search documents" })
        .fill("zzz-no-such-doc");
      await page.getByRole("button", { name: "Search", exact: true }).click();
    },
    async "search.none>list"(page) {
      await page.getByRole("searchbox", { name: "Search documents" }).fill("");
      await page.getByRole("button", { name: "Search", exact: true }).click();
    },
    async "list>reader"(page) {
      await page.getByText("Release runbook").first().click();
    },
    async "reader>reader.history"(page) {
      await page.getByRole("button", { name: "More actions" }).click();
      await page.getByRole("menuitem", { name: "Version history" }).click();
    },
    async "reader.history>reader.old-revision"(page) {
      await page.getByRole("button", { name: /Version 1/ }).click();
    },
    async "reader.old-revision>reader"(page) {
      await page.getByRole("button", { name: "Return to current" }).click();
      const close = page.getByRole("button", { name: "Close history" });
      if (await close.isVisible()) await close.click();
    },
    async "reader>reader.other"(page, ctx) {
      const slow = deferred();
      ctx.api.hold["getDocument:doc-slow"] = slow;
      await clientNavigate(page, `${WS}/docs/doc-slow`);
      await clientNavigate(page, `${WS}/docs/doc-notes`);
      await expect(heading(page, "Meeting notes")).toBeVisible(firstPaint);
      slow.resolve();
      delete ctx.api.hold["getDocument:doc-slow"];
      await page.waitForTimeout(400);
    },
    async "reader.other>list"(page) {
      await page
        .getByRole("navigation", { name: "Primary" })
        .getByRole("link", { name: "Docs" })
        .click();
    },
    async "reader>edit"(page) {
      await page.getByRole("button", { name: "Edit", exact: true }).click();
    },
    async "edit>reader"(page) {
      await page.getByRole("button", { name: "Cancel" }).click();
    },
  },
});

/* --------------------------------------------------------------- Chrome -- */

const primaryNav = (page) => page.getByRole("navigation", { name: "Primary" });
const palette = (page) => page.getByRole("dialog", { name: "Command palette" });
const paletteInput = (page) =>
  page.getByRole("combobox", { name: "Search commands and workspace" });

async function expectActiveNav(page, name) {
  await expect(
    primaryNav(page).getByRole("link", { name, exact: true }),
  ).toHaveAttribute("aria-current", "page");
}

defineStateMatrix(test, "chrome", {
  async setup(page, guards) {
    const api = await installViewApi(page, {
      documents: DOCS.map((d) => ({ ...d })),
    });
    api.allow404 = guards.allow404;
    return { api };
  },
  enter: {
    async shell(page) {
      await page.goto(`${WS}/watch`);
    },
  },
  states: {
    async shell(page) {
      await expect(page).toHaveURL(/\/watch/);
      await expect(heading(page, "Watch")).toBeVisible(firstPaint);
      await expectActiveNav(page, "Watch");
      await expect(palette(page)).toHaveCount(0);
    },
    async "nav.initiatives"(page) {
      await expect(page).toHaveURL(/\/initiatives$/);
      await expect(heading(page, "Initiatives")).toBeVisible(firstPaint);
      await expectActiveNav(page, "Initiatives");
    },
    async "nav.docs"(page) {
      await expect(page).toHaveURL(/\/docs$/);
      await expect(heading(page, "Docs")).toBeVisible(firstPaint);
      await expectActiveNav(page, "Docs");
      await expect(palette(page)).toHaveCount(0);
    },
    async "nav.agents"(page) {
      await expect(page).toHaveURL(/\/agents$/);
      await expect(heading(page, "Agents")).toBeVisible(firstPaint);
      await expectActiveNav(page, "Agents");
    },
    async "nav.inbox"(page) {
      await expect(page).toHaveURL(/\/inbox$/);
      await expect(heading(page, "Inbox")).toBeVisible(firstPaint);
    },
    async "palette.open"(page) {
      await expect(palette(page)).toBeVisible();
      await expect(paletteInput(page)).toBeFocused();
      await expect(paletteInput(page)).toHaveValue("");
      expect(await page.getByRole("option").count()).toBeGreaterThan(3);
    },
    async "palette.filtered"(page) {
      await expect(
        page.getByRole("option", { name: /^Docs\b/ }).first(),
      ).toBeVisible();
      await expect(paletteInput(page)).toBeFocused();
    },
    async "palette.empty"(page) {
      await expect(palette(page).getByText("No matches")).toBeVisible();
    },
    async "account.menu"(page) {
      await expect(page.getByRole("menu")).toBeVisible();
      await expect(
        page.getByRole("menuitem", { name: "Access" }).first(),
      ).toBeVisible();
    },
  },
  transitions: {
    async "shell>nav.initiatives"(page) {
      await primaryNav(page).getByRole("link", { name: "Initiatives" }).click();
    },
    async "nav.initiatives>nav.docs"(page) {
      await primaryNav(page).getByRole("link", { name: "Docs" }).click();
    },
    async "nav.docs>nav.agents"(page) {
      await primaryNav(page).getByRole("link", { name: "Agents" }).click();
    },
    async "nav.agents>shell"(page) {
      await primaryNav(page).getByRole("link", { name: "Watch" }).click();
    },
    async "shell>palette.open"(page) {
      await page.keyboard.press("ControlOrMeta+k");
    },
    async "palette.open>palette.filtered"(page) {
      await paletteInput(page).pressSequentially("doc");
    },
    async "palette.filtered>palette.empty"(page) {
      await paletteInput(page).fill("zzqxw-no-command");
    },
    async "palette.empty>palette.open"(page) {
      await paletteInput(page).fill("");
    },
    async "palette.empty>shell"(page) {
      await page.keyboard.press("Escape");
    },
    async "palette.open>shell"(page) {
      await page.keyboard.press("Escape");
    },
    async "palette.filtered>nav.docs"(page) {
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("ArrowUp");
      await expect(page.getByRole("option").first()).toHaveAttribute(
        "aria-selected",
        "true",
      );
      await page.keyboard.press("Enter");
    },
    async "shell>account.menu"(page) {
      await page.getByRole("button", { name: "Account menu" }).click();
    },
    async "account.menu>shell"(page) {
      await page.keyboard.press("Escape");
      await expect(page.getByRole("menu")).toHaveCount(0);
      await expect(
        page.getByRole("button", { name: "Account menu" }),
      ).toBeFocused();
    },
    async "shell>nav.inbox"(page) {
      await primaryNav(page).getByRole("link", { name: "Inbox" }).click();
    },
    async "nav.inbox>nav.agents"(page) {
      // The palette's global "G then A" works on Inbox too: a closed drawer
      // must not count as an open modal that swallows it.
      await page.locator("body").click({ position: { x: 5, y: 5 } });
      await page.keyboard.press("g");
      await page.keyboard.press("a");
    },
  },
});
