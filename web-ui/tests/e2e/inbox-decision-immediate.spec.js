import { expect, test } from "@playwright/test";

import { installWorkspaceApi } from "../helpers/workspaceApiMock.js";

/**
 * Send policy (`inboxSendPolicy.js`): a decision leaves at once with no Undo,
 * while a freeform reply is still held for the Undo window and loses its
 * Undo the moment it sends. The mock core records when each POST arrives.
 */
const INBOX = "/o/local/w/local/inbox";
const CLAUDE = {
  id: "actor:claude",
  display: "claude",
  host: "m5",
  actor_kind: "agent",
  lifecycle: "active",
  wake_state: "online",
};
const ASK = {
  id: "ask-ship",
  kind: "proposal",
  status: "open",
  title: "Ship the rollout?",
  situation: "The canary is healthy.",
  actor: { id: CLAUDE.id, display: "claude", kind: "agent" },
  created_at: "2026-12-09T10:00:00Z",
  inbox_item_id: "inbox:ask:ship",
  execution_mode: "agent_wake",
  options: [
    { label: "Ship to 5%", action: "answer", outcome: "answered" },
    { label: "Hold", action: "answer", outcome: "answered" },
  ],
  proposals: ["Ship to 5%", "Hold"],
};

function thread(extra = {}) {
  return {
    thread_id: "t-ship",
    ref: "thread:t-ship",
    subject: "Rollout",
    mailbox: "inbox",
    turn: "needs_human",
    unread: false,
    owner_agent: CLAUDE,
    last_activity_at: "2026-12-09T10:00:00Z",
    ...extra,
  };
}

/** Route `action` POSTs, recording arrival time and holding each answer. */
async function recordPosts(page, action) {
  const posts = [];
  let release;
  const gate = new Promise((resolve) => (release = resolve));
  await page.route(`**/inbox/threads/*/${action}`, async (route) => {
    posts.push({ at: Date.now(), body: route.request().postDataJSON() });
    await gate;
    await route.fulfill({
      contentType: "application/json",
      body: JSON.stringify({
        thread: thread({ mailbox: "waiting", turn: "waiting_on_agent" }),
        entries: [{ ...ASK, status: "answered" }],
        agents: [CLAUDE],
      }),
    });
  });
  return { posts, release };
}

async function openThread(page) {
  await installWorkspaceApi(page, {
    inboxAgents: [CLAUDE],
    inboxThreads: [thread()],
    inboxDetails: { "t-ship": { entries: [ASK] } },
  });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(`${INBOX}/t-ship`);
  await expect(
    page.getByRole("heading", { level: 1, name: "Rollout" }),
  ).toBeVisible();
}

const banner = (page) => page.locator("[data-component='DecisionBanner']");

test("a decision is sent at once and never offers Undo", async ({ page }) => {
  await openThread(page);
  const { posts, release } = await recordPosts(page, "decide");
  const clicked = Date.now();
  await page
    .getByRole("radiogroup", { name: "Options" })
    .getByRole("radio", { name: /Ship to 5%/ })
    .click();
  await expect.poll(() => posts.length, { timeout: 2_000 }).toBe(1);
  // Trunk held a pick for 4 s. Allow for browser scheduling, not a hold.
  expect(posts[0].at - clicked).toBeLessThan(1_500);
  expect(posts[0].body).toMatchObject({
    inbox_item_id: "inbox:ask:ship",
    proposal_index: 0,
    response_text: "Ship to 5%",
  });
  // While core has not answered, the banner says it is sending, without Undo.
  await expect(banner(page)).toContainText("Sending to claude");
  await expect(banner(page).getByRole("button", { name: "Undo" })).toHaveCount(
    0,
  );
  release();
  await expect(banner(page)).toContainText("Moved to Waiting.");
  expect(posts).toHaveLength(1);
});

test("a reply is held for Undo, then sent without Undo", async ({ page }) => {
  await openThread(page);
  const { posts, release } = await recordPosts(page, "reply");
  await page.getByRole("textbox", { name: "Reply" }).fill("Ship it.");
  const sent = Date.now();
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(
    banner(page).getByRole("button", { name: "Undo" }),
  ).toBeVisible();
  await expect.poll(() => posts.length, { timeout: 8_000 }).toBe(1);
  const waited = posts[0].at - sent;
  expect(waited).toBeGreaterThanOrEqual(3_900);
  expect(waited).toBeLessThan(6_000);
  expect(posts[0].body).toMatchObject({ body: "Ship it." });
  // Sending has started: Undo can no longer take it back, so it is gone.
  await expect(banner(page).getByRole("button", { name: "Undo" })).toHaveCount(
    0,
  );
  release();
  await expect(banner(page)).toContainText("Moved to Waiting.");
});
