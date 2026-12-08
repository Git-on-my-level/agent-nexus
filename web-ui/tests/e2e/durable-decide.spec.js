import { expect, test } from "@playwright/test";
import { LIST, URL, setup } from "./helpers/durable-decide.js";

/**
 * Durability of an Inbox reply. The draft and the send journal
 * (`inbox-thread-send` in inboxThreadSend.js) survive reload. A lost
 * confirmation retries the same request_key.
 */
const TEXT = "Use Monday. Keep the second region on Thursday.";
const json = (route, body, status = 200) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

async function records(page) {
  return page.evaluate(async () => {
    const store = await import("/src/lib/localWorkStore.js");
    const scope = await import("/src/lib/readerScope.js");
    return store.listLocalWork(scope.readerScopeKey(), "inbox-thread-send");
  });
}

const replyBox = (page) => page.getByRole("textbox", { name: "Reply" });

test("drafts restore after reload and in another tab", async ({
  page,
  context,
}) => {
  await setup(context, (route) =>
    json(route, { thread: { thread_id: "inbox-durable", mailbox: "waiting" } }),
  );
  await page.goto(URL);
  const reply = replyBox(page);
  await expect(reply).toBeVisible();
  await reply.fill(TEXT);
  await page.reload();
  await expect(replyBox(page)).toHaveValue(TEXT);
  await page.goto(LIST);
  await page.goto(URL);
  await expect(replyBox(page)).toHaveValue(TEXT);
  const other = await context.newPage();
  await other.goto(URL);
  await expect(other.getByRole("textbox", { name: "Reply" })).toHaveValue(TEXT);
});

test("a lost confirmation retries the same request_key", async ({
  page,
  context,
}) => {
  const bodies = [];
  await setup(context, async (route) => {
    const body = route.request().postDataJSON();
    bodies.push(body);
    if (bodies.length === 1)
      return json(route, { upstream: "cloudflare-secret-error-body" }, 524);
    return json(route, {
      thread: { thread_id: "inbox-durable", mailbox: "waiting" },
    });
  });
  await page.clock.install();
  await page.goto(URL);
  await replyBox(page).fill(TEXT);
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await page.clock.fastForward(20_000);
  await expect(page.locator("body")).not.toContainText(
    "cloudflare-secret-error-body",
  );
  await expect.poll(() => bodies.length).toBeGreaterThan(0);
  const key = bodies[0].request_key;
  expect(key).toBeTruthy();
  expect(bodies.every((body) => body.request_key === key)).toBe(true);
  expect(bodies[0].body).toBe(TEXT);
  await page.reload();
  await expect.poll(() => bodies.length).toBeGreaterThan(1);
  expect(bodies.at(-1).request_key).toBe(key);
  await expect.poll(async () => (await records(page)).length).toBe(0);
});
