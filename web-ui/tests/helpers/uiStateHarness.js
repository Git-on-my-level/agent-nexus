/**
 * Playwright half of the UI state & transition matrix (`pnpm test:ui-states`).
 *
 * `defineStateMatrix(test, view, drivers)` turns one catalog view
 * (`tests/ui-states/catalog.js`) into tests: the pure planner splits the view
 * into walks that take every transition, and each walk runs at each matrix
 * viewport on a fresh page. After every entry and transition it
 *   1. asserts the target state through the view's state driver,
 *   2. checks the cross-cutting invariants: no `console.error`, `pageerror`,
 *      unhandled rejection or unexpected 404; no horizontal overflow or other
 *      layout-audit violation; no `aria-busy` region stuck after settling;
 *      and, after a `closes` transition, focus back on a real control.
 *
 * Drivers are `{ setup, enter, states, transitions }`, keyed by catalog
 * state id and `from>to`. A catalog entry without a driver (or a driver
 * without a catalog entry) fails at collection time, so the catalog and the
 * browser suite cannot drift apart.
 */

import { expect } from "@playwright/test";

import { MATRIX_VIEWPORTS, UI_STATE_CATALOG } from "../ui-states/catalog.js";
import {
  describeWalk,
  entryStates,
  planWalks,
  transitionKey,
} from "../ui-states/matrix.js";
import { expectCleanLayout } from "./layoutAudit.js";

/** Console noise that is the browser reporting a response we chose to fail. */
const RESOURCE_ERROR = /^Failed to load resource: the server responded/;

/**
 * Records every console error, uncaught error, unhandled rejection and 404
 * from the moment it is installed.
 *
 * @param {import("@playwright/test").Page} page
 */
export async function installGuards(page) {
  const problems = [];
  const allowed404 = new Set();
  await page.addInitScript(() => {
    window.addEventListener("unhandledrejection", (event) => {
      const reason = event.reason;
      console.error(
        `unhandledrejection: ${reason?.stack || reason?.message || String(reason)}`,
      );
    });
  });
  page.on("console", (message) => {
    const text = message.text();
    if (message.type() === "error" && !RESOURCE_ERROR.test(text))
      problems.push(`console.error: ${text.slice(0, 400)}`);
    // Svelte reports runtime ownership / a11y / state misuse as warnings.
    if (
      message.type() === "warning" &&
      /^\[svelte\]|svelte\.dev\/e\//.test(text)
    )
      problems.push(`svelte warning: ${text.slice(0, 400)}`);
  });
  page.on("pageerror", (error) =>
    problems.push(`pageerror: ${error.stack || error.message}`.slice(0, 600)),
  );
  page.on("response", (response) => {
    if (response.status() !== 404) return;
    const url = new URL(response.url());
    if (/\.(js|css|svg|png|ico|woff2?|map)$/.test(url.pathname)) return;
    if (allowed404.has(decodeURIComponent(url.pathname))) return;
    problems.push(`404 ${response.request().method()} ${url.pathname}`);
  });
  return {
    problems,
    allow404(pathname) {
      allowed404.add(decodeURIComponent(pathname));
    },
    /** Fails (softly) with everything recorded since the last check. */
    check(label) {
      const found = problems.splice(0);
      expect.soft(found, `Runtime problems in state "${label}"`).toEqual([]);
    },
  };
}

/**
 * The cross-cutting invariants, checked after every state.
 *
 * @param {import("@playwright/test").Page} page
 * @param {string} label
 * @param {{ kind: string, closes?: boolean, audit?: object }} options
 */
export async function expectStateInvariants(page, label, options) {
  const overflow = await page.evaluate(() => {
    const doc = document.documentElement;
    return { scroll: doc.scrollWidth, client: doc.clientWidth };
  });
  expect
    .soft(
      overflow.scroll,
      `Horizontal overflow in "${label}" (${overflow.scroll} > ${overflow.client})`,
    )
    .toBeLessThanOrEqual(overflow.client);

  if (!["loading", "in-flight"].includes(options.kind)) {
    // A settled state has no region still announcing it is busy.
    await expect
      .poll(
        () =>
          page.evaluate(() =>
            [...document.querySelectorAll('[aria-busy="true"]')]
              .filter((el) => el.getClientRects().length > 0)
              .map((el) => el.getAttribute("aria-label") || el.className)
              .slice(0, 3),
          ),
        { message: `Stuck aria-busy region in "${label}"`, timeout: 8_000 },
      )
      .toEqual([]);
  }

  if (options.closes) {
    // Dismissing an overlay hands focus back to a control, never to <body>.
    const focused = await page.evaluate(() => {
      const el = document.activeElement;
      return el && el !== document.body ? el.tagName : "BODY";
    });
    expect
      .soft(focused, `Focus lost after closing in "${label}"`)
      .not.toBe("BODY");
    expect
      .soft(
        await page.locator('[aria-modal="true"]:visible').count(),
        `Modal still open after closing in "${label}"`,
      )
      .toBe(0);
  }

  await expectCleanLayout(page, label, options.audit ?? {});
}

/**
 * @typedef {{
 *   setup: (page: import("@playwright/test").Page, guards: any) => Promise<any>,
 *   enter: Record<string, (page: import("@playwright/test").Page, ctx: any) => Promise<void>>,
 *   states: Record<string, (page: import("@playwright/test").Page, ctx: any) => Promise<void>>,
 *   transitions: Record<string, (page: import("@playwright/test").Page, ctx: any) => Promise<void>>,
 *   audit?: object,
 *   allow404?: string[],
 * }} Drivers
 */

/** Catalog ↔ driver drift, as readable lines. */
export function driverGaps(viewName, drivers) {
  const view = UI_STATE_CATALOG[viewName];
  const gaps = [];
  const want = {
    enter: entryStates(view),
    states: Object.keys(view.states),
    transitions: view.transitions.map(transitionKey),
  };
  for (const [kind, keys] of Object.entries(want)) {
    const have = Object.keys(drivers[kind] ?? {});
    for (const key of keys)
      if (!have.includes(key))
        gaps.push(`${viewName}: no ${kind} driver ${key}`);
    for (const key of have)
      if (!keys.includes(key))
        gaps.push(`${viewName}: ${kind} driver ${key} is not in the catalog`);
  }
  return gaps;
}

/**
 * @param {import("@playwright/test").TestType<any, any>} test
 * @param {string} viewName
 * @param {Drivers} drivers
 * @param {{ maxSteps?: number }} [options]
 */
export function defineStateMatrix(test, viewName, drivers, options = {}) {
  const view = UI_STATE_CATALOG[viewName];
  const gaps = driverGaps(viewName, drivers);
  if (gaps.length) throw new Error(gaps.join("\n"));
  const walks = planWalks(view, { maxSteps: options.maxSteps ?? 12 });

  for (const viewport of MATRIX_VIEWPORTS) {
    test.describe(`${viewName} states @ ${viewport.width}x${viewport.height}`, () => {
      test.use({
        viewport: { width: viewport.width, height: viewport.height },
      });
      walks.forEach((walk, index) => {
        test(`walk ${index + 1}: ${describeWalk(walk)}`, async ({ page }) => {
          test.setTimeout(60_000 + walk.steps.length * 15_000);
          const guards = await installGuards(page);
          for (const path of drivers.allow404 ?? []) guards.allow404(path);
          const ctx = {
            ...(await drivers.setup(page, guards)),
            guards,
            viewport,
          };

          const visit = async (state, label, closes = false) => {
            await test.step(`state ${state}`, async () => {
              await drivers.states[state](page, ctx);
              await expectStateInvariants(page, label, {
                kind: view.states[state].kind,
                closes,
                audit: drivers.audit,
              });
              guards.check(label);
            });
          };

          await test.step(`enter ${walk.entry}`, () =>
            drivers.enter[walk.entry](page, ctx));
          await visit(walk.entry, `${viewName}:${walk.entry}`);
          for (const step of walk.steps) {
            const key = transitionKey(step);
            await test.step(`${key} (${step.via})`, () =>
              drivers.transitions[key](page, ctx));
            await visit(step.to, `${viewName}:${key}`, Boolean(step.closes));
          }
        });
      });
    });
  }
}

/** A promise the test resolves by hand, for holding a response in flight. */
export function deferred() {
  let resolve;
  const promise = new Promise((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

/** Workspace-relative route for the default local workspace. */
export const WS = "/o/local/w/local";

/**
 * Answers the shell's background reads that the shared workspace mock leaves
 * unmocked, so the 404 guard only reports what a view itself got wrong.
 * Registered after `installWorkspaceApi`, so these handlers win.
 *
 * @param {import("@playwright/test").Page} page
 */
export async function installShellReads(page) {
  const json = (route, body) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  const exact = (pathname, body) =>
    page.route(
      (url) => url.pathname === pathname,
      (route) => json(route, typeof body === "function" ? body() : body),
    );
  await exact("/auth/access-requests", { requests: [], next_cursor: "" });
  await exact("/auth/hosts/enrollments/pending", { enrollments: [] });
  await exact("/auth/hosts/enrollment-tokens", { tokens: [] });
  await exact("/workspace/dashboard/reports", { reports: [] });
  await exact("/workspace/dashboard/pins", { pins: [] });
  await exact("/rulings", { rulings: [] });
}
