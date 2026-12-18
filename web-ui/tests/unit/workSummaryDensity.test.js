// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it } from "vitest";

import { ageTitle } from "../../src/lib/ageBadge.js";
import WorkSummary from "../../src/lib/components/WorkSummary.svelte";
import { workSummaryModel } from "../../src/lib/workSummary.js";

afterEach(cleanup);

const NOW = Date.parse("2026-10-04T12:00:00Z");
const ago = (ms) => new Date(NOW - ms).toISOString();

const row = {
  ref: "card:release-b",
  title: "Release B",
  work_summary: {
    status: {
      state: "blocked",
      label: "Blocked",
      reason: "A step on the critical path is blocked.",
    },
    set_status: { state: "in_progress", label: "In progress" },
    progress: { done: 2, total: 5, unit: "steps" },
    next: { id: "ship", title: "Ship it", ref: "", more: 1 },
    attention: { count: 3, oldest_age: 9000 },
    last_movement_at: ago(2 * 3_600_000),
  },
};

const at = (density, overrides = {}) => {
  const { container } = render(WorkSummary, {
    summary: workSummaryModel({ ...row, ...overrides }, { now: NOW }),
    density,
    title: "Release B",
    now: NOW,
  });
  return container;
};

describe("every density says the same thing about the state", () => {
  it.each(["row", "card", "header"])("%s shows the computed status", (d) => {
    const el = at(d).querySelector("[data-health]");
    expect(el.dataset.health).toBe("blocked");
    expect(el.textContent).toContain("Blocked");
  });

  it.each(["row", "card", "header"])("%s shows the stored phase", (d) => {
    expect(
      at(d).querySelector("[data-summary-set-status]").textContent,
    ).toContain("marked in progress");
  });

  it.each(["row", "card", "header"])("%s shows the same progress", (d) => {
    expect(
      at(d).querySelector("[data-summary-progress]").textContent,
    ).toContain("2/5");
  });

  it("renders nothing at all when core computed no status", () => {
    const { container } = render(WorkSummary, { summary: null });
    expect(container.querySelector("[data-work-summary]")).toBeNull();
  });
});

describe("density decides how much fits", () => {
  it("keeps a row to the status, the stored phase, progress and asks", () => {
    /*
     * No age badge: a row-density host is a list, and the Tasks table has a
     * Last checked column of its own. A fourth badge in a 12rem Status cell
     * wrapped every row onto a second line.
     */
    const el = at("row");
    expect(el.querySelector("[data-freshness]")).toBeNull();
    expect(el.querySelector("[data-tile-steps]")).toBeNull();
    expect(el.querySelector("[data-tile-next]")).toBeNull();
    expect(el.querySelector("[data-summary-reason]")).toBeNull();
    expect(el.querySelector("[data-summary-attention]").textContent).toContain(
      "3 asks",
    );
  });

  it("gives a card the age, the next step and a progress bar", () => {
    const el = at("card");
    expect(el.querySelector("[data-freshness]")).not.toBeNull();
    expect(el.querySelector("[data-tile-next]").textContent).toContain(
      "Ship it",
    );
    expect(el.querySelector("progress")).not.toBeNull();
  });

  it("prefers the step lists over the single next step on a card", () => {
    const el = at("card", {
      work_summary: {
        ...row.work_summary,
        steps: {
          window_hours: 168,
          completed: { items: [], more: 0 },
          current: {
            items: [{ id: "build", title: "Build it", status: "blocked" }],
            more: 0,
          },
          next: { items: [], more: 2 },
        },
      },
    });
    expect(el.querySelector('[data-tile-step="build"]').textContent).toContain(
      "Build it",
    );
    expect(el.querySelector("[data-tile-step-blocked]")).not.toBeNull();
    expect(el.querySelector("[data-tile-next]")).toBeNull();
  });

  it("says what the header's date is about, where a card's badge need not", () => {
    /*
     * A bare "2 h ago" next to a status badge and a "Live · updated just now"
     * chip is the one thing on the line a reader cannot place: it could be
     * when the card moved, when the page read it, or when it is due. A card
     * tile has a layout that says; a page header has to use words.
     */
    expect(at("header").querySelector("[data-freshness]").textContent).toBe(
      "moved 2 h ago",
    );
    expect(at("card").querySelector("[data-freshness]").textContent).toBe(
      "2 h ago",
    );
  });

  it("gives a header the computed reason on screen, not only on hover", () => {
    const el = at("header");
    expect(el.querySelector("[data-summary-reason]").textContent).toContain(
      "critical path is blocked",
    );
    // And progress carries its unit, where a row has only room for the count.
    expect(el.querySelector("[data-summary-progress]").textContent).toContain(
      "2/5 steps",
    );
  });

  it("keeps the header to a status line and the one line that explains it", () => {
    /*
     * The point of the line is that there is one of it. Progress states where
     * the card is, which is the badge's own job, so it sits beside the badge;
     * the line under them is for the cause core named, and for nothing else.
     * Before this the header was four stacked facts: a badge, a sentence, a
     * count and an unexplained date.
     */
    const el = at("header");
    const line = el.querySelector(".summary__status-line");
    expect(line.querySelector("[data-summary-progress]")).not.toBeNull();
    expect(line.querySelector("[data-freshness]")).not.toBeNull();
    expect(line.querySelector("[data-summary-reason]")).toBeNull();
  });

  it("puts who the next step is with on that same line, when a page knows", () => {
    const { container } = render(WorkSummary, {
      summary: workSummaryModel(row, { now: NOW }),
      density: "header",
      waitingLabel: "waiting on David",
      now: NOW,
    });
    expect(
      container.querySelector(".summary__status-line [data-summary-waiting]")
        .textContent,
    ).toContain("waiting on David");
    // A list row has no room for it, and no page to resolve the name either.
    const rowEl = render(WorkSummary, {
      summary: workSummaryModel(row, { now: NOW }),
      density: "row",
      waitingLabel: "waiting on David",
      now: NOW,
    });
    expect(rowEl.container.querySelector("[data-summary-waiting]")).toBeNull();
  });
});

describe("hints are a note, never the status", () => {
  const hinted = (density) =>
    at(density, {
      work_summary: {
        status: { state: "in_progress", label: "In progress" },
        hints: ["no_plan"],
      },
    });

  it.each(["card", "header"])("%s shows the hint under the status", (d) => {
    const el = hinted(d);
    expect(el.querySelector("[data-summary-hint='no_plan']").textContent).toBe(
      "No plan",
    );
    // And the status still says what state the card is in.
    expect(el.querySelector("[data-health]").dataset.health).toBe(
      "in_progress",
    );
  });

  it("a row shows no hint at all", () => {
    /*
     * The whole reason `no_plan` stopped being a status: most tasks have no
     * plan, so a list of fifty would have said "No plan" fifty times in the
     * column headed Status.
     */
    const el = hinted("row");
    expect(el.querySelector("[data-summary-hints]")).toBeNull();
    expect(el.textContent).not.toContain("No plan");
    expect(el.querySelector("[data-health]").textContent).toContain(
      "In progress",
    );
  });

  it("renders every surface without a stored phase", () => {
    // Core sends `set_status` only when the phase genuinely disagrees, and
    // for a planless card under the new rule it never does.
    for (const d of ["row", "card", "header"]) {
      const el = hinted(d);
      expect(el.querySelector("[data-work-summary]"), d).not.toBeNull();
      expect(el.querySelector("[data-summary-set-status]"), d).toBeNull();
      expect(el.textContent, d).not.toContain("marked");
    }
  });
});

describe("parts core omitted are not invented", () => {
  it("shows only the status when that is all core sent", () => {
    const el = at("card", {
      work_summary: { status: { state: "no_plan", label: "No plan" } },
    });
    expect(el.querySelector("[data-health]").dataset.health).toBe("no_plan");
    for (const absent of [
      "[data-summary-set-status]",
      "[data-summary-progress]",
      "[data-summary-attention]",
      "[data-summary-foot]",
      "[data-tile-next]",
      "[data-freshness]",
    ]) {
      expect(el.querySelector(absent), absent).toBeNull();
    }
  });

  it("marks a lower-bound ask count rather than stating it as exact", () => {
    const el = at("row", {
      work_summary: {
        ...row.work_summary,
        attention: { count: 50, oldest_age: 10, truncated: true },
      },
    });
    const badge = el.querySelector("[data-summary-attention]");
    expect(badge.textContent).toContain("50+ asks");
    expect(badge.getAttribute("aria-label")).toContain("50 or more open asks");
  });

  it("marks progress whose linked work could not all be read", () => {
    const el = at("row", {
      work_summary: {
        ...row.work_summary,
        progress: { done: 1, total: 4, unit: "cards", truncated: true },
      },
    });
    /*
     * `1+/4`, not `1/4+`: the total is exact in both of core's branches and
     * only the count of finished work can be a lower bound, so `1/4+` read
     * as "more than four".
     */
    const count = el.querySelector("[data-summary-progress]");
    expect(count.textContent).toBe("1+/4");
    expect(count.getAttribute("aria-label")).toContain(
      "at least 1 of 4 cards done",
    );
  });
});

it.each(["row", "card", "header"])(
  "%s shows oldest waiting age and metric baseline",
  (density) => {
    const el = at(density, {
      work_summary: {
        ...row.work_summary,
        attention: {
          count: 10,
          oldest_age: 47 * 86400,
          oldest_at: ago(47 * 86400000),
        },
        metrics: [
          {
            ref: "series:cost",
            name: "cost",
            unit: "USD",
            status: "stale",
            latest: { value: 80 },
            baseline: { value: 100 },
            change: -20,
            observed_at: ago(3600000),
            stale: true,
          },
        ],
      },
    });
    expect(el.querySelector("[data-summary-attention]").textContent).toContain(
      "waiting on you 47d",
    );
    const metric = el.querySelector("[data-summary-metric]");
    expect(metric.textContent).toContain("80 USD");
    expect(metric.textContent).toContain("vs 100");
    expect(metric.textContent).toContain("(-20)");
    expect(metric.textContent).toContain("stale");
    expect(metric.getAttribute("title")).toBe(
      ageTitle(ago(3600000), "observed", NOW),
    );
  },
);

it.each(["row", "card", "header"])(
  "%s shows compact wait duration for a recent ask",
  (density) => {
    const el = at(density, {
      work_summary: {
        ...row.work_summary,
        attention: {
          count: 1,
          oldest_age: 15 * 60,
          oldest_at: ago(15 * 60_000),
        },
      },
    });
    expect(el.querySelector("[data-summary-attention]").textContent).toContain(
      "waiting on you 15m",
    );
  },
);

it("header does not present an incomplete zero-visible ask sample as no wait", () => {
  const el = at("header", {
    work_summary: {
      ...row.work_summary,
      attention: undefined,
      attention_truncated: true,
    },
  });
  expect(el.querySelector("[data-summary-attention]")).toBeNull();
  expect(el.querySelector("[data-summary-attention-unknown]").textContent).toBe(
    "Waiting status unknown",
  );
});
it.each(["row", "card"])(
  "%s omits the unknown-wait marker and shows only real waits",
  (density) => {
    const el = at(density, {
      work_summary: {
        ...row.work_summary,
        attention: undefined,
        attention_truncated: true,
      },
    });
    expect(el.querySelector("[data-summary-attention]")).toBeNull();
    expect(el.querySelector("[data-summary-attention-unknown]")).toBeNull();
  },
);
it("complete zero-ask summaries omit the uncertainty marker", () => {
  const el = at("row", {
    work_summary: {
      ...row.work_summary,
      attention: undefined,
      attention_truncated: false,
    },
  });
  expect(el.querySelector("[data-summary-attention-unknown]")).toBeNull();
});
