/**
 * Turns a catalog view (see `matrix.js`) into Playwright tests: one test per
 * planned segment per viewport. Every newly covered transition is followed by
 * the transition's own `check`, the target state's `check`, and the shared
 * invariants from `invariants.js`.
 *
 * Callback context (`ctx`) passed to `setup`, `run` and `check`:
 *   { page, viewport, api, log, expect, data }
 * `setup` assigns `ctx.api` (the mutable mock) and navigates; `data` is free
 * scratch space a transition can use to hand a locator or value to a check.
 */

import { expect, test } from "@playwright/test";

import { expectInvariants, watchPage } from "./invariants.js";
import { planWalk } from "./matrix.js";

/** The two widths the matrix guarantees: desktop and a narrow laptop. */
export const MATRIX_VIEWPORTS = [
  { name: "desktop", width: 1440, height: 900 },
  { name: "laptop", width: 1024, height: 700 },
];

function stepLabel(view, step) {
  return `${step.from} → ${step.transition.to} (${step.transition.id})`;
}

/**
 * @param {any} view catalog view
 * @param {{ viewports?: typeof MATRIX_VIEWPORTS, maxCovered?: number }} [options]
 */
export function defineMatrixTests(view, options = {}) {
  const viewports = options.viewports ?? view.viewports ?? MATRIX_VIEWPORTS;
  const { segments } = planWalk(view, { maxCovered: options.maxCovered });

  test.describe(`UI matrix › ${view.title}`, () => {
    for (const viewport of viewports) {
      segments.forEach((segment, index) => {
        const covered = segment
          .filter((s) => s.covers)
          .map((s) => s.transition.id);
        const title = `${viewport.name} #${index + 1}: ${covered.join(", ")}`;

        test(title, async ({ page }, testInfo) => {
          testInfo.setTimeout(90_000 + segment.length * 15_000);
          await page.setViewportSize({
            width: viewport.width,
            height: viewport.height,
          });
          // A missing element should fail its step quickly, not the test.
          page.setDefaultTimeout(15_000);
          const log = await watchPage(page);
          const ctx = { page, viewport, api: null, log, expect, data: {} };

          await test.step(`setup → ${view.initial}`, async () => {
            await view.setup(ctx);
            await view.states[view.initial].check?.(ctx);
            await expectInvariants(page, log, `${view.id}:${view.initial}`, {
              ...view.invariants,
              ...view.states[view.initial].invariants,
            });
          });

          for (const step of segment) {
            const { transition } = step;
            const target = view.states[transition.to];
            const label = stepLabel(view, step);
            await test.step(
              step.covers ? label : `(route) ${label}`,
              async () => {
                await transition.run(ctx);
                await transition.check?.(ctx);
                await target.check?.(ctx);
                if (step.covers) {
                  await expectInvariants(page, log, `${view.id}:${label}`, {
                    ...view.invariants,
                    ...target.invariants,
                    ...transition.invariants,
                  });
                }
              },
            );
          }

          if (log.unmocked.size) {
            testInfo.annotations.push({
              type: "unmocked-routes",
              description: [...log.unmocked].sort().join(", "),
            });
          }
        });
      });
    }
  });
}
