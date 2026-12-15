/**
 * Global chrome: sidebar navigation and its active indicator, the command
 * palette (Ctrl/Cmd+K open, filter, arrow keys, Enter to jump, Escape and
 * focus restoration), "G then <key>" jumps, and the keyboard-help dialog.
 * Every page here runs on the shared mocked workspace.
 */

import { expect } from "@playwright/test";

import { installWorkspaceApi } from "../../helpers/workspaceApiMock.js";
import { waitForAppReady } from "../../helpers/pageReady.js";
import { INBOX_PATH, inboxSeed } from "../fixtures/inbox.js";

const WS = "/o/local/w/local";
const palette = (page) => page.getByRole("dialog", { name: "Command palette" });
const paletteInput = (page) =>
  page.getByRole("combobox", { name: "Search commands and workspace" });
// The Inbox draws its own rail and every other page the app rail; both are
// the page's visible <aside> landmark.
const rail = (page) => page.locator("aside:visible").first();
const railLink = (page, name) =>
  rail(page).getByRole("link", { name, exact: true });

async function expectPage(page, path, title) {
  await expect(page).toHaveURL(new RegExp(`${path}(?:[/?#]|$)`));
  await expect(
    page.getByRole("heading", { level: 1, name: title, exact: true }).first(),
  ).toBeVisible();
}

/** Opens the palette from a known element so focus restoration is testable. */
async function openPalette(page, data) {
  const opener = page.locator("main").getByRole("searchbox").first();
  if (await opener.count()) {
    await opener.focus();
    data.opener = opener;
  } else {
    data.opener = null;
  }
  await page.keyboard.press("ControlOrMeta+k");
  await expect(palette(page)).toBeVisible();
}

export default {
  id: "chrome",
  title: "Global chrome & command palette",
  initial: "inbox",
  async setup(ctx) {
    ctx.api = await installWorkspaceApi(ctx.page, inboxSeed());
    await ctx.page.goto(INBOX_PATH);
    await waitForAppReady(ctx.page);
  },
  states: {
    inbox: {
      label: "Inbox page",
      async check({ page }) {
        await expect(
          page.locator("[data-component='InboxShell']"),
        ).toBeVisible();
      },
    },
    agents: {
      label: "Agents page",
      async check({ page }) {
        await expectPage(page, `${WS}/agents`, "Agents");
      },
    },
    docs: {
      label: "Docs page",
      async check({ page }) {
        await expectPage(page, `${WS}/docs`, "Docs");
      },
    },
    initiatives: {
      label: "Initiatives page",
      async check({ page }) {
        await expectPage(page, `${WS}/initiatives`, "Initiatives");
      },
    },
    palette: {
      label: "Command palette open",
      async check({ page }) {
        await expect(palette(page)).toBeVisible();
        await expect(paletteInput(page)).toBeFocused();
      },
    },
    paletteFiltered: {
      label: "Command palette filtered",
      async check({ page }) {
        await expect(palette(page).getByRole("option").first()).toBeVisible();
      },
    },
    help: {
      label: "Keyboard help dialog",
      async check({ page }) {
        await expect(
          page.getByRole("dialog", { name: /shortcuts/i }),
        ).toBeVisible();
      },
    },
  },
  transitions: [
    {
      id: "rail-to-agents",
      from: ["inbox", "docs", "initiatives"],
      to: "agents",
      async run({ page }) {
        await railLink(page, "Agents").click();
      },
      async check({ page }) {
        await expect(railLink(page, "Agents")).toHaveAttribute(
          "aria-current",
          "page",
        );
      },
    },
    {
      id: "rail-to-docs",
      from: "agents",
      to: "docs",
      async run({ page }) {
        await railLink(page, "Docs").click();
      },
      async check({ page }) {
        await expect(railLink(page, "Docs")).toHaveAttribute(
          "aria-current",
          "page",
        );
        await expect(railLink(page, "Agents")).not.toHaveAttribute(
          "aria-current",
          "page",
        );
      },
    },
    {
      id: "rail-to-initiatives",
      from: "docs",
      to: "initiatives",
      async run({ page }) {
        await railLink(page, "Initiatives").click();
      },
    },
    {
      id: "g-then-i-jumps",
      from: "agents",
      to: "initiatives",
      async run({ page }) {
        await page.locator("main h1").first().click();
        await page.keyboard.press("g");
        await page.keyboard.press("i");
      },
    },
    {
      id: "palette-open",
      from: ["inbox", "docs"],
      to: "palette",
      async run({ page, data }) {
        await openPalette(page, data);
      },
    },
    {
      id: "palette-escape-restores-focus",
      from: "palette",
      to: "inbox",
      async run({ page }) {
        await page.keyboard.press("Escape");
        await expect(palette(page)).toHaveCount(0);
        // From Docs the palette returns there; route home for the walk.
        if (!/\/inbox/.test(page.url())) await railLink(page, "Inbox").click();
      },
      async check({ page, data }) {
        if (data.opener && /\/inbox/.test(page.url()))
          await expect(data.opener).toBeFocused();
      },
    },
    {
      id: "palette-filter",
      from: "palette",
      to: "paletteFiltered",
      async run({ page }) {
        await paletteInput(page).fill("agents");
      },
      async check({ page }) {
        await expect(
          palette(page)
            .getByRole("option", { name: /Agents/ })
            .first(),
        ).toBeVisible();
      },
    },
    {
      id: "palette-arrow-keys",
      from: "paletteFiltered",
      to: "paletteFiltered",
      async run({ page }) {
        await paletteInput(page).fill("");
        await expect(palette(page).getByRole("option").nth(1)).toBeVisible();
        await page.keyboard.press("ArrowDown");
      },
      async check({ page }) {
        const selected = palette(page).locator(
          '[role="option"][aria-selected="true"]',
        );
        await expect(selected).toHaveCount(1);
        const id = await selected.getAttribute("id");
        await expect(paletteInput(page)).toHaveAttribute(
          "aria-activedescendant",
          id ?? "",
        );
        await expect(paletteInput(page)).toBeFocused();
      },
    },
    {
      id: "palette-no-match",
      from: "paletteFiltered",
      to: "paletteFiltered",
      async run({ page }) {
        await paletteInput(page).fill("zz-nothing-matches-this");
      },
      async check({ page }) {
        await expect(palette(page)).toContainText(/No matches|No results/);
        await paletteInput(page).fill("agents");
      },
    },
    {
      id: "palette-enter-jumps",
      from: "paletteFiltered",
      to: "agents",
      async run({ page }) {
        await paletteInput(page).fill("agents");
        await expect(
          palette(page)
            .getByRole("option", { name: /Agents/ })
            .first(),
        ).toBeVisible();
        // Put the Agents destination under the cursor, then Enter.
        const options = palette(page).getByRole("option");
        const names = await options.allInnerTexts();
        const index = names.findIndex((n) => /^\s*(Go to )?Agents\b/i.test(n));
        for (let i = 0; i < Math.max(0, index); i += 1)
          await page.keyboard.press("ArrowDown");
        await page.keyboard.press("Enter");
      },
      async check({ page }) {
        await expect(palette(page)).toHaveCount(0);
      },
    },
    {
      id: "help-open",
      from: "agents",
      to: "help",
      async run({ page }) {
        await page.locator("main h1").first().click();
        await page.keyboard.press("?");
      },
      async check({ page }) {
        const dialog = page.getByRole("dialog", { name: /shortcuts/i });
        // Focus lands on the dialog (it has nothing tabbable) and Tab must
        // not leave a modal layer.
        await expect(dialog).toBeFocused();
        await page.keyboard.press("Tab");
        await expect(dialog).toBeFocused();
      },
    },
    {
      id: "help-escape",
      from: "help",
      to: "agents",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page }) {
        await expect(page.getByRole("dialog")).toHaveCount(0);
      },
    },
  ],
};
