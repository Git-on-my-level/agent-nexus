import { expect, test } from "@playwright/test";
import { expectCleanLayout } from "../helpers/layoutAudit.js";
import { mockupBrief, mockupUngrouped } from "../fixtures/watchMockupSeed.js";

/**
 * The Initiatives Lanes board against the approved mockups (`Board`,
 * `BoardPhone`), seeded with data shaped like theirs. Each test checks the elements the
 * mockup shows, at desktop and phone widths.
 *
 * `MOCKUP_SHOTS=<dir>` also writes the implementation screenshots used in
 * the PR's mockup-versus-implementation table.
 */
// Watch's old Lanes link, which lands on the Initiatives Lanes view.
const LANES = "/o/local/w/local/watch?view=lanes";
const NOW = "2026-10-24T12:00:00Z";

const json = (route, body, status = 200) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

async function setup(page, context, brief = mockupBrief(NOW)) {
  await page.clock.setFixedTime(new Date(NOW));
  await context.addInitScript(() => {
    localStorage.setItem("anx_ui_actor_id:local", "actor-reader");
    localStorage.setItem("workspaceTourSeen.local", "1");
  });
  await context.route(/\/actors(?:\?.*)?$/, (route) =>
    json(route, {
      actors: [
        { id: "actor-reader", display_name: "Reader", tags: ["human"] },
        { id: "actor-lead", display_name: "lead", tags: ["agent"] },
        { id: "actor-agents", display_name: "agents", tags: ["agent"] },
      ],
    }),
  );
  await context.route(
    /\/(?:stream\/(?:events|inbox)|inbox\/stream)(?:\?.*)?$/,
    (route) =>
      route.fulfill({
        status: 200,
        contentType: "text/event-stream",
        body: "",
      }),
  );
  await context.route(
    (url) => url.pathname === "/brief",
    (route) => json(route, brief),
  );
  await context.route(
    (url) => url.pathname === "/work/ungrouped",
    (route) => json(route, { work: mockupUngrouped(NOW), has_more: false }),
  );
  await context.route(
    (url) => url.pathname === "/workspace/dashboard/reports",
    (route) => json(route, { status: "ok", reports: [], has_more: false }),
  );
}

async function shot(page, name) {
  if (!process.env.MOCKUP_SHOTS) return;
  // The shell scrolls inside <main>; grow the window to the content so the
  // shot shows the whole page, then put it back.
  const size = page.viewportSize();
  const height = await page.evaluate(() =>
    Math.max(
      ...[...document.querySelectorAll("main, main *")]
        .filter((el) => el.scrollHeight > el.clientHeight + 1)
        .map((el) => el.scrollHeight + el.getBoundingClientRect().top),
      document.documentElement.scrollHeight,
    ),
  );
  await page.setViewportSize({ width: size.width, height: Math.ceil(height) });
  await page.screenshot({
    path: `${process.env.MOCKUP_SHOTS}/${name}.png`,
    fullPage: true,
  });
  await page.setViewportSize(size);
}

for (const [name, viewport] of [
  ["desktop", { width: 1440, height: 900 }],
  ["phone", { width: 390, height: 844 }],
]) {
  test.describe(name, () => {
    test.use({ viewport, hasTouch: name === "phone" });

    test(`the board reads like the Board mockup (${name})`, async ({
      page,
      context,
    }) => {
      await setup(page, context);
      await page.goto(LANES);
      const board = page.locator("[data-swimlane-board]");
      const capture = board.locator('[data-lane-ref="card:capture"]');
      await expect(capture).toBeVisible();
      // The subtitle is the outcome, as in the mockup.
      await expect(capture.locator("[data-lane-outcome]")).toHaveText(
        "every recording synced on the record lane · legacy queues gone · no silent loss · right speaker",
      );
      const smarter = board.locator('[data-lane-ref="card:smarter"]');
      await expect(smarter).toHaveAttribute("data-lane-proposed", "true");
      if (name === "desktop") {
        await expect(board.locator("[data-swimlane-summary]")).toHaveText(
          "6 initiatives + 1 proposed · 29 cards inside them · 1 loop listed below",
        );
        // A proposed lane is dashed and tagged.
        await expect(smarter.locator("[data-lane-proposed-tag]")).toHaveText(
          "proposed",
        );
        expect(
          await smarter
            .locator(":scope > div")
            .first()
            .evaluate((el) => getComputedStyle(el).outlineStyle),
        ).toBe("dashed");
        await expect(
          board.locator('[aria-label="Initiative lanes"] .lane-grid').first(),
        ).toContainText("Done this week");
        // Done this week: what entered Done in the last seven days.
        await expect(
          capture.locator(
            '[data-lane-column="done"] [data-work-ref="card:fail-loudly"]',
          ),
        ).toBeVisible();
        const marginDone = board.locator(
          '[data-lane-ref="card:margin"] [data-lane-column="done"]',
        );
        await expect(marginDone.locator("[data-work-ref]")).toHaveCount(0);
        await expect(marginDone.locator("[data-lane-done-earlier]")).toHaveText(
          "1 done earlier",
        );
        // Two asks and nothing else waits on the reader in Capture.
        await expect(capture.locator("[data-lane-needs]")).toHaveText(
          "2 need you",
        );
        await expect(capture.locator("[data-lane-slipping]")).toHaveText(
          "2 slipping",
        );
        const stuck = capture.locator('[data-lane-column="stuck"]');
        await expect(stuck.locator("[data-ask-ref]")).toHaveCount(2);
        await expect(
          stuck.locator('[data-ask-ref="inbox:ask-funding"]'),
        ).toContainText("ask · you");
        await expect(
          stuck.locator('[data-ask-ref="inbox:ask-funding"]'),
        ).toHaveAttribute("href", /\/inbox\/ask-funding$/);
        // The child an ask covers is not drawn twice.
        await expect(
          stuck.locator('[data-work-ref="card:fallback-funding"]'),
        ).toHaveCount(0);
        // Workstream chips carry their short codes and card counts.
        await expect(
          capture.locator(
            '[data-lane-column="moving"] [data-work-ref="card:record-lane"] [data-stream-count]',
          ),
        ).toHaveText("T1 T2 P86 P90 · 9");
        await expect(
          board.locator(
            '[data-lane-ref="card:margin"] [data-work-ref="card:gpu-sizing"] [data-stream-count]',
          ),
        ).toHaveText("cost ×2 · 5");
        // An ask about a child stands in for that child in needs-you.
        await expect(
          board.locator(
            '[data-lane-ref="card:security"] [data-lane-column="stuck"] [data-ask-ref="inbox:ask-plugins"]',
          ),
        ).toBeVisible();
        // 260px initiative column, then the four state columns.
        const width = await capture
          .locator(":scope > div")
          .first()
          .evaluate((el) => el.getBoundingClientRect().width);
        expect(Math.round(width)).toBe(260);
        // The tray sits under the board, dashed, with one-tap homes.
        const tray = board.locator("[data-swimlane-tray]");
        await expect(tray).toContainText("Unsorted · 4");
        // Who made it, and the tray's own actions.
        await expect(
          tray.locator('[data-tray-ref="card:retry-budget"]'),
        ).toContainText("created 2m ago by lane-stt");
        await expect(
          tray.locator('[data-promote="card:ramp-telemetry"]'),
        ).toHaveText("Move to top level");
        await expect(
          tray.locator(
            '[data-tray-ref="card:retry-budget"] option[value="+move"]',
          ),
        ).toHaveText("Move to another workspace…");
        await expect(
          tray.locator('[data-group-under="card:capture"]'),
        ).toHaveText(/Move under Every word captured/);
        await expect(tray).toContainText("likely: Unit economics");
        const below = await page.evaluate(() => {
          const lanes = document.querySelector(
            '[aria-label="Initiative lanes"]',
          );
          const tray = document.querySelector("[data-swimlane-tray]");
          return (
            tray.getBoundingClientRect().top >=
            lanes.getBoundingClientRect().bottom
          );
        });
        expect(below).toBe(true);
      } else {
        // Phone: cards with one tag, the bar, and the lines that matter.
        await expect(board.locator("[data-swimlane-summary]")).toHaveText(
          "6 initiatives + 1 proposed · 5 decisions waiting",
        );
        await expect(smarter.locator(".tag").first()).toHaveText("proposed");
        await expect(capture).toHaveAttribute("data-lane-collapsed", "true");
        await expect(capture.locator(".tag").first()).toHaveText("needs you");
        const lines = capture.locator("[data-lane-phone-lines] li");
        await expect(lines.nth(0)).toContainText(
          "Fallback funding & autopay ceiling",
        );
        await expect(lines.nth(0)).toContainText("you");
        // The moving line counts the workstream's cards.
        await expect(lines.nth(2)).toContainText(
          "Record lane & legacy retirement",
        );
        await expect(lines.nth(2)).toContainText("9 · moving");
        await expect(lines.last()).toContainText("+ 6 more");
        await expect(page.locator("[data-swimlane-tray-open]")).toContainText(
          "Unsorted · 4",
        );
        await lines.last().locator("button").tap();
        await expect(capture).toHaveAttribute("data-lane-collapsed", "false");
        await expect(
          capture.locator('[data-lane-column="moving"]'),
        ).toBeVisible();
        await lines.last().locator("button").tap();
      }
      await shot(page, `impl-board-${name}`);
      await expectCleanLayout(page, `watch board ${name}`);
    });
  });
}
