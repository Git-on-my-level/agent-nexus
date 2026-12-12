import { expect, test } from "@playwright/test";

import { installWorkspaceApi } from "../helpers/workspaceApiMock.js";

/**
 * Core-executed asks (watcher loops, access requests), the hand-off picker,
 * the composer's recipient fallback for a System thread, and "Promote to
 * standing ruling" from the Inbox and from `/decide/preferences?promote=`.
 */
const INBOX = "/o/local/w/local/inbox";
const PREFERENCES = "/o/local/w/local/decide/preferences";
const SYSTEM = {
  id: "system",
  display: "System",
  actor_kind: "system",
  lifecycle: "active",
  wake_state: "offline",
  host: "",
};
const CLAUDE = {
  id: "actor:claude",
  display: "claude",
  host: "m5",
  actor_kind: "agent",
  lifecycle: "active",
  wake_state: "online",
};
const CODEX = {
  id: "actor:codex",
  display: "codex",
  host: "studio",
  actor_kind: "agent",
  lifecycle: "active",
  wake_state: "online",
};

const WATCHER = {
  id: "ask-loop",
  kind: "proposal",
  status: "open",
  title: "Nightly sweep stopped reporting",
  situation: "The nightly sweep has not run for two days.",
  impact: "Dashboards go stale.",
  actor: { id: "system", display: "system", kind: "system" },
  created_at: "2026-12-09T10:00:00Z",
  inbox_item_id: "inbox:review:loop",
  execution_mode: "core_action",
  options: [
    { label: "Retire loop", action: "retire_loop", outcome: "resolved" },
    {
      label: "Snooze 7d",
      action: "snooze_loop",
      outcome: "acknowledged",
      recommended: true,
    },
    { label: "Hand off to agent", action: "handoff_loop", outcome: "answered" },
  ],
  proposals: ["Retire loop", "Snooze 7d", "Hand off to agent"],
  loop_facts: [
    {
      card_ref: "card:sweep",
      title: "Nightly sweep",
      cadence: { every_seconds: 86400 },
      stop_rule: "Stop after 3 empty runs",
      last_run_at: "2026-12-07T10:00:00Z",
      last_run_age: "48h0m0s ago",
      assignee: { actor_id: "codex", display: "codex", host_display: "studio" },
    },
  ],
  blocks: [{ ref: "card:release", title: "December release" }],
  blocks_count: 1,
  refs: ["doc:runbook"],
};

function thread(id, extra = {}) {
  return {
    thread_id: id,
    ref: `thread:${id}`,
    subject: extra.subject ?? `Subject ${id}`,
    mailbox: "inbox",
    turn: "needs_human",
    unread: false,
    owner_agent: SYSTEM,
    last_activity_at: "2026-12-09T10:00:00Z",
    ...extra,
  };
}

async function openThread(page, id, details) {
  const api = await installWorkspaceApi(page, {
    inboxAgents: [CLAUDE, CODEX],
    inboxThreads: [thread("t-loop", { subject: "Loop health" })],
    inboxDetails: details,
  });
  const decided = [];
  await page.route("**/inbox/threads/*/decide", async (route) => {
    const body = route.request().postDataJSON();
    decided.push(body);
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        thread: thread("t-loop", {
          subject: "Loop health",
          mailbox: "done",
          turn: "none",
        }),
        entries: [{ ...WATCHER, status: "answered" }],
        agents: [CLAUDE, CODEX],
      }),
    });
  });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(`${INBOX}/${id}`);
  await expect(
    page.getByRole("heading", { level: 1, name: "Loop health" }),
  ).toBeVisible();
  return { api, decided };
}

test("a watcher ask shows its loop and applies a Core action directly", async ({
  page,
}) => {
  const { decided } = await openThread(page, "t-loop", {
    "t-loop": { entries: [WATCHER] },
  });
  const fact = page.locator("[data-loop-fact='card:sweep']");
  await expect(fact.getByRole("link", { name: "Nightly sweep" })).toBeVisible();
  await expect(fact).toContainText("Stop after 3 empty runs");
  await expect(fact).toContainText("codex on studio");
  await expect(
    page.locator("[data-ask-blocks]").getByRole("link", {
      name: /December release/,
    }),
  ).toBeVisible();
  await expect(page.locator("[data-core-action-hint]")).toHaveText(
    /Executed directly — moves to Done/,
  );
  await page
    .getByRole("radiogroup", { name: "Options" })
    .getByRole("radio", { name: /Snooze 7d/ })
    .click();
  // A decision is sent at once (inboxSendPolicy.js), so "Applying…" can be
  // replaced before it is observed; inbox-decision-immediate.spec.js holds
  // the answer to check the sending banner.
  await expect.poll(() => decided.length, { timeout: 10_000 }).toBe(1);
  expect(decided[0]).toMatchObject({
    action: "snooze_loop",
    proposal_index: 1,
    outcome: "acknowledged",
  });
  expect(decided[0]).not.toHaveProperty("to_actor_id");
  await expect(
    page.getByText("Health alerts snoozed for 7 days. Moved to Done."),
  ).toBeVisible();
});

test("hand off asks which agent, preselecting the loop's assignee", async ({
  page,
}) => {
  const { decided } = await openThread(page, "t-loop", {
    "t-loop": { entries: [WATCHER] },
  });
  await page.getByRole("radio", { name: /Hand off to agent/ }).click();
  const picker = page.getByRole("radiogroup", { name: "Hand off to" });
  await expect(picker.getByRole("radio", { name: /codex/ })).toBeChecked();
  await page.locator("[data-handoff-confirm]").click();
  await expect.poll(() => decided.length, { timeout: 10_000 }).toBe(1);
  expect(decided[0]).toMatchObject({
    action: "handoff_loop",
    proposal_index: 2,
    outcome: "answered",
    handoff_actor_id: "codex",
  });
});

test("the composer never targets System and says who gets the reply", async ({
  page,
}) => {
  await openThread(page, "t-loop", { "t-loop": { entries: [WATCHER] } });
  await expect(page.locator("[data-recipient-notice='system']")).toHaveText(
    "System doesn’t take replies · sending to codex",
  );
  await expect(
    page.getByRole("button", { name: /^Recipient: codex/ }),
  ).toBeVisible();
});

test("promote an answered ask to a standing ruling in place", async ({
  page,
}) => {
  const rulings = [];
  await installWorkspaceApi(page, {
    inboxAgents: [CLAUDE],
    inboxThreads: [
      thread("t-done", {
        subject: "Merge the calibration?",
        mailbox: "done",
        owner_agent: CLAUDE,
      }),
    ],
    inboxDetails: {
      "t-done": {
        entries: [
          {
            id: "ask-1",
            kind: "proposal",
            status: "answered",
            title: "Merge the calibration?",
            actor: { id: CLAUDE.id, display: "claude", kind: "agent" },
            created_at: "2026-12-09T10:00:00Z",
            inbox_item_id: "i-1",
            options: [
              { label: "Merge", action: "answer", outcome: "answered" },
              { label: "Hold", action: "answer", outcome: "answered" },
            ],
          },
          {
            id: "resp-1",
            kind: "decision",
            proposal_event_id: "ask-1",
            chosen_text: "Merge",
            can_promote_ruling: true,
            actor: { kind: "human" },
            created_at: "2026-12-09T11:00:00Z",
          },
        ],
      },
    },
  });
  // Registered after the mock so it wins for /rulings.
  await page.route("**/rulings", async (route) => {
    if (route.request().method() === "GET") {
      await route.fulfill({
        contentType: "application/json",
        body: JSON.stringify({ rulings: [] }),
      });
      return;
    }
    rulings.push(route.request().postDataJSON());
    await route.fulfill({
      status: 201,
      contentType: "application/json",
      body: JSON.stringify({
        ruling: {
          id: "R-20261209-01",
          question: "Merge the calibration?",
          kind: "answer",
        },
      }),
    });
  });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(`${INBOX}/t-done?box=done`);
  await page.getByRole("link", { name: "Promote to standing ruling" }).click();
  const dialog = page.getByRole("dialog", {
    name: "Make this a standing ruling",
  });
  await expect(dialog).toContainText("Merge the calibration?");
  await expect(dialog.getByRole("textbox", { name: "Answer" })).toHaveValue(
    "Merge",
  );
  await dialog.locator("[data-promote-submit]").click();
  await expect(dialog).toHaveCount(0);
  expect(rulings.at(-1)).toMatchObject({
    ask_ref: "event:ask-1",
    kind: "answer",
    answer: "Merge",
  });
  await expect(page.locator("[data-promoted]")).toBeVisible();
});

test("/decide/preferences?promote= prefills from the answer and saves", async ({
  page,
}) => {
  await installWorkspaceApi(page, {});
  const events = {
    "resp-1": {
      id: "resp-1",
      type: "human_attention_responded",
      payload: { request_event_ref: "event:ask-1", response_text: "Merge" },
    },
    "ask-1": {
      id: "ask-1",
      type: "human_attention_requested",
      payload: { title: "Merge the calibration?" },
    },
  };
  await page.route("**/events/*", async (route) => {
    const id = decodeURIComponent(
      new URL(route.request().url()).pathname.split("/").pop(),
    );
    if (!events[id]) return route.fallback();
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({ event: events[id] }),
    });
  });
  const rulings = [];
  await page.route("**/rulings", async (route) => {
    if (route.request().method() === "GET") {
      await route.fulfill({
        contentType: "application/json",
        body: JSON.stringify({ rulings: [] }),
      });
      return;
    }
    rulings.push(route.request().postDataJSON());
    await route.fulfill({
      status: 201,
      contentType: "application/json",
      body: JSON.stringify({
        ruling: {
          id: "R-1",
          question: "Merge the calibration?",
          kind: "answer",
        },
      }),
    });
  });
  await page.goto(`${PREFERENCES}?promote=resp-1`);
  const panel = page.locator("[data-promote-panel]");
  await expect(panel).toContainText("Merge the calibration?");
  await expect(panel.locator("[data-promote-answer]")).toHaveValue("Merge");
  await panel.locator("[data-promote-submit]").click();
  await expect(panel).toContainText(
    "Standing ruling saved: “Merge the calibration?” is answered the same way from now on.",
  );
  expect(rulings).toEqual([
    {
      ask_ref: "event:ask-1",
      kind: "answer",
      answer: "Merge",
      idempotency_key: expect.stringMatching(/^promote-/),
    },
  ]);
});
