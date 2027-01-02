import { test, expect, proposal } from "./desk.js";

const row = (page, title) =>
  page
    .getByRole("list", { name: "Thread list" })
    .getByRole("listitem")
    .filter({ hasText: title });
const reply = (page) => page.getByRole("textbox", { name: "Reply" });
const zero = (page) => page.getByRole("heading", { name: "All caught up" });

async function mailbox(page, label) {
  const button = page
    .getByRole("navigation", { name: "Inbox", exact: true })
    .getByRole("button", { name: new RegExp(`^${label}\\b`) });
  await button.click();
  await expect(button).toHaveAttribute("aria-current", "page");
}

async function checkDone(page, title) {
  // Include ghost rows. Don't navigate away until the original list is empty.
  await expect(row(page, title)).toHaveCount(0, { timeout: 1000 });
  await expect(zero(page)).toBeVisible({ timeout: 1000 });
  await mailbox(page, "Done");
  await expect(row(page, title)).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Reopen", exact: true }),
  ).toBeVisible();
}

test("deciding immediately clears Inbox and preserves the typed answer in Done and events", async ({
  page,
  desk,
}) => {
  const { thread_id } = await desk.ask(proposal);
  await desk.open();
  await expect(row(page, proposal.title)).toBeVisible();
  const comment = "Watch the error rate for an hour.";
  // Choosing the radio submits immediately, with the composer draft attached.
  await reply(page).fill(comment);
  await page
    .getByRole("radio", { name: /Start a canary.*Recommended/ })
    .click();
  await checkDone(page, proposal.title);
  await expect(
    page.getByRole("radio", { name: /Start a canary/ }),
  ).toBeChecked();
  await expect(page.getByText(comment, { exact: true })).toBeVisible();
  const { events } = await desk.api("events?after=0");
  expect(events).toMatchObject([
    {
      thread_id,
      kind: "decide",
      answer: { option_id: "canary", comment, proposal_revision: 1 },
    },
  ]);
});

test("resolving immediately clears Inbox and opens the resolved ask in Done", async ({
  page,
  desk,
}) => {
  const title = "Is the release still needed?";
  await desk.ask({ title });
  await desk.open();
  await expect(row(page, title)).toBeVisible();
  await page.getByRole("button", { name: "Resolve", exact: true }).click();
  await checkDone(page, title);
});

test("a follow-up moves to Waiting and an agent reply brings the conversation back", async ({
  page,
  desk,
}) => {
  const { thread_id } = await desk.ask({ ...proposal, supports_replies: true });
  await desk.open();
  const question = "Which build passed?";
  await reply(page).fill(question);
  const sent = page.waitForResponse(`**/inbox/threads/${thread_id}/reply`);
  await page.getByRole("button", { name: "Follow up", exact: true }).click();
  const message = page.getByText(question, { exact: true });
  await expect(message).toBeVisible();
  // Watch each paint during the real four-second Undo window and handoff.
  // A final-state assertion alone misses a disappearing or duplicated reply.
  const monitor = await page
    .getByRole("main")
    .evaluateHandle((reader, question) => {
      const counts = new Set();
      let frame;
      function sample() {
        const matches = [...reader.querySelectorAll("p")].filter(
          (p) => p.textContent === question && p.checkVisibility(),
        );
        counts.add(matches.length);
        frame = requestAnimationFrame(sample);
      }
      sample();
      return () => {
        cancelAnimationFrame(frame);
        return [...counts];
      };
    }, question);
  expect((await sent).status()).toBe(200);
  await expect(page.getByText(/Sending…|Sending in a moment/)).toHaveCount(0);
  await expect(message).toBeVisible();
  expect(await monitor.evaluate((stop) => stop())).toEqual([1]);
  // The selected row may show a temporary "moved to Waiting" receipt.
  await expect(page.getByRole("button", { name: "Waiting 1" })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Inbox", exact: true }),
  ).toBeVisible();
  await mailbox(page, "Waiting");
  await expect(row(page, proposal.title)).toBeVisible();
  await expect(message).toBeVisible();
  await mailbox(page, "Inbox");
  await expect(zero(page)).toBeVisible();
  await expect(row(page, proposal.title)).toHaveCount(0);
  await mailbox(page, "Waiting");
  await expect(row(page, proposal.title)).toBeVisible();
  // The standalone shell revalidates on mailbox navigation, not via push.
  await desk.api(`asks/${thread_id}/reply`, {
    request_key: "build",
    body: "Build **42** passed.\n\nReady to deploy.",
  });
  await mailbox(page, "Inbox");
  await expect(row(page, proposal.title)).toBeVisible();
  // Opening the returned row immediately (within the 15s cache window) must
  // detect the newer row version/mailbox and fetch the agent's reply.
  await row(page, proposal.title)
    .getByRole("button", { name: /^(?:Unread\. )?Which rollout/ })
    .click();
  await expect(message).toBeVisible();
  const answer = page
    .getByRole("article")
    .getByRole("article")
    .filter({ hasText: "Ready to deploy." });
  await expect(answer.locator("strong")).toHaveText("42");
  await expect(answer.locator("p")).toHaveText([
    "Build 42 passed.",
    "Ready to deploy.",
  ]);
});

// Keeps the reader on a stale proposal. The shell reads the thread again after
// it recovers pending sends, and that read would otherwise race a revision.
async function holdableReads(page) {
  const active = new Set();
  let gate = null;
  await page.route("**/inbox/threads**", async (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    await gate;
    const read = route
      .fetch()
      .then((response) => route.fulfill({ response }))
      // The page aborts reads that a newer one replaces.
      .catch(() => {})
      .finally(() => active.delete(read));
    active.add(read);
  });
  return async function hold() {
    let release;
    gate = new Promise((resolve) => (release = resolve));
    await Promise.all(active);
    return release;
  };
}

test("an actual revision conflict clears the stale pick and keeps the draft", async ({
  page,
  desk,
}) => {
  const { thread_id } = await desk.ask(proposal);
  const hold = await holdableReads(page);
  await desk.open();
  const draft = "Only after the backup finishes.";
  await reply(page).fill(draft);
  const stale = page.getByRole("radio", { name: /Deploy everywhere/ });
  await expect(stale).toBeEnabled();
  const release = await hold();
  const revised = await desk.api(`asks/${thread_id}/revise`, {
    request_key: "replan",
    options: [{ id: "test", label: "Test in staging" }],
    recommendation: "test",
    body: "We have a new staging environment.",
  });
  expect(revised.proposal_revision).toBe(2);
  const conflict = page.waitForResponse(`**/inbox/threads/${thread_id}/decide`);
  await stale.click();
  const response = await conflict;
  expect(response.request().postDataJSON().proposal_revision).toBe(1);
  expect(response.status()).toBe(409);
  await expect(page.getByText(/your choice was not recorded/)).toBeVisible();
  release();
  const fresh = page.getByRole("radio", { name: /Test in staging/ });
  await expect(fresh).toBeEnabled();
  await expect(fresh).not.toBeChecked();
  await expect(stale).toHaveCount(0);
  await expect(reply(page)).toHaveValue(draft);
});

test("a tell appears only in FYI and can be resolved", async ({
  page,
  desk,
}) => {
  const title = "Backup complete";
  await desk.api("tells", {
    idempotency_key: "backup",
    title,
    body: "Stored **three** copies.\n\nVerification passed.",
  });
  await desk.open();
  await expect(zero(page)).toBeVisible();
  await expect(row(page, title)).toHaveCount(0);
  await mailbox(page, "FYI");
  await expect(row(page, title)).toBeVisible();
  const message = page.getByRole("article");
  await expect(message.locator("strong")).toHaveText("three");
  await expect(message.locator("p")).toHaveText([
    "Stored three copies.",
    "Verification passed.",
  ]);
  await page.getByRole("button", { name: "Resolve", exact: true }).click();
  await expect(row(page, title)).toHaveCount(0);
  await mailbox(page, "Done");
  await expect(row(page, title)).toBeVisible();
});

test("j and k move both selection and reader through Inbox", async ({
  page,
  desk,
}) => {
  const titles = [
    "Can we publish?",
    "Should we open registration?",
    "Is the preview ready?",
  ];
  for (const title of titles) await desk.ask({ title });
  await desk.open();
  const rows = page
    .getByRole("list", { name: "Thread list" })
    .getByRole("listitem");
  await expect(rows).toHaveCount(3);
  // Use the order on screen even if two inserts share a millisecond.
  const ordered = await rows.evaluateAll(
    (items, titles) =>
      items.map((item) =>
        titles.find((title) => item.textContent.includes(title)),
      ),
    titles,
  );
  expect([...ordered].sort()).toEqual([...titles].sort());
  for (const [key, index] of [
    ["", 0],
    ["j", 1],
    ["j", 2],
    ["k", 1],
    ["k", 0],
  ]) {
    if (key) await page.keyboard.press(key);
    const title = ordered[index];
    await expect(rows.nth(index).getByRole("button").first()).toHaveAttribute(
      "aria-current",
      "true",
    );
    await expect(
      page.getByRole("heading", { level: 1, name: title }),
    ).toBeVisible();
  }
});
