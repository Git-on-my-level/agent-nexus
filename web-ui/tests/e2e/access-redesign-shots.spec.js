import { mkdir } from "node:fs/promises";
import path from "node:path";

import { expect, test } from "@playwright/test";

import { nextPaint, waitForAppReady } from "../helpers/pageReady.js";
import {
  buildOmiAccessFixture,
  installOmiAccessApi,
} from "./helpers/access-omi-fixture.js";

/**
 * Access at omi scale, photographed at phone and laptop widths.
 *
 * `ACCESS_SHOTS_DIR` chooses where PNGs land (default: this test's output
 * directory, which is gitignored); `ACCESS_SHOTS_PHASE` prefixes nothing and
 * exists only so a before/after pair can be written to two folders.
 */

const ACCESS_PATH = "/o/local/w/local/access";
const SIZES = [
  { label: "390", width: 390, height: 844 },
  { label: "1280", width: 1280, height: 900 },
];
const THEMES = ["dark", "light"];

async function shoot(page, testInfo, name, options = {}) {
  const dir = process.env.ACCESS_SHOTS_DIR || testInfo.outputPath("shots");
  await mkdir(dir, { recursive: true });
  await nextPaint(page);
  await page.screenshot({
    path: path.join(dir, `${name}.png`),
    animations: "disabled",
    ...options,
  });
}

/**
 * The shell scrolls inside `.shell-main-scroll`, so `fullPage` would capture
 * one viewport. Grow the viewport to the content instead (capped).
 */
async function shootFull(page, testInfo, name, size) {
  const height = await page.evaluate(
    () => document.querySelector(".shell-main-scroll")?.scrollHeight ?? 0,
  );
  await page.setViewportSize({
    width: size.width,
    height: Math.max(size.height, Math.min(height + 40, 14_000)),
  });
  // Bridge badges read their status once they scroll into view; photograph
  // the answer, not the "Checking bridge…" placeholder.
  await expect(page.locator('[data-bridge-state="loading"]'))
    .toHaveCount(0, { timeout: 15_000 })
    .catch(() => {});
  await shoot(page, testInfo, name);
  await page.setViewportSize({ width: size.width, height: size.height });
}

async function openAccess(page) {
  const fixture = buildOmiAccessFixture();
  const api = await installOmiAccessApi(page, fixture);
  await page.goto(ACCESS_PATH);
  await expect(
    page.getByRole("heading", { name: "Access", exact: true }),
  ).toBeVisible({ timeout: 60_000 });
  await waitForAppReady(page);
  await expect(page.locator("[data-access-request]").first()).toBeVisible({
    timeout: 30_000,
  });
  await page.evaluate(() => document.fonts?.ready);
  return api;
}

for (const theme of THEMES) {
  for (const size of SIZES) {
    test.describe(`access at omi scale @ ${size.label} ${theme}`, () => {
      test.use({
        viewport: { width: size.width, height: size.height },
        colorScheme: theme,
      });

      test("overview", async ({ page }, testInfo) => {
        test.setTimeout(180_000);
        await openAccess(page);
        await shoot(page, testInfo, `overview-${size.label}-${theme}`);
        await shootFull(
          page,
          testInfo,
          `overview-full-${size.label}-${theme}`,
          size,
        );
      });

      test("request queue", async ({ page }, testInfo) => {
        test.setTimeout(180_000);
        await openAccess(page);
        const queue = page.locator("[data-pending-access]");
        // The access.admin request, with its confirmation open.
        const admin = page.locator(
          '[data-access-request="areq-omi-release-bot"]',
        );
        await admin.getByRole("button", { name: "Approve…" }).click();
        await expect(
          admin.locator("[data-access-request-confirm]"),
        ).toBeVisible();
        await queue.scrollIntoViewIfNeeded();
        await shoot(page, testInfo, `requests-${size.label}-${theme}`);
      });

      test("admin confirmation", async ({ page }, testInfo) => {
        test.setTimeout(180_000);
        await openAccess(page);
        await page.getByRole("tab", { name: "Agents" }).click();
        await page
          .getByRole("main")
          .locator('[data-grant-open="grok-bot-pm.grok-bot-vm-52282403"]')
          .first()
          .click();
        const dialog = page.getByRole("dialog");
        await expect(dialog).toBeVisible();
        await dialog
          .locator('[data-grant-option="access.admin"] input')
          .check();
        await dialog.getByRole("button", { name: /^Save for/ }).click();
        await expect(dialog.locator("[data-admin-confirm]")).toBeVisible();
        await shoot(page, testInfo, `admin-confirm-${size.label}-${theme}`);
      });

      test("directory search", async ({ page }, testInfo) => {
        test.setTimeout(180_000);
        await openAccess(page);
        const main = page.getByRole("main");
        await main.getByRole("tab", { name: "Agents" }).click();
        await main.locator("[data-directory-search]").fill("omi-labeler");
        await main.locator('[data-directory-tab="idle"]').click();
        await main.locator("[data-agent-directory]").scrollIntoViewIfNeeded();
        await shoot(page, testInfo, `search-${size.label}-${theme}`);
      });

      test("grant panel", async ({ page }, testInfo) => {
        test.setTimeout(180_000);
        await openAccess(page);
        const main = page.getByRole("main");
        await main.getByRole("tab", { name: "Agents" }).click();
        const trigger = main.locator(
          '[data-grant-open="grok-bot-pm.grok-bot-vm-52282403"]',
        );
        if (await trigger.count()) {
          await trigger.first().click();
          const dialog = page.getByRole("dialog");
          await expect(dialog).toBeVisible();
          // The change David meant to make, staged so the diff shows.
          await dialog
            .locator('[data-grant-option="asks.triage"] input')
            .check();
          await expect(
            dialog.locator('[data-diff-added="asks.triage"]'),
          ).toBeVisible();
        } else {
          // The pre-redesign page: grok-bot-pm has no Permissions disclosure
          // at all (it is past the first principals page), so open the one
          // ck-omi-audit does have.
          let row = main.locator(
            '[data-host-agent="ck-omi-audit.omi-control-01"]',
          );
          if (!(await row.locator("details").count())) {
            row = main.locator("[data-host-agent]:has(details)").first();
          }
          await row.scrollIntoViewIfNeeded();
          await row.locator("details summary").first().click();
          await row.scrollIntoViewIfNeeded();
        }
        await shoot(page, testInfo, `grant-panel-${size.label}-${theme}`);
      });
    });
  }
}
