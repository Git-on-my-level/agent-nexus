import { expect, test } from "@playwright/test";

import { auditLayout } from "../helpers/layoutAudit.js";
import { installWorkspaceApi } from "../helpers/workspaceApiMock.js";

/**
 * The threaded Inbox. A pick or reply stays on the thread; Resolve, Snooze,
 * Compose and Fork are explicit. `/decide` redirects here.
 */
const INBOX = "/o/local/w/local/inbox";
const AGENT = {
  id: "actor:claude",
  display: "claude",
  host: "m5",
  wake_state: "online",
};

function thread(id, extra = {}) {
  return {
    thread_id: id,
    ref: `thread:${id}`,
    subject: extra.subject ?? `Subject ${id}`,
    mailbox: "inbox",
    turn: "needs_human",
    unread: false,
    owner_agent: AGENT,
    last_activity_at: "2026-12-07T15:00:00Z",
    ...extra,
  };
}

const PROPOSAL = {
  id: "prop-merge",
  kind: "proposal",
  status: "open",
  title: "Merge the calibration?",
  situation: "Rig 4 drifted overnight.",
  actor: { id: AGENT.id, display: "claude", kind: "agent" },
  created_at: "2026-12-07T15:00:00Z",
  inbox_item_id: "ask-91",
  proposals: [{ label: "Merge", recommended: true }, { label: "Hold" }],
};

const THREADS = [
  thread("t-merge", { subject: "Merge the calibration?" }),
  thread("t-wait", {
    subject: "Waiting on the rig",
    mailbox: "waiting",
    turn: "waiting_on_agent",
  }),
  thread("t-snooze", { subject: "Snoozed note", mailbox: "snoozed" }),
];

/** The list row, not the open thread's title, which repeats the subject. */
function rowSubject(page, name) {
  return page.locator(".thread-row-main").getByText(name, { exact: true });
}

function threadHeading(page, name) {
  return page.getByRole("heading", { level: 1, name, exact: true });
}

async function openInbox(page, { threadId = "" } = {}) {
  await installWorkspaceApi(page, {
    inboxAgents: [AGENT],
    inboxThreads: THREADS.map((row) => ({ ...row })),
    inboxDetails: { "t-merge": { entries: [PROPOSAL] } },
  });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(threadId ? `${INBOX}/${threadId}` : INBOX);
  await expect(
    page.getByRole("heading", { name: "Inbox", exact: true }),
  ).toBeVisible();
}

test("mailboxes list their threads", async ({ page }) => {
  await openInbox(page);
  await expect(rowSubject(page, "Merge the calibration?")).toBeVisible();
  await expect(rowSubject(page, "Waiting on the rig")).toHaveCount(0);
  await page.locator("[data-mailbox='waiting']").click();
  await expect(rowSubject(page, "Waiting on the rig")).toBeVisible();
  await expect(rowSubject(page, "Merge the calibration?")).toHaveCount(0);
  await page.locator("[data-mailbox='snoozed']").click();
  await expect(rowSubject(page, "Snoozed note")).toBeVisible();
  await page.locator("[data-mailbox='done']").click();
  await expect(page.getByText("Nothing resolved yet.")).toBeVisible();
});

test("opening a thread does not leave the inbox", async ({ page }) => {
  await openInbox(page);
  await rowSubject(page, "Merge the calibration?").click();
  await expect(page).toHaveURL(/\/inbox\/t-merge$/);
  await expect(threadHeading(page, "Merge the calibration?")).toBeVisible();
});

test("a pick stays on the thread until Resolve", async ({ page }) => {
  await openInbox(page, { threadId: "t-merge" });
  await expect(page).toHaveURL(/\/inbox\/t-merge$/);
  await page
    .getByRole("radiogroup", { name: "Options" })
    .getByRole("radio", { name: /^Merge\b/ })
    .click();
  await expect(page).toHaveURL(/\/inbox\/t-merge$/);
  await expect(threadHeading(page, "Merge the calibration?")).toBeVisible();
  await page
    .locator(".thread-header")
    .getByRole("button", { name: "Resolve" })
    .click();
  await expect(page.getByText("Resolved. Moved to Done.")).toBeVisible();
});

test("resolved Waiting thread keeps its row and immediately offers Reopen", async ({
  page,
}) => {
  await openInbox(page);
  await page.locator("[data-mailbox='waiting']").click();
  await rowSubject(page, "Waiting on the rig").click();
  const header = page.locator(".thread-header");
  await header.getByRole("button", { name: "Resolve", exact: true }).click();
  await expect(
    page.getByText("Resolved. Moved to Done.", { exact: true }),
  ).toBeVisible();
  await expect(
    header.getByRole("button", { name: "Reopen", exact: true }),
  ).toBeVisible();
  await expect(
    header.getByRole("button", { name: "Resolve", exact: true }),
  ).toHaveCount(0);
  await expect(rowSubject(page, "Waiting on the rig")).toBeVisible();
});

test("a reply sends and leaves the thread open", async ({ page }) => {
  await openInbox(page, { threadId: "t-merge" });
  const reply = page.getByRole("textbox", { name: "Reply" });
  await reply.fill("Merge after the rig 4 rerun.");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(page).toHaveURL(/\/inbox\/t-merge$/);
  await expect(page.getByText("Merge after the rig 4 rerun.")).toBeVisible();
});

test("snooze moves the thread to Snoozed", async ({ page }) => {
  await openInbox(page, { threadId: "t-merge" });
  await page.locator("[data-action='snooze']").click();
  await page.getByRole("menuitem", { name: /Tomorrow morning/ }).click();
  await expect(page.getByText("Snoozed.", { exact: true })).toBeVisible();
  await page.locator("[data-mailbox='snoozed']").click();
  await expect(rowSubject(page, "Merge the calibration?")).toBeVisible();
});

test("compose starts a thread in Waiting", async ({ page }) => {
  await openInbox(page);
  await page.getByRole("button", { name: "New thread" }).click();
  // The recipient is the shared agent picker, not a native select.
  await page.getByLabel("To", { exact: true }).click();
  await page.getByRole("menuitemradio", { name: /^claude\b/ }).click();
  await page
    .getByLabel("Subject", { exact: true })
    .fill("Pixel 8 BLE callback");
  await page
    .getByLabel("Message", { exact: true })
    .fill("Please look at the crash log.");
  await page.locator("[data-modal-submit]").click();
  await expect(rowSubject(page, "Pixel 8 BLE callback")).toBeVisible();
  await page.locator("[data-mailbox='waiting']").click();
  await expect(rowSubject(page, "Pixel 8 BLE callback")).toBeVisible();
});

test("fork splits the open thread", async ({ page }) => {
  await openInbox(page, { threadId: "t-merge" });
  await page.getByRole("button", { name: "More actions" }).click();
  await page.getByRole("menuitem", { name: /Split off thread/ }).click();
  await expect(
    page.getByRole("heading", { name: "Split off a thread" }),
  ).toBeVisible();
  await page.getByLabel("New subject").fill("Rig 4 only");
  await page
    .getByLabel("First message")
    .fill("Settle the rig 4 drift on its own.");
  await page.locator("[data-modal-submit]").click();
  await expect(threadHeading(page, "Rig 4 only")).toBeVisible();
});

test("/decide redirects to /inbox and keeps the thread id", async ({
  page,
}) => {
  await openInbox(page);
  await page.goto("/o/local/w/local/decide");
  await expect(page).toHaveURL(/\/o\/local\/w\/local\/inbox\/?$/);
  await page.goto("/o/local/w/local/decide/t-merge");
  await expect(page).toHaveURL(/\/inbox\/t-merge$/);
  await expect(threadHeading(page, "Merge the calibration?")).toBeVisible();
});

test("the appearance control toggles light and dark", async ({ page }) => {
  await openInbox(page);
  const html = page.locator("html");
  const before = await html.getAttribute("data-theme");
  await page
    .getByRole("button", { name: /Switch to (light|dark) appearance/ })
    .click();
  await expect(html).not.toHaveAttribute("data-theme", before ?? "");
  const after = await html.getAttribute("data-theme");
  expect(["light", "dark"]).toContain(after);
  await page
    .getByRole("button", { name: /Switch to (light|dark) appearance/ })
    .click();
  await expect(html).toHaveAttribute("data-theme", before ?? "dark");
});

test("a paragraph-long subject reads as its first sentence", async ({
  page,
}) => {
  const lead =
    "Physics Frontier targets, 3-Patch Stop Rule and Delete-First / Measurable-Slice Counterweight";
  const subject = `${lead}. (1) Primary targets across Omi are anchored to the Physics Frontier (prior charter goals kept beside them as Near-term reference): unit cost $0.015-$0.025/audio-h (75-85% gross margin); Finish <5s p50 (<10s p95).`;
  await installWorkspaceApi(page, {
    inboxAgents: [AGENT],
    inboxThreads: [thread("t-long", { subject })],
    inboxDetails: {
      "t-long": {
        entries: [{ ...PROPOSAL, title: subject, situation: subject }],
      },
    },
  });
  for (const viewport of [
    { width: 1280, height: 900 },
    { width: 390, height: 844 },
  ]) {
    await page.setViewportSize(viewport);
    await page.goto(`${INBOX}/t-long`);
    // The accessible name keeps every word; the eye gets the first sentence.
    const title = threadHeading(page, subject);
    await expect(title.locator("[aria-hidden='true']")).toHaveText(lead);
    await expect(title).toHaveAttribute("data-tooltip", subject);
    const { violations } = await auditLayout(page, { checks: ["clamp-bleed"] });
    expect(violations).toEqual([]);
    if (process.env.LONG_TITLE_SHOTS)
      await page.screenshot({
        path: `${process.env.LONG_TITLE_SHOTS}/inbox-${viewport.width}.png`,
      });
  }
});
