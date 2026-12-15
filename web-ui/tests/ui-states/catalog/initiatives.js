/**
 * Initiatives state & transition catalog: table and placement board,
 * filters and search, cold-load failure + retry, empty workspace, keyboard
 * moves (notice, undo, evidence form, rejected evidence), the shortcuts
 * dialog, the initiative detail (load, error + retry, not found, stale
 * switch) and the New initiative form.
 */

import { expect } from "@playwright/test";

import {
  deferred,
  installWorkspaceApi,
} from "../../helpers/workspaceApiMock.js";
import { waitForAppReady } from "../../helpers/pageReady.js";
import {
  INITIATIVES_PATH,
  detailPath,
  initiativesSeed,
  installInitiativesApi,
} from "../fixtures/initiatives.js";

const table = (page) => page.getByRole("region", { name: "Initiative table" });
const board = (page) =>
  page.getByRole("region", { name: "Initiatives grouped by phase" });
const notice = (page) => page.locator("[data-work-move-notice]");
const detailHeading = (page, title) =>
  page.getByRole("heading", { level: 1, name: title });
const search = (page) =>
  page.getByRole("searchbox", { name: "Search initiatives" });

async function focusCard(page, ref) {
  await page
    .locator(`[data-work-ref="${ref}"][tabindex="0"]`)
    .evaluate((el) => el.focus());
}

async function openList(page, query = "") {
  await page.goto(`${INITIATIVES_PATH}${query}`);
  await waitForAppReady(page);
}

export default {
  id: "initiatives",
  title: "Initiatives",
  initial: "table",
  async setup(ctx) {
    ctx.api = await installInitiativesApi(ctx.page, installWorkspaceApi);
    await openList(ctx.page);
  },
  states: {
    table: {
      label: "Table of initiatives",
      async check({ page }) {
        await expect(
          table(page).getByRole("link", { name: "Ship the calibration fix" }),
        ).toBeVisible();
      },
    },
    board: {
      label: "Placement board",
      async check({ page }) {
        await expect(board(page)).toBeVisible();
        await expect(
          page.locator('[data-work-ref="card:calibration"]').first(),
        ).toBeVisible();
      },
    },
    moved: {
      label: "Board with a move notice",
      async check({ page }) {
        await expect(notice(page)).toBeVisible();
      },
    },
    evidence: {
      label: "Done needs evidence form",
      async check({ page }) {
        await expect(page.getByLabel(/needs evidence/)).toBeVisible();
      },
    },
    shortcuts: {
      label: "Keyboard shortcuts dialog",
      async check({ page }) {
        await expect(
          page.getByRole("dialog", { name: "Keyboard shortcuts" }),
        ).toBeVisible();
      },
    },
    filters: {
      label: "Filters panel open",
      async check({ page }) {
        await expect(page.getByTestId("tasks-filter-panel")).toBeVisible();
      },
    },
    noMatch: {
      label: "No matching initiatives",
      async check({ page }) {
        await expect(page.getByText("No matching initiatives")).toBeVisible();
      },
    },
    listError: {
      label: "List failed to load",
      async check({ page }) {
        await expect(
          page.getByText("Initiatives could not be refreshed"),
        ).toBeVisible();
      },
    },
    empty: {
      label: "Nothing tracked yet",
      async check({ page }) {
        await expect(page.getByText("Nothing tracked yet")).toBeVisible();
      },
    },
    detail: {
      label: "Initiative detail",
      async check({ page }) {
        await expect(
          detailHeading(page, "Ship the calibration fix"),
        ).toBeVisible();
      },
    },
    detailError: {
      label: "Initiative detail failed",
      async check({ page }) {
        await expect(page.getByText("Initiative unavailable")).toBeVisible();
      },
    },
    notFound: {
      label: "Initiative not found",
      async check({ page }) {
        await expect(page.getByText(/Initiative not found/)).toBeVisible();
      },
    },
    newForm: {
      label: "New initiative form",
      async check({ page }) {
        await expect(page.getByLabel("Outcome")).toBeVisible();
      },
    },
  },
  transitions: [
    {
      id: "toggle-board",
      from: "table",
      to: "board",
      async run({ page }) {
        await page
          .getByRole("navigation", { name: "Initiative view" })
          .getByRole("link", { name: "By placement" })
          .click();
      },
      async check({ page }) {
        await expect(page).toHaveURL(/view=board/);
      },
    },
    {
      id: "toggle-table",
      from: "board",
      to: "table",
      async run({ page }) {
        await page
          .getByRole("navigation", { name: "Initiative view" })
          .getByRole("link", { name: "Table" })
          .click();
      },
      async check({ page }) {
        await expect(
          page
            .getByRole("navigation", { name: "Initiative view" })
            .getByRole("link", { name: "Table" }),
        ).toHaveAttribute("aria-current", "page");
      },
    },
    {
      id: "keyboard-move",
      from: "board",
      to: "moved",
      async run({ page }) {
        await focusCard(page, "card:calibration");
        await page.keyboard.press("ArrowRight");
      },
      async check({ page, api }) {
        await expect(
          notice(page).getByRole("button", { name: "Undo" }),
        ).toBeVisible();
        expect(api.work.find((w) => w.ref === "card:calibration").phase).toBe(
          "review",
        );
      },
    },
    {
      id: "undo-move",
      from: "moved",
      to: "board",
      async run({ page }) {
        await notice(page).getByRole("button", { name: "Undo" }).click();
      },
      async check({ api }) {
        await expect
          .poll(() => api.work.find((w) => w.ref === "card:calibration").phase)
          .toBe("in_progress");
      },
    },
    {
      id: "dismiss-notice",
      from: "moved",
      to: "board",
      async run({ page }) {
        await notice(page).getByRole("button", { name: "Dismiss" }).click();
      },
      async check({ page }) {
        await expect(notice(page)).toHaveCount(0);
      },
    },
    {
      id: "move-to-done-needs-evidence",
      from: "board",
      to: "evidence",
      async run({ page }) {
        await focusCard(page, "card:sweep");
        await page.keyboard.press("ArrowRight");
      },
    },
    {
      // Core rejects the evidence ref: the typed value stays and a retry
      // succeeds once Core accepts it.
      id: "evidence-rejected-then-retry",
      from: "evidence",
      to: "moved",
      async run({ page, api }) {
        api.fail.moveCard = {
          status: 422,
          code: "invalid_argument",
          message: 'missing or trashed resolution ref "artifact:missing"',
        };
        await page.getByLabel(/needs evidence/).fill("artifact:missing");
        await page.getByRole("button", { name: "Mark done" }).click();
        await expect(
          page.locator('[data-mutation-state="attention"]'),
        ).toBeVisible();
        await expect(page.getByLabel(/needs evidence/)).toHaveValue(
          "artifact:missing",
        );
        delete api.fail.moveCard;
        await page
          .getByRole("button", { name: "Retry send", exact: true })
          .click();
      },
      async check({ page }) {
        await expect(page.getByLabel(/needs evidence/)).toHaveCount(0);
      },
    },
    {
      id: "shortcuts-open",
      from: "board",
      to: "shortcuts",
      async run({ page, data }) {
        await focusCard(page, "card:docs");
        data.opener = page.locator('[data-work-ref="card:docs"][tabindex="0"]');
        await page.keyboard.press("?");
      },
    },
    {
      id: "shortcuts-escape-restores-focus",
      from: "shortcuts",
      to: "board",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page, data }) {
        await expect(page.getByRole("dialog")).toHaveCount(0);
        await expect(data.opener).toBeFocused();
      },
    },
    {
      id: "open-filters",
      from: "table",
      to: "filters",
      async run({ page }) {
        await page.getByTestId("tasks-filters-toggle").click();
      },
    },
    {
      id: "filter-status-no-match",
      from: "filters",
      to: "noMatch",
      async run({ page }) {
        await page
          .getByLabel("Status", { exact: true })
          .selectOption("cancelled");
      },
      async check({ page }) {
        await expect(page).toHaveURL(/phase=cancelled/);
      },
    },
    {
      id: "clear-filters",
      from: "noMatch",
      to: "table",
      async run({ page }) {
        await page.getByRole("link", { name: "Clear filters" }).click();
      },
      async check({ page }) {
        await expect(page).not.toHaveURL(/phase=/);
      },
    },
    {
      id: "search-no-match",
      from: "table",
      to: "noMatch",
      async run({ page }) {
        await search(page).fill("zz-no-such-initiative");
        await search(page).press("Enter");
      },
    },
    {
      id: "search-match",
      from: "table",
      to: "table",
      async run({ page }) {
        await search(page).fill("calibration");
        await search(page).press("Enter");
      },
      async check({ page }) {
        await expect(table(page).locator("[data-work-ref]")).toHaveCount(1);
        await search(page).fill("");
        await search(page).press("Enter");
        await expect(table(page).locator("[data-work-ref]")).not.toHaveCount(1);
      },
    },
    {
      id: "cold-load-fails",
      from: "table",
      to: "listError",
      async run({ page, api }) {
        api.fail.work = { status: 500, message: "core unavailable" };
        // A fresh page so no cached rows are restored.
        await page.evaluate(() => sessionStorage.clear());
        await openList(page, "?view=table&fresh=1");
      },
    },
    {
      id: "retry-recovers",
      from: "listError",
      to: "table",
      async run({ page, api }) {
        delete api.fail.work;
        await page.getByRole("button", { name: "Retry", exact: true }).click();
      },
      async check({ page }) {
        await expect(
          page.getByText("Initiatives could not be refreshed"),
        ).toHaveCount(0);
      },
    },
    {
      id: "empty-workspace",
      from: "table",
      to: "empty",
      async run({ page, api }) {
        api.work = [];
        await page.evaluate(() => sessionStorage.clear());
        await openList(page, "?view=table&fresh=2");
      },
    },
    {
      id: "empty-create-link",
      from: "empty",
      to: "newForm",
      async run({ page, api }) {
        api.work = initiativesSeed();
        await page.getByRole("link", { name: "Create initiative" }).click();
      },
    },
    {
      id: "new-form-cancel",
      from: "newForm",
      to: "table",
      async run({ page }) {
        await page.getByRole("link", { name: "Cancel", exact: true }).click();
      },
    },
    {
      id: "new-button",
      from: "table",
      to: "newForm",
      async run({ page }) {
        await page.getByRole("link", { name: "New initiative" }).click();
      },
    },
    {
      id: "new-form-validation",
      from: "newForm",
      to: "newForm",
      async run({ page }) {
        const create = page.getByRole("button", { name: "Create initiative" });
        const hint = page.locator("[data-new-initiative-missing]");
        // Nothing can be sent until the required fields are written, and the
        // disabled button says which ones.
        await expect(create).toBeDisabled();
        await expect(hint).toHaveText(
          "Add an outcome, acceptance criteria and a group to create.",
        );
        await page.getByLabel("Outcome").fill("Keep the sweep green");
        await page
          .getByLabel("Acceptance criteria")
          .fill("Seven green nights in a row");
        await expect(hint).toHaveText("Add a group to create.");
        await page
          .getByRole("combobox", { name: "Group", exact: true })
          .selectOption({ label: "Platform" });
        await expect(hint).toHaveCount(0);
        await expect(create).toBeEnabled();
      },
      async check({ api }) {
        expect(api.calls.filter((c) => c.name === "createWork")).toHaveLength(
          0,
        );
      },
    },
    {
      id: "open-detail",
      from: "table",
      to: "detail",
      async run({ page }) {
        await table(page)
          .getByRole("link", { name: "Ship the calibration fix" })
          .click();
      },
      async check({ page }) {
        await expect(page).toHaveURL(/initiatives\/card%3Acalibration/);
      },
    },
    {
      id: "detail-back",
      from: "detail",
      to: "table",
      async run({ page }) {
        await page.getByRole("link", { name: "← Initiatives" }).click();
      },
    },
    {
      // The first card's read is still in flight when the reader moves to
      // another card: its late answer must not replace the new one.
      id: "detail-stale-switch",
      from: "detail",
      to: "detail",
      async run({ page, api }) {
        const gate = deferred();
        api.hold["getWork:card:sweep"] = gate;
        // Follow the "blocks" link to the other card (held), then go back.
        await page
          .locator("[data-initiative-linked]")
          .getByRole("link")
          .first()
          .click();
        await expect(page).toHaveURL(/card%3Asweep|card:sweep/);
        await page.goBack();
        await expect(
          detailHeading(page, "Ship the calibration fix"),
        ).toBeVisible();
        delete api.hold["getWork:card:sweep"];
        gate.resolve();
        await page.waitForTimeout(300);
      },
      async check({ page }) {
        await expect(
          detailHeading(page, "Nightly sweep hardening"),
        ).toHaveCount(0);
      },
    },
    {
      id: "detail-fails",
      from: "detail",
      to: "detailError",
      async run({ page, api }) {
        api.fail["getWork:card:calibration"] = {
          status: 500,
          message: "core unavailable",
        };
        await page.goto(detailPath("card:calibration"));
      },
    },
    {
      id: "detail-retry",
      from: "detailError",
      to: "detail",
      async run({ page, api }) {
        delete api.fail["getWork:card:calibration"];
        await page.getByRole("button", { name: "Retry", exact: true }).click();
      },
      async check({ page }) {
        await expect(page.getByText("Initiative unavailable")).toHaveCount(0);
      },
    },
    {
      id: "detail-not-found",
      from: "detail",
      to: "notFound",
      async run({ page, api }) {
        api.fail["getWork:card:missing"] = { status: 404, code: "not_found" };
        await page.goto(detailPath("card:missing"));
      },
      async check({ page }) {
        await expect(page.getByRole("button", { name: "Retry" })).toHaveCount(
          0,
        );
      },
    },
    {
      id: "not-found-back",
      from: "notFound",
      to: "table",
      async run({ page }) {
        // The shared Button renders an href as <a role="button">.
        await page.getByRole("button", { name: "Back to initiatives" }).click();
      },
    },
  ],
};
