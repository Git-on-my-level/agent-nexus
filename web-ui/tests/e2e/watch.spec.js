import { expect, test } from "@playwright/test";
import brief from "../../../contracts/fixtures/brief/brief.v1.json" with { type: "json" };
import { visualReportExample } from "../fixtures/visualReportExample.js";

/**
 * Watch holds dashboards and the opt-in Loops and Trends views: a tab row
 * that never draws a scrollbar, Loops from `brief.v1`, and a banner (never
 * a raw body) when a read fails. Initiatives and their Lanes live at
 * `/initiatives` (swimlane-board.spec.js).
 */
const ACTOR = "actor-watch-e2e";
const WATCH = "/o/local/w/local/watch";

const json = (route, body, status = 200) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

async function setup(context, briefRoute) {
  await context.addInitScript((actor) => {
    localStorage.setItem("anx_ui_actor_id:local", actor);
    localStorage.setItem("workspaceTourSeen.local", "1");
  }, ACTOR);
  await context.route(/\/actors(?:\?.*)?$/, (route) =>
    json(route, {
      actors: [{ id: ACTOR, display_name: "Reader", tags: ["human"] }],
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
    briefRoute ??
      ((route) =>
        json(route, { ...brief, generated_at: new Date().toISOString() })),
  );
}

/** Pinned dashboards with long titles, so the tab row overflows. */
async function routeDashboards(context) {
  const ids = ["omi", "fleet", "margin", "retention", "billing"];
  const report = (id) => ({
    id,
    ref: `document:${id}`,
    segment: id,
    title: `${id[0].toUpperCase()}${id.slice(1)} weekly dashboard`,
    updated_at: "2026-10-13T00:00:00Z",
    revision_ref: `document_revision:${id}-1`,
    report: visualReportExample,
  });
  await context.route(
    (url) => url.pathname === "/workspace/dashboard/reports",
    (route) =>
      json(route, {
        status: "ok",
        pinned_ref: "document:omi",
        reports: [...ids, "extra"].map(report),
        has_more: false,
      }),
  );
  await context.route(
    (url) => url.pathname === "/workspace/dashboard/pins",
    (route) =>
      json(route, {
        document_refs: ids.map((id) => `document:${id}`),
        source: "personal",
      }),
  );
}

/** What the tab list's box says about overflow and scrollbars. */
const tabBox = (page) =>
  page.locator("[data-watch-tabs]").evaluate((el) => {
    const style = getComputedStyle(el);
    return {
      overflowY: style.overflowY,
      scrollbarWidth: style.scrollbarWidth,
      verticalOverflow: el.scrollHeight - el.clientHeight,
      // A drawn scrollbar takes room from the client box.
      scrollbarX: el.offsetHeight - el.clientHeight,
      scrollbarY: el.offsetWidth - el.clientWidth,
      scrolls: el.scrollWidth > el.clientWidth,
    };
  });

for (const [name, viewport] of [
  ["desktop", { width: 1000, height: 800 }],
  ["phone", { width: 390, height: 844 }],
]) {
  test(`the tab row has no scrollbar (${name})`, async ({ page, context }) => {
    await page.setViewportSize(viewport);
    await setup(context);
    await routeDashboards(context);
    await page.goto(WATCH);
    await expect(page.locator("[data-watch-more-dashboards]")).toBeVisible();
    await expect(
      page.locator('[data-watch-tab="dashboard:billing"]'),
    ).toBeAttached();
    const box = await tabBox(page);
    expect(box).toMatchObject({
      overflowY: "hidden",
      scrollbarWidth: "none",
      verticalOverflow: 0,
      scrollbarX: 0,
      scrollbarY: 0,
    });
    // Tabs that do not fit scroll sideways, and the page itself does not.
    expect(box.scrolls).toBe(true);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth + 1,
      ),
    ).toBe(true);
    // Picking the last tab brings it into view.
    await page.locator('[data-watch-tab="dashboard:billing"]').click();
    await expect(
      page.locator('[data-watch-tab="dashboard:billing"]'),
    ).toBeInViewport({ ratio: 0.9 });
    if (process.env.WATCH_SHOTS)
      await page.screenshot({
        path: `${process.env.WATCH_SHOTS}/watch-tabs-${name}.png`,
        clip: { x: 0, y: 0, width: viewport.width, height: 220 },
      });
  });
}

test("cards awaiting an owner read under Initiatives Lanes", async ({
  page,
  context,
}) => {
  await setup(context);
  await page.goto("/o/local/w/local/initiatives?view=lanes");
  await expect(
    page.locator('[data-lane-ref="card:fleet-onboarding"]'),
  ).toBeVisible();
  const digest = page.getByRole("region", { name: "Daily digest" });
  await digest.scrollIntoViewIfNeeded();
  await expect(digest).toBeInViewport();
  for (const card of brief.daily_digest)
    await expect(
      digest.locator(`[data-collection-row="${card.ref}"]`),
    ).toContainText(card.title);
});

test("a failed read shows a banner with Retry, never the raw body", async ({
  page,
  context,
}) => {
  let calls = 0;
  await setup(context, (route) => {
    calls += 1;
    return calls === 1
      ? json(route, { upstream: "cloudflare-secret-error-body" }, 524)
      : json(route, loopsBrief());
  });
  await page.goto(`${WATCH}?tab=loops`);
  await expect(page.getByRole("button", { name: "Retry" })).toBeVisible({
    timeout: 20_000,
  });
  await expect(page.getByText("cloudflare-secret-error-body")).toHaveCount(0);
  await page.getByRole("button", { name: "Retry" }).click();
  await expect(page.locator("[data-collection-row]").first()).toBeVisible();
});

/** The fixture plus loops in every Loops group. */
function loopsBrief() {
  const now = Date.now();
  const ago = (s) => new Date(now - s * 1000).toISOString();
  const base = brief.initiatives.find((row) => row.series?.length);
  const make = (id, title, extra) => ({
    ...base,
    ref: `card:${id}`,
    title,
    state: "moving",
    past_promise_for_seconds: 0,
    waiting_on_you_count: 0,
    last_evidence_at: ago(3600),
    possibly_moot: { flagged: false },
    note: null,
    metric_flat: null,
    // Series-only loops: no cadence, goal or receipts.
    loop: null,
    series: [
      {
        ref: `series:${id}`,
        name: `${id} rate`,
        labels: {},
        last_value: 0.42,
        last_at: ago(1800),
      },
    ],
    ...extra,
  });
  return {
    ...brief,
    generated_at: new Date().toISOString(),
    initiatives: [
      ...brief.initiatives,
      make("loop-ask", "Signup experiment", { waiting_on_you_count: 1 }),
      make("loop-quiet", "Retention nudges", {
        last_evidence_at: ago(9 * 86400),
      }),
      make("loop-flat", "Pricing page test", {
        metric_flat: {
          flat: true,
          for_seconds: 4 * 86400,
          window_seconds: 604800,
        },
      }),
      make("loop-moving", "Onboarding emails", {
        metric_flat: { flat: false, for_seconds: 0, window_seconds: 604800 },
      }),
    ],
  };
}

test("Loops lists measured initiatives by what they need", async ({
  page,
  context,
}) => {
  await setup(context, (route) => json(route, loopsBrief()));
  await page.goto(`${WATCH}?tab=loops`);
  const loopsTab = page.locator('[data-watch-tab="loops"]');
  // The badge counts loops that need the reader: the two waiting on a decision.
  await expect(loopsTab).toContainText("2");
  await expect(loopsTab).toHaveAttribute("aria-selected", "true");
  const rows = page.locator("[data-collection-row]");
  await expect(rows.first()).toHaveAttribute("data-state", "waiting");
  const row = (ref) => page.locator(`[data-collection-row="${ref}"]`);
  await expect(row("card:loop-quiet")).toHaveAttribute("data-state", "silent");
  await expect(row("card:loop-flat")).toHaveAttribute("data-state", "flat");
  await expect(row("card:loop-moving")).toHaveAttribute("data-state", "moving");
  // Only loops: an initiative without a series is not listed.
  await expect(row("card:observability")).toHaveCount(0);
  await expect(row("card:loop-ask")).toContainText("0.42");
  // The state pills filter the rows.
  await page.locator('[data-collection-filter="flat"]').click();
  await expect(rows).toHaveCount(1);
});

/** Loops with run receipts: one per computed condition, one climbing a goal. */
function receiptLoopsBrief() {
  const now = Date.now();
  const at = (s) => new Date(now + s * 1000).toISOString();
  const DAY = 86400;
  const base = loopsBrief();
  const runs = (outcomes) =>
    outcomes.map((outcome, i) => ({
      at: at(-(outcomes.length - i) * DAY),
      outcome: outcome.split(":")[0],
      decision: outcome.split(":")[1] ?? null,
    }));
  const climb = Array.from({ length: 20 }, (_, i) => ({
    at: at(-(20 - i) * DAY),
    value: Number(
      (0.55 + 0.3 * (1 - Math.exp(-i / 6)) + (i % 3 === 1 ? -0.03 : 0)).toFixed(
        3,
      ),
    ),
    decision: i % 3 === 0 ? "kept" : i % 3 === 1 ? "reverted" : null,
  }));
  const loopRow = (id, title, loop) => ({
    ...base.initiatives.at(-1),
    ref: `card:${id}`,
    title,
    series: [],
    metric_flat: null,
    waiting_on_you_count: 0,
    loop,
  });
  // As core sends them: cards with receipts or a cadence live in `loops`,
  // never in `initiatives`.
  return {
    ...base,
    loops: [
      loopRow("avo-cleanup", "Disk cleanup optimizer", {
        health: "healthy",
        health_reason: "Kept a candidate 1d ago",
        every_seconds: DAY,
        progress_budget_seconds: 7 * DAY,
        last_run_at: at(-DAY),
        last_effect_at: at(-DAY),
        next_run_due_at: at(5 * 3600),
        recent_runs: runs([
          "acted:kept",
          "measured:reverted",
          "no_op",
          "acted:kept",
          "measured:rejected",
          "acted:kept",
        ]),
        runs_7d: { acted: 3, measured: 2, no_op: 1, infra_error: 0 },
        goal: {
          metric: "reclaimable_gb",
          direction: "up",
          target: 0.9,
          unit: "",
          latest: climb.at(-1).value,
          best: Math.max(...climb.map((p) => p.value)),
          baseline: 0.55,
          points: climb,
        },
      }),
      loopRow("cost-watch", "Cloud cost watchdog", {
        health: "failing",
        health_reason: "Last 2 runs hit infrastructure errors",
        every_seconds: DAY,
        last_run_at: at(-3600),
        last_effect_at: at(-6 * DAY),
        recent_runs: runs([
          "measured",
          "acted",
          "measured",
          "infra_error",
          "infra_error",
        ]),
        runs_7d: { acted: 1, measured: 2, no_op: 0, infra_error: 2 },
        goal: null,
      }),
      loopRow("pr-monitor", "PR completion monitor", {
        health: "stalled",
        health_reason: "No effect in 9d (budget 7d)",
        every_seconds: 6 * 3600,
        progress_budget_seconds: 7 * DAY,
        last_run_at: at(-2 * 3600),
        last_effect_at: at(-9 * DAY),
        recent_runs: runs([
          "no_op",
          "no_op",
          "measured",
          "no_op",
          "no_op",
          "no_op",
          "measured",
          "no_op",
        ]),
        runs_7d: { acted: 0, measured: 2, no_op: 6, infra_error: 0 },
        goal: null,
      }),
      loopRow("retention-check", "Retention check", {
        health: "overdue",
        health_reason: "No run in 3d (expected every 1d)",
        every_seconds: DAY,
        last_run_at: at(-3 * DAY),
        last_effect_at: at(-3 * DAY),
        next_run_due_at: at(-2 * DAY),
        recent_runs: runs(["measured", "acted"]),
        runs_7d: { acted: 1, measured: 1, no_op: 0, infra_error: 0 },
        goal: null,
      }),
    ],
  };
}

test("Loops with run receipts show cards, totals and the climb", async ({
  page,
  context,
}) => {
  await setup(context, (route) => json(route, receiptLoopsBrief()));
  await page.goto(`${WATCH}?view=loops`);
  const row = (ref) => page.locator(`[data-collection-row="${ref}"]`);
  await expect(row("card:cost-watch")).toHaveAttribute("data-state", "failing");
  await expect(row("card:retention-check")).toHaveAttribute(
    "data-state",
    "silent",
  );
  await expect(row("card:pr-monitor")).toHaveAttribute("data-state", "flat");
  // A loop's row shows its goal as a sparkline; expanding it shows the card.
  const climber = row("card:avo-cleanup");
  await expect(climber.locator("polyline")).toHaveCount(1);
  await climber.locator("[data-collection-toggle]").click();
  const card = climber.locator('[data-loop="card:avo-cleanup"]');
  await expect(card.locator("[data-loop-chart] polyline")).toHaveCount(2);
  await expect(card.locator("[data-loop-runs] li")).toHaveCount(6);
  await expect(card).toContainText("reclaimable_gb");
  await row("card:retention-check").locator("[data-collection-toggle]").click();
  await expect(row("card:retention-check")).toContainText("run overdue by 2d");
  await expect(page.locator("[data-collection]")).not.toContainText("NaN");
  if (process.env.LOOP_SHOTS) {
    await page.setViewportSize({ width: 1400, height: 1500 });
    await page.screenshot({
      path: `${process.env.LOOP_SHOTS}/watch-loops.png`,
      fullPage: true,
    });
    await page.setViewportSize({ width: 390, height: 1600 });
    await page.screenshot({
      path: `${process.env.LOOP_SHOTS}/watch-loops-mobile.png`,
      fullPage: true,
    });
  }
});

test("loops core sends in brief.loops are on Loops", async ({
  page,
  context,
}) => {
  const DAY = 86400;
  const at = (s) => new Date(Date.now() + s * 1000).toISOString();
  const loop = {
    ...brief.initiatives[0],
    ref: "card:nightly-cleanup",
    title: "Nightly cleanup loop",
    state: "moving",
    waiting_on_you_count: 0,
    series: [],
    metric_flat: null,
    loop: {
      health: "failing",
      health_reason: "Last 2 runs hit infrastructure errors",
      every_seconds: DAY,
      last_run_at: at(-3600),
      last_effect_at: at(-6 * DAY),
      recent_runs: [
        { at: at(-2 * DAY), outcome: "infra_error", decision: null },
        { at: at(-DAY), outcome: "infra_error", decision: null },
      ],
      runs_7d: { acted: 0, measured: 0, no_op: 0, infra_error: 2 },
      goal: null,
    },
  };
  await setup(context, (route) =>
    json(route, {
      ...brief,
      generated_at: new Date().toISOString(),
      // No measured initiatives: the only loop is the one in `loops`.
      initiatives: brief.initiatives.map((row) => ({
        ...row,
        series: [],
        metric_flat: null,
        loop: null,
      })),
      loops: [loop],
    }),
  );
  await page.goto(`${WATCH}?tab=loops`);
  await expect(page.locator("[data-watch-loops-empty]")).toHaveCount(0);
  await expect(
    page.locator('[data-collection-row="card:nightly-cleanup"]'),
  ).toHaveAttribute("data-state", "failing");
});

test("Loops says how to add one when there are none", async ({
  page,
  context,
}) => {
  await setup(context, (route) =>
    json(route, {
      ...brief,
      generated_at: new Date().toISOString(),
      initiatives: brief.initiatives.map((row) => ({
        ...row,
        series: [],
        metric_flat: null,
        loop: null,
      })),
      loops: [],
    }),
  );
  await page.goto(`${WATCH}?view=loops`);
  await expect(page.locator("[data-watch-loops-empty]")).toContainText(
    "anx work receipt",
  );
});

test("a failed dashboard read offers Retry instead of loading forever", async ({
  page,
  context,
}) => {
  test.setTimeout(120_000);
  const { visualReportExample } =
    await import("../fixtures/visualReportExample.js");
  await setup(context);
  let healthy = false;
  await context.route(
    (url) => url.pathname === "/workspace/dashboard/reports",
    (route) =>
      healthy
        ? json(route, {
            status: "ok",
            pinned_ref: "document:alpha",
            reports: [
              {
                id: "alpha",
                ref: "document:alpha",
                segment: "alpha",
                title: "Dashboard alpha",
                report: visualReportExample,
              },
            ],
            has_more: false,
          })
        : json(route, { error: { message: "Private dashboard detail" } }, 500),
  );
  await page.goto(`${WATCH}?tab=dashboard`);
  await expect(page.getByText("Couldn't load dashboards.")).toBeVisible({
    timeout: 60_000,
  });
  await expect(page.getByText("Private dashboard detail")).toHaveCount(0);
  healthy = true;
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(page.locator("[data-watch-dashboard]")).toBeVisible();
  await expect(page.getByText("Couldn't load dashboards.")).toHaveCount(0);
});
