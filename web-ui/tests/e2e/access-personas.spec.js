import { expect, test } from "@playwright/test";

/**
 * Persona sprawl on Access: the directory keeps idle and archived personas
 * behind counted tabs, a person archives one from its panel and restores
 * another from Archived, and a grant is saved for exactly the agent named
 * in the panel, with the grants it showed as `expected_grants`.
 */

const DAY = 24 * 60 * 60 * 1000;
const ago = (ms) => new Date(Date.now() - ms).toISOString();
const json = (body, status = 200) => ({
  status,
  headers: { "content-type": "application/json" },
  body: JSON.stringify(body),
});

function agent(name, overrides = {}) {
  return {
    id: `agent-${name}`,
    ref: `actor:actor-${name}`,
    actor_id: `actor-${name}`,
    host_id: "host-1",
    host_slug: "studio",
    name,
    handle: `${name}.studio`,
    display_name: `${name} on studio`,
    identity_kind: "derived",
    state: "",
    bridge_online: false,
    current_card_ref: null,
    current_card_title: null,
    last_progress_note: null,
    last_progress_at: null,
    active_run: null,
    open_asks_count: 0,
    waiting_ask: null,
    last_signal_at: null,
    revoked_at: null,
    last_used_at: null,
    archived_at: null,
    archived_reason: null,
    grants: [],
    ...overrides,
  };
}

async function installStudio(page) {
  await page.addInitScript(() => {
    localStorage.setItem("workspaceTourSeen.local", "1");
  });
  await page.context().addCookies([
    {
      name: "anx_ui_session_local",
      value: "test-refresh-token",
      domain: "127.0.0.1",
      path: "/",
      httpOnly: true,
    },
  ]);
  const state = {
    agents: [
      agent("codex", { last_used_at: ago(3 * DAY) }),
      agent("config-judge", { last_used_at: ago(10 * 60 * 1000) }),
      agent("codex-spkfinal", { last_used_at: ago(9 * DAY) }),
      agent("codex-spkfinal-r2", { last_used_at: ago(20 * DAY) }),
      agent("grok-build", {
        archived_at: ago(3 * DAY),
        archived_reason: "inactive",
        last_used_at: ago(40 * DAY),
      }),
    ],
    calls: [],
    grantBodies: [],
    conflictOnce: null,
  };
  const hostBody = () => ({
    id: "host-1",
    ref: "host:host-1",
    handle: "studio",
    slug: "studio",
    display_name: "studio",
    os_user: "david",
    hostname: "studio.local",
    discovered_adapters: ["codex"],
    key_id: "hkey_1",
    excluded_names: [],
    agents: state.agents,
    created_at: "2026-10-10T10:00:00Z",
    revoked_at: null,
  });
  await page.route("**/auth/session", (route) =>
    route.fulfill(
      json({
        authenticated: true,
        agent: {
          agent_id: "agent-human",
          actor_id: "actor-human",
          username: "david@example.com",
          principal_kind: "human",
          auth_method: "passkey",
        },
      }),
    ),
  );
  await page.route("**/auth/principals?**", (route) =>
    route.fulfill(json({ principals: [], active_human_principal_count: 1 })),
  );
  await page.route(/\/auth\/principals\/[^/]+\/grants$/, (route) => {
    const id = decodeURIComponent(
      route.request().url().split("/principals/")[1].split("/")[0],
    );
    const body = route.request().postDataJSON();
    state.grantBodies.push({ id, ...body });
    const target = state.agents.find((row) => row.id === id);
    if (state.conflictOnce) {
      target.grants = state.conflictOnce;
      state.conflictOnce = null;
      return route.fulfill(
        json(
          {
            error: {
              code: "grants_conflict",
              message: "changed",
              details: { current_grants: target.grants },
            },
          },
          409,
        ),
      );
    }
    target.grants = body.grants;
    return route.fulfill(json({ principal_id: id, grants: body.grants }));
  });
  await page.route("**/auth/invites", (route) =>
    route.fulfill(json({ invites: [] })),
  );
  await page.route("**/auth/audit?**", (route) =>
    route.fulfill(json({ events: [] })),
  );
  await page.route("**/auth/access-requests", (route) =>
    route.fulfill(json({ requests: [] })),
  );
  await page.route("**/auth/hosts/enrollments/pending", (route) =>
    route.fulfill(json({ enrollments: [] })),
  );
  await page.route("**/auth/hosts/enrollment-tokens", (route) =>
    route.fulfill(json({ enrollment_tokens: [] })),
  );
  await page.route(/(?<!\/auth)\/hosts(\?.*)?$/, (route) =>
    route.fulfill(json({ hosts: [hostBody()] })),
  );
  await page.route(
    /\/hosts\/host-1\/agents\/[^/]+\/(archive|restore)$/,
    (route) => {
      const [, name, action] = route
        .request()
        .url()
        .match(/agents\/([^/]+)\/(archive|restore)$/);
      state.calls.push(`${action}:${name}`);
      state.agents = state.agents.map((row) =>
        row.name === name
          ? {
              ...row,
              archived_at:
                action === "archive" ? new Date().toISOString() : null,
              archived_reason: action === "archive" ? "manual" : null,
              grants: [],
            }
          : row,
      );
      return route.fulfill(json({ host: hostBody() }));
    },
  );
  await page.route(/\/agents$/, (route) =>
    route.fulfill(json({ agents: state.agents })),
  );
  return state;
}

test.describe("access directory", () => {
  test("archives from the panel and restores from Archived", async ({
    page,
  }) => {
    const state = await installStudio(page);
    await page.goto("/o/local/w/local/access?tab=agents");
    const main = page.getByRole("main");
    await expect(main.locator("[data-access-summary]")).toHaveText(
      "1 host · 4 agents · 2 active this week",
    );
    // Overview: only what matters today; the idle tail is a count.
    await expect(
      main.locator('[data-directory-agent="config-judge.studio"]'),
    ).toBeVisible();
    await expect(
      main.locator('[data-directory-agent="codex-spkfinal.studio"]'),
    ).toHaveCount(0);
    await expect(main.locator('[data-directory-tab="idle"]')).toContainText(
      "2",
    );

    await main.locator('[data-directory-tab="idle"]').click();
    await main
      .getByRole("button", {
        name: "Edit access for codex-spkfinal-r2 on studio",
      })
      .click();
    const panel = page.getByRole("dialog");
    await expect(panel).toHaveAttribute(
      "data-access-panel",
      "codex-spkfinal-r2.studio",
    );
    await panel
      .getByRole("button", { name: "Archive codex-spkfinal-r2" })
      .click();
    const confirm = panel.locator(
      '[data-persona-archive-confirm="codex-spkfinal-r2"]',
    );
    await expect(confirm).toContainText("loses access now");
    await confirm.getByRole("button", { name: "Archive", exact: true }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(
      main.locator('[data-directory-agent="codex-spkfinal-r2.studio"]'),
    ).toHaveCount(0);
    expect(state.calls).toEqual(["archive:codex-spkfinal-r2"]);

    await main.locator('[data-directory-tab="archived"]').click();
    await expect(main.locator("[data-archived-note]")).toContainText(
      "Auto-archived agents come back when they are used again",
    );
    await expect(
      main.locator('[data-directory-agent="grok-build.studio"]'),
    ).toContainText("Archived");
    await main
      .getByRole("button", { name: "Restore grok-build on studio" })
      .click();
    await expect(
      main.locator('[data-directory-agent="grok-build.studio"]'),
    ).toHaveCount(0);
    expect(state.calls).toEqual([
      "archive:codex-spkfinal-r2",
      "restore:grok-build",
    ]);
  });

  test("saves a grant for the one named agent and handles a conflict", async ({
    page,
  }) => {
    const state = await installStudio(page);
    await page.goto("/o/local/w/local/access?tab=agents");
    const main = page.getByRole("main");
    await main
      .getByRole("button", { name: "Edit access for config-judge on studio" })
      .click();
    const panel = page.getByRole("dialog");
    await expect(panel.locator("[data-shared-key-notice]")).toContainText(
      "Any process on studio",
    );

    // Someone else gives it a permission while this panel is open.
    state.conflictOnce = ["asks.answer_under_ruling"];
    await panel.locator('[data-grant-option="asks.triage"] input').check();
    await expect(
      panel.locator('[data-diff-added="asks.triage"]'),
    ).toBeVisible();
    await panel.getByRole("button", { name: "Save for config-judge" }).click();
    await expect(panel.locator('[data-save-state="conflict"]')).toContainText(
      "Someone changed config-judge’s permissions",
    );
    expect(state.grantBodies[0]).toMatchObject({
      id: "agent-config-judge",
      grants: ["asks.triage"],
      expected_grants: [],
    });
    // The list now shows what it holds; the reader's change is still staged.
    await expect(
      panel.locator('[data-grant-option="asks.answer_under_ruling"] input'),
    ).toBeChecked();
    await expect(
      panel.locator('[data-diff-added="asks.triage"]'),
    ).toBeVisible();

    // Saving again sends against what core now holds.
    await page.keyboard.press(
      process.platform === "darwin" ? "Meta+s" : "Control+s",
    );
    await expect(panel.locator('[data-save-state="saved"]')).toContainText(
      "Saved for config-judge",
    );
    expect(state.grantBodies[1]).toMatchObject({
      id: "agent-config-judge",
      expected_grants: ["asks.answer_under_ruling"],
    });
    expect(state.grantBodies[1].grants.sort()).toEqual([
      "asks.answer_under_ruling",
      "asks.triage",
    ]);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    const row = main.locator('[data-directory-agent="config-judge.studio"]');
    await expect(row.locator('[data-grant-chip="asks.triage"]')).toBeVisible();
    await expect(
      row.locator('[data-grant-chip="asks.answer_under_ruling"]'),
    ).toBeVisible();
  });
});
