/**
 * Agents state & transition catalog: the roster (state groups, quiet fold,
 * same-name agents on two machines), filter / no-match, Active vs All,
 * machine filter, shortcuts dialog, loading / error / retry / empty, and the
 * agent page (open, unknown agent, failed read + retry, back to roster).
 */

import { expect } from "@playwright/test";

import { waitForAppReady } from "../../helpers/pageReady.js";
import {
  deferred,
  installWorkspaceApi,
} from "../../helpers/workspaceApiMock.js";
import { AGENTS_PATH, installAgentsApi } from "../fixtures/agents.js";

const roster = (page) => page.locator("[data-agents-roster]");
const row = (page, handle) => page.locator(`[data-agent-row="${handle}"]`);
const filter = (page) => page.getByRole("searchbox", { name: "Filter agents" });
const detailHeading = (page, name) =>
  page.locator("[data-agent-header]").getByRole("heading", { name });

/** Page-level shortcuts ignore keys typed into a field: start from none. */
async function blurActive(page) {
  await page.evaluate(() => document.activeElement?.blur?.());
}

export default {
  id: "agents",
  title: "Agents",
  initial: "roster",
  async setup(ctx) {
    ctx.api = await installAgentsApi(ctx.page, installWorkspaceApi);
    await ctx.page.goto(AGENTS_PATH);
    await waitForAppReady(ctx.page);
  },
  states: {
    roster: {
      label: "Roster grouped by state",
      async check({ page }) {
        await expect(roster(page)).toBeVisible();
        await expect(page.locator("[data-agent-summary]")).toContainText(
          "1 waiting on you",
        );
      },
    },
    filtered: {
      label: "Roster filtered by text",
      async check({ page }) {
        await expect(row(page, "codex.build-node-01")).toBeVisible();
        await expect(row(page, "claude.build-node-01")).toHaveCount(0);
      },
    },
    noMatch: {
      label: "Filter with no matches",
      async check({ page }) {
        await expect(roster(page)).toContainText(
          "No agents match this filter.",
        );
      },
    },
    all: {
      label: "All view lists quiet agents unfolded",
      async check({ page }) {
        await expect(row(page, "packager.alex-notebook-pro")).toBeVisible();
      },
    },
    machine: {
      label: "Roster filtered to one machine",
      async check({ page }) {
        await expect(
          page.locator("[data-agents-machine-filter]"),
        ).toBeVisible();
        await expect(row(page, "claude.alex-notebook-pro")).toHaveCount(0);
        await expect(row(page, "claude.build-node-01")).toBeVisible();
      },
    },
    help: {
      label: "Shortcuts dialog",
      async check({ page }) {
        await expect(
          page.getByRole("dialog", { name: "Agents shortcuts" }),
        ).toBeVisible();
      },
    },
    failed: {
      label: "Roster failed to load",
      async check({ page }) {
        await expect(page.getByText("Agents did not load")).toBeVisible();
      },
    },
    empty: {
      label: "No agents connected",
      async check({ page }) {
        await expect(page.locator("[data-agents-empty]")).toBeVisible();
      },
    },
    detail: {
      label: "Agent page",
      async check({ page }) {
        await expect(detailHeading(page, "claude")).toBeVisible();
        await expect(page.locator("[data-agent-header] .pg-tag")).toContainText(
          /build-node/,
        );
      },
    },
    unknown: {
      label: "Unknown agent",
      async check({ page }) {
        await expect(
          page.getByRole("heading", {
            name: "No agent named nobody.build-node-01",
          }),
        ).toBeVisible();
      },
    },
    detailFailed: {
      label: "Agent page: history read failed",
      async check({ page }) {
        // The roster still names the agent, so the page renders and says
        // that its history is missing rather than showing empty sections.
        await expect(detailHeading(page, "claude")).toBeVisible();
        await expect(page.locator("[data-agent-detail-error]")).toContainText(
          "did not load",
        );
      },
    },
  },
  transitions: [
    {
      // Same name on two machines: each row names its machine, distinctly.
      id: "same-name-rows-disambiguated",
      from: "roster",
      to: "roster",
      async run() {},
      async check({ page }) {
        const hosts = [];
        for (const handle of [
          "claude.alex-notebook-pro",
          "claude.build-node-01",
        ]) {
          const tag = row(page, handle).locator(".pg-tag").first();
          await expect(tag).toBeVisible();
          hosts.push((await tag.innerText()).trim());
        }
        expect(new Set(hosts).size, JSON.stringify(hosts)).toBe(2);
      },
    },
    {
      id: "slash-filter",
      from: "roster",
      to: "filtered",
      async run({ page }) {
        await blurActive(page);
        await page.keyboard.press("/");
        await expect(filter(page)).toBeFocused();
        await page.keyboard.type("codex");
      },
    },
    {
      id: "filter-no-match",
      from: "filtered",
      to: "noMatch",
      async run({ page }) {
        await filter(page).fill("zz-no-such-agent");
      },
    },
    {
      id: "escape-clears-filter",
      from: ["filtered", "noMatch"],
      to: "roster",
      async run({ page }) {
        await filter(page).press("Escape");
      },
      async check({ page }) {
        await expect(filter(page)).toHaveValue("");
        await expect(filter(page)).toBeFocused();
      },
    },
    {
      id: "view-all",
      from: "roster",
      to: "all",
      async run({ page }) {
        await page.getByRole("button", { name: /^All \d+/ }).click();
      },
      async check({ page }) {
        await expect(
          page.getByRole("button", { name: /^All \d+/ }),
        ).toHaveAttribute("aria-pressed", "true");
      },
    },
    {
      id: "view-active",
      from: "all",
      to: "roster",
      async run({ page }) {
        await page.getByRole("button", { name: /^Active \d+/ }).click();
      },
    },
    {
      id: "pick-machine",
      from: "roster",
      to: "machine",
      async run({ page }) {
        await page
          .locator('[data-host-bridge="host_build"]')
          .getByRole("button")
          .click();
      },
    },
    {
      id: "clear-machine",
      from: "machine",
      to: "roster",
      async run({ page }) {
        await page
          .getByRole("button", { name: "Clear machine filter" })
          .click();
      },
      async check({ page }) {
        await expect(page.locator("[data-agents-machine-filter]")).toHaveCount(
          0,
        );
      },
    },
    {
      id: "help-open",
      from: "roster",
      to: "help",
      async run({ page }) {
        await blurActive(page);
        await page.keyboard.press("?");
      },
    },
    {
      id: "help-escape",
      from: "help",
      to: "roster",
      async run({ page }) {
        await page.keyboard.press("Escape");
      },
      async check({ page }) {
        await expect(page.getByRole("dialog")).toHaveCount(0);
      },
    },
    {
      id: "keyboard-open-agent",
      from: "roster",
      to: "detail",
      async run({ page }) {
        await blurActive(page);
        // Waiting leads, then Working: the second row is the build-node claude.
        await page.keyboard.press("j");
        await page.keyboard.press("j");
        await expect(row(page, "claude.build-node-01")).toHaveAttribute(
          "aria-current",
          "true",
        );
        await page.keyboard.press("Enter");
      },
      async check({ page }) {
        await expect(page).toHaveURL(/\/agents\/claude\.build-node-01$/);
      },
    },
    {
      id: "breadcrumb-back",
      from: "detail",
      to: "roster",
      async run({ page }) {
        await page
          .getByRole("navigation", { name: "Breadcrumb" })
          .getByRole("link", { name: "Agents" })
          .click();
      },
    },
    {
      id: "unknown-agent",
      from: "roster",
      to: "unknown",
      async run({ page }) {
        await page.goto(`${AGENTS_PATH}/nobody.build-node-01`);
      },
    },
    {
      id: "unknown-back",
      from: "unknown",
      to: "roster",
      async run({ page }) {
        await page.getByRole("link", { name: "Back to Agents" }).click();
      },
    },
    {
      id: "detail-fails",
      from: "roster",
      to: "detailFailed",
      async run({ page, api }) {
        api.fail.detail = "agent read unavailable";
        await page.goto(`${AGENTS_PATH}/claude.build-node-01`);
      },
    },
    {
      id: "detail-retry",
      from: "detailFailed",
      to: "detail",
      async run({ page, api }) {
        delete api.fail.detail;
        await page
          .locator("[data-agent-detail-error]")
          .getByRole("button", { name: "Retry" })
          .click();
      },
      async check({ page }) {
        await expect(page.locator("[data-agent-detail-error]")).toHaveCount(0);
      },
    },
    {
      id: "roster-fails",
      from: "roster",
      to: "failed",
      async run({ page, api }) {
        api.fail.roster = "roster backend unavailable";
        await page.reload();
      },
    },
    {
      id: "roster-retry",
      from: "failed",
      to: "roster",
      async run({ page, api }) {
        delete api.fail.roster;
        await page.getByRole("button", { name: /Retry|Try again/ }).click();
      },
      async check({ page }) {
        await expect(page.getByText("Agents did not load")).toHaveCount(0);
      },
    },
    {
      // A held roster read shows the skeleton and reports busy, then the
      // rows replace it.
      id: "cold-load-skeleton",
      from: "roster",
      to: "roster",
      async run({ page, api }) {
        const gate = deferred();
        api.hold.roster = gate;
        await page.reload();
        await expect(page.locator('[aria-busy="true"]').first()).toBeVisible();
        delete api.hold.roster;
        gate.resolve();
      },
    },
    {
      id: "roster-empty",
      from: "roster",
      to: "empty",
      async run({ page, api }) {
        api.roster = [];
        await page.reload();
      },
    },
  ],
};
