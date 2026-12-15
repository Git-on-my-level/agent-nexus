/**
 * Cross-cutting invariants the UI state matrix asserts after every state and
 * transition. Browser-side only; the pure planner lives in `matrix.js`.
 *
 *   - console:  no `console.error`, uncaught `pageerror`, or unhandled
 *               promise rejection since the previous check.
 *   - busy:     nothing visible stays `aria-busy="true"` (stuck spinner or
 *               skeleton) once the state settles.
 *   - overflow: no horizontal page scroll and no fixed layer off-screen
 *               (geometry from `layoutAudit.js`).
 *   - focus:    focus is never stranded inside an aria-hidden/inert subtree,
 *               on a detached node, or outside an open modal dialog.
 *   - a11y:     visible interactive controls have names and valid ARIA
 *               (focused axe-core rule set, fast enough to run per state).
 */

import AxeBuilder from "@axe-core/playwright";
import { expect } from "@playwright/test";

import { auditLayout, formatViolations } from "../helpers/layoutAudit.js";

/** Browser noise that is not an application error. */
const CONSOLE_NOISE = [
  // Deliberate 4xx/5xx from the mock in error states; the app must render an
  // error panel for them, which the state's own check asserts.
  /Failed to load resource: the server responded with a status of/,
  // Vite's dev client chatter.
  /\[vite\]/,
];

export const AXE_RULES = [
  "aria-allowed-attr",
  "aria-command-name",
  "aria-dialog-name",
  "aria-hidden-focus",
  "aria-input-field-name",
  "aria-required-attr",
  "aria-required-children",
  "aria-required-parent",
  "aria-roles",
  "aria-toggle-field-name",
  "aria-valid-attr",
  "aria-valid-attr-value",
  "button-name",
  "duplicate-id-aria",
  "label",
  "link-name",
  "nested-interactive",
  "select-name",
];

/**
 * Starts collecting console errors, page errors and unhandled rejections.
 * Call before the first navigation.
 *
 * @param {import("@playwright/test").Page} page
 */
export async function watchPage(page) {
  const log = { errors: [], unmocked: new Set() };
  page.on("console", (msg) => {
    if (msg.type() !== "error") return;
    const text = msg.text();
    if (CONSOLE_NOISE.some((re) => re.test(text))) return;
    log.errors.push(`console.error: ${text.slice(0, 400)}`);
  });
  page.on("pageerror", (error) => {
    log.errors.push(
      `pageerror: ${String(error?.stack ?? error).slice(0, 600)}`,
    );
  });
  page.on("response", async (response) => {
    if (response.status() !== 404) return;
    const type = response.headers()["content-type"] ?? "";
    if (!type.includes("application/json")) return;
    const body = await response.text().catch(() => "");
    if (body.includes("Unmocked route"))
      log.unmocked.add(new URL(response.url()).pathname);
  });
  await page.addInitScript(() => {
    window.addEventListener("unhandledrejection", (event) => {
      const reason = event.reason;
      console.error(
        `unhandledrejection: ${reason?.stack ?? reason?.message ?? String(reason)}`,
      );
    });
  });
  return log;
}

/** Settles transitions: two frames, then any finite animations. */
async function settle(page) {
  await page.evaluate(
    () =>
      new Promise((resolve) => {
        const animations = document
          .getAnimations()
          .filter((a) => a.effect?.getComputedTiming().iterations !== Infinity);
        Promise.race([
          Promise.allSettled(animations.map((a) => a.finished)),
          new Promise((r) => setTimeout(r, 400)),
        ]).then(() =>
          requestAnimationFrame(() => requestAnimationFrame(resolve)),
        );
      }),
  );
}

/** Visible elements still marked busy, described for a failure message. */
function busyElements() {
  const out = [];
  for (const el of document.querySelectorAll('[aria-busy="true"]')) {
    const rect = el.getBoundingClientRect();
    if (rect.width < 2 || rect.height < 2) continue;
    if (getComputedStyle(el).visibility === "hidden") continue;
    const label =
      el.getAttribute("aria-label") ||
      el.getAttribute("data-component") ||
      el.className ||
      el.tagName;
    out.push(`<${el.tagName.toLowerCase()}> ${String(label).slice(0, 60)}`);
  }
  return out;
}

/** Focus problems: stranded, hidden, or escaping an open modal. */
function focusProblems() {
  const problems = [];
  const active = document.activeElement;
  if (!active || active === document.body) return problems;
  if (!active.isConnected) problems.push("focus is on a detached node");
  const describe = (el) =>
    `<${el.tagName.toLowerCase()}${el.id ? `#${el.id}` : ""}${
      el.getAttribute("aria-label")
        ? ` aria-label="${el.getAttribute("aria-label")}"`
        : ""
    }> "${(el.textContent ?? "").trim().slice(0, 40)}"`;
  const hiddenHost = active.closest('[aria-hidden="true"], [inert]');
  if (hiddenHost)
    problems.push(
      `focus is inside an aria-hidden/inert subtree: ${describe(active)}`,
    );
  const style = getComputedStyle(active);
  const rect = active.getBoundingClientRect();
  if (
    style.visibility === "hidden" ||
    style.display === "none" ||
    (rect.width === 0 && rect.height === 0 && active.tagName !== "BODY")
  ) {
    // An invisible focused node leaves keyboard users with no visible ring.
    if (!active.closest("[data-ui-state-allow-hidden-focus]"))
      problems.push(`focus is on an invisible element: ${describe(active)}`);
  }
  const modals = [
    ...document.querySelectorAll(
      '[role="dialog"][aria-modal="true"], dialog[open]',
    ),
  ].filter((d) => {
    // A closed slide-over stays mounted, hidden and inert, off-screen.
    if (d.closest('[aria-hidden="true"], [inert]')) return false;
    const r = d.getBoundingClientRect();
    return (
      r.width > 0 &&
      r.height > 0 &&
      r.right > 0 &&
      r.left < innerWidth &&
      r.bottom > 0 &&
      r.top < innerHeight
    );
  });
  // A menu or listbox popped from inside the modal is part of its layer even
  // when it is portalled outside the dialog element.
  const inPopover = Boolean(active.closest('[role="menu"], [role="listbox"]'));
  if (modals.length && !inPopover && !modals.some((m) => m.contains(active))) {
    problems.push(
      `focus escaped the open modal ${modals.map(describe).join(", ")}: ${describe(active)}`,
    );
  }
  return problems;
}

/**
 * Asserts every invariant for the current state. Soft-asserts so one walk
 * reports every broken state instead of stopping at the first.
 *
 * @param {import("@playwright/test").Page} page
 * @param {{ errors: string[] }} log from `watchPage`
 * @param {string} label state or transition label for messages
 * @param {{
 *   allowBusy?: boolean,
 *   allowConsole?: RegExp[],
 *   layoutIgnore?: string[],
 *   axe?: boolean,
 *   axeExclude?: string[],
 * }} [options]
 */
export async function expectInvariants(page, log, label, options = {}) {
  await settle(page);

  // console / pageerror / unhandled rejection
  const allow = options.allowConsole ?? [];
  const errors = log.errors
    .splice(0)
    .filter((e) => !allow.some((re) => re.test(e)));
  expect.soft(errors, `[console] errors during "${label}"`).toEqual([]);

  // stuck loading
  if (!options.allowBusy) {
    await expect
      .poll(() => page.evaluate(busyElements), {
        message: `[busy] still loading after "${label}"`,
        timeout: 5_000,
      })
      .toEqual([]);
  }

  // overflow / off-screen layers
  const overflow = await page.evaluate(() => {
    const root = document.scrollingElement;
    return root.scrollWidth > root.clientWidth + 1
      ? [
          `document scrollWidth ${root.scrollWidth} > clientWidth ${root.clientWidth}`,
        ]
      : [];
  });
  expect
    .soft(overflow, `[overflow] horizontal scroll in "${label}"`)
    .toEqual([]);
  const { violations } = await auditLayout(page, {
    checks: ["page-overflow-x", "fixed-offscreen", "occluded-control"],
    ignore: options.layoutIgnore ?? [],
    settleMs: 0,
  });
  expect.soft(violations.length, formatViolations(label, violations)).toBe(0);

  // focus hygiene
  const focus = await page.evaluate(focusProblems);
  expect.soft(focus, `[focus] in "${label}"`).toEqual([]);

  // accessible names / ARIA validity
  if (options.axe !== false) {
    let builder = new AxeBuilder({ page }).withRules(AXE_RULES);
    for (const selector of options.axeExclude ?? [])
      builder = builder.exclude(selector);
    const result = await builder.analyze();
    const found = result.violations.map(
      (v) =>
        `${v.id}: ${v.help}\n${v.nodes
          .slice(0, 4)
          .map((n) => `      ${n.target.join(" ")} — ${n.html.slice(0, 140)}`)
          .join("\n")}`,
    );
    expect.soft(found, `[a11y] axe violations in "${label}"`).toEqual([]);
  }
}

/**
 * Asserts that pressing Escape closes whatever `isOpen` locates and returns
 * focus to `opener`.
 *
 * @param {import("@playwright/test").Page} page
 * @param {import("@playwright/test").Locator} isOpen
 * @param {import("@playwright/test").Locator} opener
 */
export async function expectEscapeRestoresFocus(page, isOpen, opener) {
  await page.keyboard.press("Escape");
  await expect(isOpen).toHaveCount(0);
  await expect(opener).toBeFocused();
}

/**
 * Holds `api.hold[name]` while `during` runs, then releases it. For
 * stale-response checks: start a slow read, move elsewhere, release, and the
 * old response must not paint over the new selection.
 */
export async function withHeld(api, name, during) {
  let release;
  api.hold[name] = { promise: new Promise((r) => (release = r)) };
  try {
    await during();
  } finally {
    delete api.hold[name];
    release();
  }
}
