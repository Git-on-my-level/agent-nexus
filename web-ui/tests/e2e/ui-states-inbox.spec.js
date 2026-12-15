import { expect, test } from "@playwright/test";

import {
  WS,
  defineStateMatrix,
  deferred,
  installShellReads,
} from "../helpers/uiStateHarness.js";
import { installWorkspaceApi } from "../helpers/workspaceApiMock.js";

/**
 * Inbox state & transition matrix: list loading / error / empty / search,
 * mailboxes, the reader (decision, reply, snooze, resolve, reopen), the
 * recipient picker with same-name agents on two hosts, compose, and a
 * stale-response race between two threads. Catalog: `tests/ui-states`.
 */

const INBOX = `${WS}/inbox`;

const agent = (display, host, wake_state = "online", extra = {}) => ({
  id: `actor:${display}@${host}`,
  display,
  host,
  actor_kind: "agent",
  lifecycle: "active",
  wake_state,
  ...extra,
});
const BUILDER_A = agent("builder", "build-node-01");
const BUILDER_B = agent("builder", "build-node-02");
const AGENTS = [
  BUILDER_A,
  BUILDER_B,
  agent("reviewer", "build-node-01"),
  ...Array.from({ length: 7 }, (_, i) =>
    agent(`sleeper-${i + 1}`, "alex-notebook-pro", "offline"),
  ),
];

const thread = (id, subject, extra = {}) => ({
  thread_id: id,
  ref: `thread:${id}`,
  subject,
  mailbox: "inbox",
  turn: "needs_human",
  unread: false,
  owner_agent: BUILDER_A,
  last_activity_at: "2026-12-07T15:00:00Z",
  ...extra,
});

const PROPOSAL = {
  id: "prop-merge",
  kind: "proposal",
  status: "open",
  title: "Merge the calibration?",
  situation: "Rig 4 drifted overnight.",
  actor: { id: BUILDER_A.id, display: "builder", kind: "agent" },
  created_at: "2026-12-07T15:00:00Z",
  inbox_item_id: "ask-merge",
  proposals: [{ label: "Merge", recommended: true }, { label: "Hold" }],
};
const message = (id, body) => ({
  id,
  kind: "message",
  body,
  actor: { id: BUILDER_A.id, display: "builder", kind: "agent" },
  created_at: "2026-12-07T14:00:00Z",
});

const SUBJECT = {
  merge: "Merge the calibration?",
  plan: "Plan the rollout",
  slow: "Slow workspace notes",
  flaky: "Flaky thread",
};

function threads() {
  return [
    thread("t-merge", SUBJECT.merge),
    thread("t-plan", SUBJECT.plan),
    thread("t-slow", SUBJECT.slow),
    thread("t-flaky", SUBJECT.flaky),
    thread("t-wait", "Waiting on the rig", {
      mailbox: "waiting",
      turn: "waiting_on_agent",
    }),
    thread("t-snooze", "Snoozed note", {
      mailbox: "snoozed",
      snoozed_until: "2030-01-01T09:00:00Z",
    }),
  ];
}

const rowSubject = (page, name) =>
  page.locator(".thread-row-main").getByText(name, { exact: true });
const heading = (page, name) =>
  page.getByRole("heading", { level: 1, name, exact: true });
const mailboxTab = (page, box) => page.locator(`[data-mailbox='${box}']`);

async function openRow(page, ctx, key) {
  await rowSubject(page, SUBJECT[key]).click();
  ctx.current = key;
}

async function goInbox(page) {
  await page.goto(INBOX);
  await expect(
    page.getByRole("heading", { name: "Inbox", exact: true }),
  ).toBeVisible({ timeout: 20_000 });
}

defineStateMatrix(test, "inbox", {
  async setup(page) {
    const api = await installWorkspaceApi(page, {
      inboxAgents: AGENTS,
      inboxThreads: threads(),
      inboxDetails: {
        "t-merge": { entries: [message("m-1", "Drift report."), PROPOSAL] },
        "t-plan": { entries: [message("m-2", "Rollout plan draft.")] },
        "t-slow": { entries: [message("m-3", "LATE SLOW BODY")] },
        "t-flaky": { entries: [message("m-4", "Flaky body loaded.")] },
      },
    });
    await installShellReads(page);
    const decides = [];
    page.on("request", (request) => {
      if (
        /\/inbox\/threads\/[^/]+\/decide$/.test(new URL(request.url()).pathname)
      )
        decides.push(request.postDataJSON());
    });
    return { api, decides, current: "merge" };
  },

  enter: {
    async "list.loading"(page, ctx) {
      ctx.api.hold.inboxThreads = deferred();
      await goInbox(page);
    },
    async "list.error"(page, ctx) {
      ctx.api.fail.inboxThreads = {
        status: 503,
        message: "Core is restarting",
      };
      await goInbox(page);
    },
    async "list.empty"(page, ctx) {
      // Inbox is clear; its threads arrive later (see list.empty>box.waiting).
      ctx.later = ctx.api.inboxThreads.filter((t) => t.mailbox === "inbox");
      ctx.api.inboxThreads = ctx.api.inboxThreads.filter(
        (t) => t.mailbox !== "inbox",
      );
      await goInbox(page);
    },
  },

  states: {
    async "list.loading"(page) {
      await expect(page.locator(".skeleton-row").first()).toBeVisible();
      await expect(page.locator(".thread-list-rows")).toHaveAttribute(
        "aria-busy",
        "true",
      );
    },
    async "list.error"(page) {
      await expect(page.getByText("Threads didn’t load")).toBeVisible();
      await expect(
        page.getByRole("button", { name: "Try again" }),
      ).toBeEnabled();
    },
    async "list.empty"(page) {
      await expect(page.getByText("Inbox is clear.").first()).toBeVisible();
      await expect(page.locator(".skeleton-row")).toHaveCount(0);
    },
    async "list.rows"(page) {
      await expect(rowSubject(page, SUBJECT.merge)).toBeVisible();
      await expect(rowSubject(page, SUBJECT.plan)).toBeVisible();
      await expect(page.locator(".skeleton-row")).toHaveCount(0);
    },
    async "list.no-match"(page) {
      await expect(page.getByText(/No threads match/)).toBeVisible();
    },
    async "box.waiting"(page) {
      await expect(rowSubject(page, "Waiting on the rig")).toBeVisible();
      await expect(rowSubject(page, SUBJECT.plan)).toHaveCount(0);
    },
    async "box.snoozed"(page) {
      await expect(rowSubject(page, "Snoozed note")).toBeVisible();
    },
    async "box.done"(page) {
      await expect(page.getByText("Nothing resolved yet.")).toBeVisible();
    },
    async "thread.reader"(page, ctx) {
      await expect(heading(page, SUBJECT[ctx.current])).toBeVisible();
      await expect(page.getByRole("textbox", { name: "Reply" })).toBeVisible();
      await expect(page.locator("[data-reader-loading]")).toHaveCount(0);
    },
    async "thread.detail-error"(page) {
      await expect(heading(page, SUBJECT.flaky)).toBeVisible();
      await expect(page.locator(".reader-note.is-error")).toBeVisible();
    },
    async "thread.decided"(page, ctx) {
      await expect(
        page.locator("[data-component='DecisionBanner']"),
      ).toContainText("Moved to Waiting.");
      // A double click on an option sends one decision, with the note.
      expect(ctx.decides).toHaveLength(1);
      expect(JSON.stringify(ctx.decides[0])).toContain(
        "Merge only after rig 4",
      );
    },
    async "thread.replied"(page) {
      await expect(
        page.locator("[data-component='DecisionBanner']"),
      ).toContainText("Moved to Waiting.", { timeout: 15_000 });
    },
    async "thread.snooze-menu"(page) {
      await expect(page.getByText("Snooze until")).toBeVisible();
      await expect(page.locator("[data-action='snooze']")).toHaveAttribute(
        "aria-expanded",
        "true",
      );
    },
    async "thread.snoozed"(page) {
      await expect(page.getByText("Snoozed.", { exact: true })).toBeVisible();
    },
    async "thread.resolved"(page) {
      await expect(
        page.locator(".thread-header").getByRole("button", { name: "Reopen" }),
      ).toBeVisible();
    },
    async "thread.other"(page) {
      await expect(heading(page, SUBJECT.plan)).toBeVisible();
      await expect(page.getByText("Rollout plan draft.")).toBeVisible();
      // The slow thread's late answer must not paint over the open thread.
      await expect(page.getByText("LATE SLOW BODY")).toHaveCount(0);
      await expect(heading(page, SUBJECT.slow)).toHaveCount(0);
    },
    async "picker.open"(page) {
      const picker = page.locator("[data-component='AgentPicker']");
      await expect(picker).toBeVisible();
      await expect(
        picker.getByRole("searchbox", { name: "Filter agents" }),
      ).toBeFocused();
      // Two agents share a name: each row carries its host so they differ.
      await expect(picker.getByText("build-node-01").first()).toBeVisible();
      await expect(picker.getByText("build-node-02").first()).toBeVisible();
    },
    async "picker.filtered"(page) {
      const picker = page.locator("[data-component='AgentPicker']");
      await expect(picker.getByRole("menuitemradio")).toHaveCount(1);
      await expect(picker.getByRole("menuitemradio")).toContainText("reviewer");
    },
    async "picker.offline"(page) {
      const picker = page.locator("[data-component='AgentPicker']");
      await expect(picker.getByText("sleeper-7")).toBeVisible();
    },
    async "compose.open"(page) {
      await expect(page.getByLabel("Subject", { exact: true })).toBeVisible();
    },
    async "compose.sent"(page) {
      await expect(page.getByLabel("Subject", { exact: true })).toHaveCount(0);
      await expect(
        rowSubject(page, "Matrix compose check").first(),
      ).toBeVisible();
    },
    async "filter.menu"(page) {
      await expect(page.getByText("Show only")).toBeVisible();
    },
  },

  transitions: {
    async "list.loading>list.rows"(_page, ctx) {
      ctx.api.hold.inboxThreads.resolve();
      delete ctx.api.hold.inboxThreads;
    },
    async "list.error>list.rows"(page, ctx) {
      delete ctx.api.fail.inboxThreads;
      await page.getByRole("button", { name: "Try again" }).click();
    },
    async "list.empty>box.waiting"(page, ctx) {
      ctx.api.inboxThreads.push(...ctx.later);
      await mailboxTab(page, "waiting").click();
    },
    async "list.rows>box.waiting"(page) {
      await mailboxTab(page, "waiting").click();
    },
    async "box.waiting>box.snoozed"(page) {
      await mailboxTab(page, "snoozed").click();
    },
    async "box.snoozed>box.done"(page) {
      await mailboxTab(page, "done").click();
    },
    async "box.done>list.rows"(page) {
      await mailboxTab(page, "inbox").click();
    },
    async "list.rows>list.no-match"(page) {
      await page.getByRole("searchbox").first().fill("zzz-nothing-matches");
    },
    async "list.no-match>list.rows"(page) {
      await page
        .getByRole("button", { name: "Clear search and filters" })
        .click();
      await expect(page.getByRole("searchbox").first()).toHaveValue("");
    },
    async "list.rows>filter.menu"(page) {
      await page.getByRole("button", { name: "Filter threads" }).click();
    },
    async "filter.menu>list.rows"(page) {
      await page.keyboard.press("Escape");
      await expect(page.getByText("Show only")).toHaveCount(0);
      await expect(
        page.getByRole("button", { name: "Filter threads" }),
      ).toBeFocused();
    },
    async "list.rows>thread.reader"(page, ctx) {
      await openRow(page, ctx, "merge");
    },
    async "thread.reader>thread.other"(page, ctx) {
      const slow = deferred();
      ctx.api.hold["inboxThread:t-slow"] = slow;
      await rowSubject(page, SUBJECT.slow).click();
      await openRow(page, ctx, "plan");
      await expect(page.getByText("Rollout plan draft.")).toBeVisible();
      slow.resolve();
      delete ctx.api.hold["inboxThread:t-slow"];
      // Give the late response time to land before the state is checked.
      await page.waitForTimeout(400);
    },
    async "thread.other>thread.reader"(page, ctx) {
      await openRow(page, ctx, "merge");
    },
    async "list.rows>thread.detail-error"(page, ctx) {
      ctx.api.fail["inboxThread:t-flaky"] = {
        status: 502,
        message: "Bad gateway",
      };
      await openRow(page, ctx, "flaky");
    },
    async "thread.detail-error>thread.reader"(page, ctx) {
      delete ctx.api.fail["inboxThread:t-flaky"];
      await page.locator(".reader-note.is-error").getByRole("button").click();
    },
    async "thread.reader>thread.decided"(page, ctx) {
      if (ctx.current !== "merge") await openRow(page, ctx, "merge");
      await page
        .getByRole("textbox", { name: "Reply" })
        .fill("Merge only after rig 4 reruns.");
      const option = page
        .getByRole("radiogroup", { name: "Options" })
        .getByRole("radio", { name: /^Merge\b/ });
      await option.dblclick();
    },
    async "thread.decided>thread.resolved"(page) {
      await page
        .locator(".thread-header")
        .getByRole("button", { name: "Resolve" })
        .click();
    },
    async "thread.reader>thread.replied"(page) {
      await page.getByRole("textbox", { name: "Reply" }).fill("Ship it today.");
      await page.getByRole("button", { name: "Send", exact: true }).click();
    },
    async "thread.replied>thread.reader"(page, ctx) {
      await mailboxTab(page, "waiting").click();
      await openRow(page, ctx, ctx.current);
    },
    async "thread.reader>picker.open"(page) {
      await page.getByRole("button", { name: /^Recipient: / }).click();
    },
    async "picker.open>picker.filtered"(page) {
      await page
        .getByRole("searchbox", { name: "Filter agents" })
        .fill("review");
    },
    async "picker.filtered>picker.open"(page) {
      await page.getByRole("searchbox", { name: "Filter agents" }).fill("");
    },
    async "picker.filtered>thread.reader"(page) {
      await page.keyboard.press("Escape");
      await expect(
        page.getByRole("button", { name: /^Recipient: / }),
      ).toBeFocused();
    },
    async "picker.open>picker.offline"(page) {
      await page.getByRole("button", { name: /^Offline · 7/ }).click();
    },
    async "picker.offline>thread.reader"(page) {
      await page
        .locator("[data-component='AgentPicker']")
        .getByRole("menuitemradio", { name: /builder/ })
        .filter({ hasText: "build-node-02" })
        .click();
      await expect(
        page.getByRole("button", {
          name: /^Recipient: builder.*build-node-02/,
        }),
      ).toBeVisible();
    },
    async "picker.open>thread.reader"(page) {
      await page.keyboard.press("Escape");
      await expect(
        page.getByRole("button", { name: /^Recipient: / }),
      ).toBeFocused();
    },
    async "thread.reader>thread.snooze-menu"(page) {
      await page.locator("[data-action='snooze']").click();
    },
    async "thread.snooze-menu>thread.reader"(page) {
      await page.keyboard.press("Escape");
      await expect(page.locator("[data-action='snooze']")).toBeFocused();
      await expect(page.locator("[data-action='snooze']")).toHaveAttribute(
        "aria-expanded",
        "false",
      );
    },
    async "thread.snooze-menu>thread.snoozed"(page) {
      await page.getByRole("menuitem").first().click();
    },
    async "thread.snoozed>thread.reader"(page) {
      await page
        .locator(".thread-header")
        .getByRole("button", { name: "Move to Inbox" })
        .click();
      await expect(page.locator("[data-action='snooze']")).toBeVisible();
    },
    async "thread.resolved>thread.reader"(page) {
      await page
        .locator(".thread-header")
        .getByRole("button", { name: "Reopen" })
        .click();
      await expect(page.locator("[data-action='snooze']")).toBeVisible();
    },
    async "list.rows>compose.open"(page) {
      await page.getByRole("button", { name: "New thread" }).first().click();
    },
    async "compose.open>list.rows"(page) {
      await page.keyboard.press("Escape");
    },
    async "compose.open>compose.sent"(page) {
      await page.getByLabel("To", { exact: true }).click();
      await page.getByRole("menuitemradio", { name: /^reviewer\b/ }).click();
      await page
        .getByLabel("Subject", { exact: true })
        .fill("Matrix compose check");
      await page
        .getByLabel("Message", { exact: true })
        .fill("Hello from the matrix.");
      await page.locator("[data-modal-submit]").click();
    },
    async "compose.sent>list.rows"(page) {
      await mailboxTab(page, "inbox").click();
    },
  },
});
