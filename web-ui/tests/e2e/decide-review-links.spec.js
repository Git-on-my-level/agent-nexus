import { expect, test } from "@playwright/test";
import path from "node:path";
import asks from "../../../contracts/reviewlinks/testdata/asks.json" with { type: "json" };
import { installWorkspaceApi } from "../helpers/workspaceApiMock.js";

/**
 * Review links render on the open Inbox thread. The old Decide list and
 * permalink were the same card; the thread reader is the one surface now.
 */
const fixture = asks[0];
const AGENT = {
  id: "actor:claude",
  display: "claude",
  host: "m5",
  wake_state: "online",
};

test("review links are visible on an inbox thread", async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await installWorkspaceApi(page, {
    inboxAgents: [AGENT],
    inboxThreads: [
      {
        thread_id: "ask-91",
        ref: "thread:ask-91",
        subject: fixture.title,
        mailbox: "inbox",
        turn: "needs_human",
        unread: false,
        owner_agent: AGENT,
        last_activity_at: "2026-12-07T15:00:00Z",
      },
    ],
    inboxDetails: {
      "ask-91": {
        entries: [
          {
            id: "prop-links",
            kind: "proposal",
            status: "open",
            title: fixture.title,
            situation: `${fixture.situation} See example/checkout#41 for the receipt change.`,
            actor: { id: AGENT.id, display: "claude", kind: "agent" },
            created_at: "2026-12-07T15:00:00Z",
            inbox_item_id: "ask-91",
            review_links: fixture.evidence,
            proposals: [{ label: "Approve", recommended: true }],
          },
        ],
      },
    },
  });
  await page.goto("/o/local/w/local/inbox/ask-91");
  await expect(
    page.getByRole("heading", { level: 1, name: fixture.title, exact: true }),
  ).toBeVisible();
  for (const entry of fixture.evidence) {
    const link = page.getByRole("link", { name: entry.label });
    await expect(link).toBeVisible();
    await expect(link).toHaveAttribute("href", entry.url);
    await expect(link).toHaveAttribute("target", "_blank");
    await expect(link).toHaveAttribute("rel", "noopener noreferrer");
  }
  const shotDir = process.env.REVIEW_LINK_SHOTS;
  const label = process.env.REVIEW_LINK_BASELINE === "1" ? "before" : "after";
  if (shotDir) {
    await page.screenshot({
      path: path.join(shotDir, `${label}-thread.png`),
      fullPage: true,
    });
  } else {
    await testInfo.attach(`${label}-thread`, {
      body: await page.screenshot({ fullPage: true }),
      contentType: "image/png",
    });
  }
});
