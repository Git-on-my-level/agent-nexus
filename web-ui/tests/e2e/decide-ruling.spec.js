import { expect, test } from "@playwright/test";
import { installWorkspaceApi } from "../helpers/workspaceApiMock.js";

/**
 * A ruling confirmation is a pick on the thread. It does not advance, and
 * the standing-rulings list that used to paginate on Decide is gone.
 */
const INBOX = "/o/local/w/local/inbox";
const AGENT = {
  id: "actor:claude",
  display: "claude",
  host: "m5",
  wake_state: "online",
};

test("confirming a ruling picks the proposal and stays on the thread", async ({
  page,
}) => {
  const api = await installWorkspaceApi(page, {
    inboxAgents: [AGENT],
    inboxThreads: [
      {
        thread_id: "ruling-1",
        ref: "thread:ruling-1",
        subject: "Use the new host routing rule",
        mailbox: "inbox",
        turn: "needs_human",
        unread: false,
        owner_agent: AGENT,
        last_activity_at: "2026-12-07T15:00:00Z",
      },
    ],
    inboxDetails: {
      "ruling-1": {
        entries: [
          {
            id: "prop-ruling",
            kind: "proposal",
            status: "open",
            title: "Use the new host routing rule",
            situation: "Send work to the host enrolled for this workspace.",
            actor: { id: AGENT.id, display: "claude", kind: "agent" },
            created_at: "2026-12-07T15:00:00Z",
            inbox_item_id: "ruling:R-20261127-01",
            proposals: [{ label: "Confirm ruling", recommended: true }],
          },
        ],
      },
    },
  });
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(`${INBOX}/ruling-1`);
  await page
    .getByRole("radiogroup", { name: "Options" })
    .getByRole("radio", { name: /Confirm ruling/ })
    .click();
  await expect(page).toHaveURL(/\/inbox\/ruling-1$/);
  await expect(
    page.getByRole("heading", {
      level: 1,
      name: "Use the new host routing rule",
      exact: true,
    }),
  ).toBeVisible();
  await expect
    .poll(
      () => api.calls.filter((call) => call.name === "inbox:decide").length,
      {
        timeout: 8_000,
      },
    )
    .toBeGreaterThan(0);
});
