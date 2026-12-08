import { expect, test } from "@playwright/test";
import { ACTOR, BRIEF, LIST, setup } from "./helpers/durable-decide.js";

const id = "R-20261127-01";
const ref = `ruling:${id}`;
const title = "Use the new host routing rule";
const ruling = {
  ruling_id: id,
  status: "proposed",
  scope: "account",
  topic: "routing",
  question: title,
  content_digest: `${id}@1234567890abcdef`,
  source_quote: "Use the enrolled host.",
  relations: [{ kind: "supersedes", ruling_id: "R-20261126-08" }],
};

const json = (route, body, status = 200) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

test("one tap confirms a ruling and retries the saved key after a lost receipt", async ({
  page,
  context,
}, testInfo) => {
  await setup(context, (route) => route.abort());
  await context.route("**/auth/session", (route) =>
    json(route, {
      authenticated: true,
      agent: {
        agent_id: "agent-durable-e2e",
        actor_id: ACTOR,
        username: "reader",
        principal_kind: "human",
        auth_method: "passkey",
      },
    }),
  );
  await page.setViewportSize({ width: 1280, height: 900 });
  const requests = [];
  let confirmed = false;
  await context.route(
    (url) => url.pathname === "/brief",
    (route) =>
      json(route, {
        ...BRIEF,
        generated_at: new Date().toISOString(),
        decisions: confirmed
          ? []
          : [
              {
                ...BRIEF.decisions[0],
                ref,
                inbox_item_id: ref,
                kind: "ruling_proposal",
                title,
                body: "Send work to the host enrolled for this workspace.",
                proposals: ["Confirm ruling"],
                ruling_proposal: ruling,
              },
            ],
      }),
  );
  await context.route(`**/rulings/${id}/confirm`, (route) => {
    requests.push(route.request().postDataJSON());
    if (requests.length === 1) return route.abort("timedout");
    confirmed = true;
    return json(route, { ruling: { ...ruling, status: "active" } });
  });
  await page.goto(LIST);
  const button = page.getByRole("button", { name: "Confirm ruling" });
  await expect(button).toBeVisible();
  await expect(page.getByRole("blockquote")).toContainText(ruling.source_quote);
  await expect(page.locator("[data-decide-pick]")).toHaveCount(0);
  await testInfo.attach("ruling-decision", {
    body: await page.screenshot(),
    contentType: "image/png",
  });
  await button.click();
  await expect.poll(() => requests.length).toBe(1);
  expect(requests[0].idempotency_key).toBeTruthy();
  await page.reload();
  await expect.poll(() => requests.length, { timeout: 15_000 }).toBe(2);
  expect(requests[1]).toEqual(requests[0]);
  await expect(page.locator("[data-decide-row]")).toHaveCount(0);
});

const rulingDecision = (current) => ({
  ...BRIEF.decisions[0],
  ref,
  inbox_item_id: ref,
  kind: "ruling_proposal",
  title: current.question,
  body: current.body || "Send work to the host enrolled for this workspace.",
  proposals: ["Confirm ruling"],
  ruling_proposal: current,
});

for (const { button, action, status, proposal } of [
  {
    button: "Dismiss proposal",
    action: "revoke",
    status: "revoked",
    proposal: ruling,
  },
  {
    button: "Reject",
    action: "revoke",
    status: "revoked",
    proposal: {
      ...ruling,
      content_digest: `${id}@abcdef1234567890`,
      matcher: {
        predicates: [{ field: "topic", op: "eq", value: "routing" }],
        effect: "surface",
        mode: "shadow",
      },
    },
  },
  {
    button: "Confirm ruling",
    action: "confirm",
    status: "active",
    proposal: ruling,
  },
]) {
  test(`${button} keeps the proposal out of Decide when reloading before the brief refresh finishes`, async ({
    page,
    context,
  }) => {
    await setup(context, (route) => route.abort());
    await context.route("**/auth/session", (route) =>
      json(route, {
        authenticated: true,
        agent: {
          agent_id: "agent-durable-e2e",
          actor_id: ACTOR,
          username: "reader",
          principal_kind: "human",
          auth_method: "passkey",
        },
      }),
    );
    let decided = false;
    let finishReads;
    const resumeReads = new Promise((resolve) => {
      finishReads = resolve;
    });
    await context.route(
      (url) => url.pathname === "/brief",
      async (route) => {
        if (decided) {
          await resumeReads;
          try {
            await json(route, BRIEF);
          } catch {
            /* Reload or teardown already closed the request. */
          }
          return;
        }
        return json(route, {
          ...BRIEF,
          decisions: [BRIEF.decisions[0], rulingDecision(proposal)],
        });
      },
    );
    await context.route(`**/rulings/${id}/${action}`, (route) => {
      expect(route.request().method()).toBe("POST");
      decided = true;
      return json(route, { ruling: { ...proposal, id, status } });
    });

    try {
      await page.goto(`${LIST}?item=${encodeURIComponent(ref)}`);
      const row = page.locator(`[data-decision-ref="${ref}"]`);
      await expect(row).toBeVisible();
      const refreshing = page.waitForRequest(
        (request) => decided && new URL(request.url()).pathname === "/brief",
      );
      await page.getByRole("button", { name: button, exact: true }).click();
      await refreshing;
      await page.reload();
      await expect(page.getByText(BRIEF.decisions[0].title)).toBeVisible();
      await expect(row).toHaveCount(0);
    } finally {
      finishReads();
    }
  });
}

const conflicts = [
  {
    name: "an equivalent answer",
    status: "active",
    code: "ruling_already_decided",
  },
  {
    name: "a different answer",
    status: "revoked",
    code: "ruling_already_decided",
    message: "This proposal is closed.",
  },
  {
    name: "a revised proposal",
    status: "proposed",
    code: "ruling_changed",
    message: "This proposal changed after you chose to confirm it.",
  },
  {
    name: "a withdrawn proposal",
    status: "withdrawn",
    code: "not_found",
    message: "This proposal is no longer available.",
  },
];

for (const scenario of conflicts) {
  test(`reconciles a saved confirmation against ${scenario.name}`, async ({
    page,
    context,
  }) => {
    await setup(context, (route) => route.abort());
    await context.route("**/auth/session", (route) =>
      json(route, {
        authenticated: true,
        agent: {
          agent_id: "agent-durable-e2e",
          actor_id: ACTOR,
          username: "reader",
          principal_kind: "human",
          auth_method: "passkey",
        },
      }),
    );
    let current = ruling;
    const requests = [];
    await context.route(
      (url) => url.pathname === "/brief",
      (route) =>
        json(route, {
          ...BRIEF,
          decisions:
            current.status === "proposed"
              ? [BRIEF.decisions[0], rulingDecision(current)]
              : BRIEF.decisions,
        }),
    );
    await context.route(
      (url) => decodeURIComponent(url.pathname) === `/brief/decisions/${ref}`,
      (route) =>
        current.status === "withdrawn"
          ? json(route, { error: { code: "not_found" } }, 404)
          : json(route, { decision: rulingDecision(current) }),
    );
    await context.route(`**/rulings/${id}/confirm`, (route) => {
      requests.push(route.request().postDataJSON());
      if (requests.length > 1) {
        current = { ...current, status: "active" };
        return json(route, { ruling: current });
      }
      current = { ...ruling, status: scenario.status };
      if (scenario.code === "ruling_changed")
        current = {
          ...current,
          content_digest: `${id}@fedcba0987654321`,
          question: "Revised routing rule",
          body: "Use a different host.",
        };
      return json(
        route,
        { error: { code: scenario.code } },
        current.status === "withdrawn" ? 404 : 409,
      );
    });

    await page.setViewportSize({ width: 1280, height: 900 });
    await page.goto(`${LIST}?item=${encodeURIComponent(ref)}`);
    const count = page.locator("[data-decide-count]");
    await expect(count).toHaveText("2");
    await page.getByRole("button", { name: "Confirm ruling" }).click();
    await expect.poll(() => requests.length).toBe(1);
    expect(requests[0]).toMatchObject({
      expected_content_digest: ruling.content_digest,
      expected_status: "proposed",
    });
    const unsent = page.locator("[data-unsent-indicator]");
    if (scenario.message) {
      await expect(unsent).toContainText("1 unsent");
      await expect(count).toHaveText(
        scenario.status === "proposed" ? "2" : "1",
      );
      await page.reload();
      await unsent.locator("summary").click();
      await expect(unsent.getByText(scenario.message)).toBeVisible();
      await expect(
        unsent.getByRole("button", { name: "Retry send" }),
      ).toHaveCount(0);
      if (scenario.status === "proposed")
        await expect(unsent.getByText("Use a different host.")).toBeVisible();
      await unsent
        .getByRole("button", { name: "Discard saved confirmation" })
        .click();
      await expect(unsent).toHaveCount(0);
      expect(requests).toHaveLength(1);
      if (scenario.status === "proposed") {
        await expect(count).toHaveText("2");
        await page.getByRole("button", { name: "Confirm ruling" }).click();
        await expect(count).toHaveText("1");
        expect(requests[1].expected_content_digest).toBe(
          current.content_digest,
        );
        expect(requests[1].idempotency_key).not.toBe(
          requests[0].idempotency_key,
        );
      }
    }
    await expect(count).toHaveText("1");
    await expect(unsent).toHaveCount(0);
    await page.reload();
    await expect(count).toHaveText("1");
    await expect(unsent).toHaveCount(0);
    expect(requests).toHaveLength(scenario.status === "proposed" ? 2 : 1);
  });
}

test("standing rulings restart pagination when the revision changes", async ({
  page,
  context,
}, testInfo) => {
  await setup(context, (route) => route.abort());
  await context.route("**/auth/session", (route) =>
    json(route, {
      authenticated: true,
      agent: {
        agent_id: "agent-durable-e2e",
        actor_id: ACTOR,
        username: "reader",
        principal_kind: "human",
        auth_method: "passkey",
      },
    }),
  );
  const calls = [];
  const row = (label) => ({
    id,
    kind: "operating",
    question: label,
    active: true,
  });
  await context.route(
    (url) =>
      url.pathname === "/rulings" || url.pathname === "/rulings/projection",
    (route) => {
      const after = new URL(route.request().url()).searchParams.get("after");
      calls.push(after);
      if (calls.length === 1) {
        return json(route, {
          rulings: [row("Original ruling page")],
          source_revision: "1.0",
          next_cursor: "first",
        });
      }
      return json(route, {
        rulings: [row(after ? "Mixed revision page" : "Refreshed ruling page")],
        source_revision: "2.0",
      });
    },
  );
  await page.goto(LIST);
  await page.getByRole("button", { name: /Standing rulings/ }).click();
  await expect(page.getByText("Original ruling page")).toBeVisible();
  await page.getByRole("button", { name: "Load more rulings" }).click();
  await expect(page.getByText("Refreshed ruling page")).toBeVisible();
  await expect(page.getByText("Mixed revision page")).toHaveCount(0);
  await expect(page.getByText("Original ruling page")).toHaveCount(0);
  expect(calls).toEqual([null, "first", null]);
  await testInfo.attach("ruling-revision", {
    body: JSON.stringify(calls),
    contentType: "application/json",
  });
});
