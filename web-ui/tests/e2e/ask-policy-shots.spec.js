import { mkdirSync } from "node:fs";
import { expect, test } from "@playwright/test";
import { ACTOR, BRIEF, LIST, setup } from "./helpers/durable-decide.js";

/**
 * Ask policy on Decide, against a mocked core: an active policy v3, one
 * pending (relaxing) policy proposal, one pending ruling with a matcher and
 * its frozen preview, two active matcher rulings (one in shadow) and two
 * asks filed with policy findings. Screenshots go outside the repo into
 * `ASK_POLICY_SHOTS_DIR` when set, or into Playwright's output directory.
 */
const SHOTS = process.env.ASK_POLICY_SHOTS_DIR ?? "";
const BEFORE = /\/before\/?$/.test(SHOTS);
const DAY = 86_400_000;
const at = (days) => new Date(Date.now() + days * DAY).toISOString();

const json = (route, body, status = 200) =>
  route.fulfill({
    status,
    contentType: "application/json",
    body: JSON.stringify(body),
  });

const ask = (overrides) => ({
  ...BRIEF.decisions[0],
  created_at: at(-0.2),
  age_seconds: 4 * 3600,
  ...overrides,
});

const FINDINGS_ASK = ask({
  ref: "inbox:ask-publish",
  inbox_item_id: "ask-publish",
  event_ref: "event:ask-publish",
  title: "Approve the publish-only workflow edit in BasedHardware/omi",
  body: "The release workflow gains a publish step for tagged builds. Nothing else changes.",
  topic: "workflow-edit",
  requested_by: { id: "actor-hermes", display: "hermes", kind: "agent" },
  proposals: ["Approve", "Hold until Monday"],
  why_different:
    "The earlier ask covered the staging workflow. This one is the production publish job.",
  lint: {
    policy_version: 3,
    policy_ref: "ask-policy:v3",
    mode: "warn",
    blocked: false,
    findings: [
      {
        code: "missing_by",
        severity: "error",
        level: "warn",
        field: "by",
        message: "Supply an explicit decision deadline, such as 48h.",
      },
      {
        code: "too_long",
        severity: "error",
        level: "warn",
        field: "body",
        message:
          "Keep the reader-facing ask to 250 words and move technical detail into details.",
      },
      {
        code: "possible_duplicate",
        severity: "error",
        level: "enforce",
        field: "title",
        message:
          "You already have an open ask like this. Update it or explain what changed.",
        fix: { refs: ["event:ask-staging"] },
        waived: true,
      },
    ],
  },
});

const LINK_ASK = ask({
  ref: "inbox:ask-config",
  inbox_item_id: "ask-config",
  event_ref: "event:ask-config",
  title: "Merge config-judge's nightly config update",
  body: "config-judge proposes raising the cache TTL to 10 minutes.",
  topic: "config-merge",
  requested_by: { id: "actor-codex", display: "codex", kind: "agent" },
  proposals: ["Merge", "Leave it"],
  lint: {
    policy_version: 3,
    policy_ref: "ask-policy:v3",
    mode: "warn",
    blocked: false,
    findings: [
      {
        code: "review_link_required",
        severity: "error",
        level: "warn",
        field: "review_links",
        message: "Attach the pull request or preview to review.",
      },
      {
        code: "recently_skipped",
        severity: "info",
        level: "warn",
        message: "A human recently skipped a similar ask.",
      },
    ],
  },
});

const CLEAN_ASK = ask({ created_at: at(-1), age_seconds: 86_400 });

const MATCHER_RULING = {
  id: "ruling-pending",
  ruling_id: "R-20261128-02",
  content_digest: "R-20261128-02@8a6e4bc10f2d79c3",
  ref: "ruling:R-20261128-02",
  kind: "operating",
  status: "proposed",
  scope: "workspace",
  topic: "workflow-edit",
  question: "Publish-only workflow edits in BasedHardware repos",
  body: "Publish-only workflow edits in BasedHardware repositories are approved as a class. Check that the diff only adds or changes a publish step.",
  source_quote:
    "Publish-only workflow edits are fine. Stop asking me about each one.",
  source: "event:workflow-source",
  created_by: "actor-hermes",
  created_at: at(-0.1),
  uses: 0,
  active: false,
  matcher: {
    predicates: [
      { field: "by", op: "in", value: ["codex", "hermes"] },
      { field: "topic", op: "eq", value: "workflow-edit" },
      { field: "repo", op: "glob", value: "BasedHardware/*" },
    ],
    regex: "(?i)\\b(publish|release)\\b",
    regex_field: "title",
    effect: "surface",
    mode: "shadow",
    expires_at: at(60),
  },
  preview: {
    window: "90d",
    scanned: 212,
    matched: 12,
    share: 0.057,
    by_outcome: { answered: 5, skipped: 7 },
    answer_agreement: null,
    open_now: 2,
    examples: [
      "Approve publish step for omi release workflow",
      "Approve release workflow tweak in BasedHardware/omi-docs",
      "Publish-only change to the nightly workflow",
      "Approve publish job for tagged firmware builds",
      "Release workflow: add npm publish",
    ],
  },
};

const RULING_DECISION = ask({
  ref: `ruling:${MATCHER_RULING.ruling_id}`,
  inbox_item_id: `ruling:${MATCHER_RULING.ruling_id}`,
  kind: "ruling_proposal",
  title: MATCHER_RULING.question,
  body: MATCHER_RULING.body,
  requested_by: { id: "actor-hermes", display: "hermes", kind: "agent" },
  proposals: ["Confirm ruling"],
  ruling_proposal: MATCHER_RULING,
});

const RULES_V3 = {
  schema: 1,
  ask: {
    require: ["topic", "by", "default", "recommendation"],
    approval_topics: ["workflow-edit", "ui-approval", "config-merge"],
    review_link: { required_for: "approval" },
    max_title_chars: 100,
    max_words: 250,
    max_alternatives: 3,
    default_after: "48h",
    max_by: "14d",
    tone: "plain",
    batching: { min_group: 3, group_by: ["by", "topic"], level: "warn" },
  },
  lint: {
    mode: "warn",
    enforce_after: "2026-12-22",
    rules: { review_link_required: "enforce", possible_duplicate: "enforce" },
  },
  rulings: {
    auto_resolve: "off",
    max_history_share: 0.25,
    min_agreement: 0.8,
    max_active_matchers: 200,
  },
  learning: { agents_may_propose: true },
};

const NOTES_V3 = `I read these on my phone. Lead with the decision.
Never ask me to approve a PR without the link.
Group small config questions into one batch.`;

const RULES_V4 = {
  ...RULES_V3,
  ask: { ...RULES_V3.ask, require: ["topic", "default", "recommendation"] },
  lint: {
    ...RULES_V3.lint,
    rules: { review_link_required: "enforce", possible_duplicate: "warn" },
  },
};

const ACTIVE = {
  version: 3,
  status: "active",
  rules: RULES_V3,
  notes_md: NOTES_V3,
  digest: "9c1e44a0b2d7e811",
  base_version: 2,
  change_note: "Require review links for UI approvals.",
  relaxes: false,
  created_by: ACTOR,
  created_at: at(-6),
  decided_by: ACTOR,
  decided_at: at(-6),
};

const PROPOSED = {
  version: 4,
  status: "proposed",
  rules: RULES_V4,
  notes_md: `${NOTES_V3}
Config merges from config-judge can skip the deadline.`,
  digest: "41d0c3aa9e2b6f70",
  base_version: 3,
  change_note:
    "You skipped 9 of the last 11 config-merge asks that were flagged only for a missing deadline.",
  source_quote: "Stop nagging about deadlines on config merges.",
  evidence: ["event:skip-1", "event:skip-2"],
  relaxes: true,
  created_by: "actor-codex",
  created_at: at(-0.5),
};

const VERSIONS = [
  PROPOSED,
  ACTIVE,
  {
    ...ACTIVE,
    version: 2,
    status: "superseded",
    base_version: 1,
    change_note:
      "Ask for one batch when three or more questions share a topic.",
    created_at: at(-14),
    decided_at: at(-14),
  },
  {
    ...ACTIVE,
    version: 1,
    status: "superseded",
    base_version: 0,
    change_note: "Initialize solo-founder policy",
    created_at: at(-20),
    decided_at: at(-20),
  },
];

const RULINGS = [
  {
    id: "R-20261120-01",
    ruling_id: "R-20261120-01",
    ref: "ruling:R-20261120-01",
    kind: "operating",
    status: "active",
    scope: "workspace",
    topic: "config-merge",
    question: "Config-judge merges after 48 hours",
    body: "config-judge may merge its own config updates once they have waited 48 hours.",
    created_by: "actor-codex",
    created_at: at(-12),
    decided_at: at(-11),
    uses: 16,
    last_used_at: at(-2),
    active: true,
    matcher: {
      predicates: [
        { field: "by", op: "eq", value: "config-judge" },
        { field: "topic", op: "eq", value: "config-merge" },
      ],
      effect: "tell",
      mode: "live",
      expires_at: at(120),
    },
  },
  {
    id: "R-20261125-03",
    ruling_id: "R-20261125-03",
    content_digest: "R-20261125-03@28ad61fc7b3e9450",
    ref: "ruling:R-20261125-03",
    kind: "operating",
    status: "active",
    scope: "workspace",
    topic: "ui-approval",
    question: "UI approvals come with a preview link",
    body: "A UI approval always links the preview build it asks about.",
    created_by: "actor-hermes",
    created_at: at(-5),
    decided_at: at(-4),
    uses: 0,
    active: true,
    matcher: {
      predicates: [
        { field: "topic", op: "eq", value: "ui-approval" },
        { field: "resource_kind", op: "has", value: "preview" },
      ],
      effect: "surface",
      mode: "shadow",
      expires_at: at(90),
    },
    preview: {
      window: "90d",
      scanned: 180,
      matched: 9,
      share: 0.05,
      by_outcome: { answered: 8, skipped: 1 },
      open_now: 1,
      examples: ["Approve the new Decide header", "Approve onboarding copy"],
    },
  },
  {
    id: "ruling-utc",
    ref: "ruling:ruling-utc",
    kind: "answer",
    question: "Which timezone should reports use?",
    answer: "UTC",
    created_by: "actor-human",
    created_at: at(-30),
    uses: 4,
    active: true,
  },
];

async function mockWorkspace(context, overrides = {}) {
  await setup(context, (route) => route.abort());
  await context.route(
    (url) => url.pathname === "/auth/session",
    (route) =>
      json(route, {
        authenticated: true,
        agent: {
          agent_id: "ask-policy-reader",
          actor_id: ACTOR,
          principal_kind: "human",
        },
      }),
  );
  const requests = { put: [], confirm: [], reject: [], rulingConfirm: [] };
  const state = {
    active: ACTIVE,
    proposed: [PROPOSED],
    ruling: MATCHER_RULING,
    rulings: RULINGS,
    versions: VERSIONS,
    ...overrides,
  };
  await context.route(
    (url) => url.pathname === "/brief",
    (route) =>
      json(route, {
        ...BRIEF,
        generated_at: new Date().toISOString(),
        ask_policy: {
          version: state.active.version,
          digest: state.active.digest,
          rules: state.active.rules,
          notes_md: state.active.notes_md,
          lint: { mode: "warn", enforce_after: "2026-12-22" },
        },
        decisions: [
          FINDINGS_ASK,
          ...(state.ruling.status === "proposed" ? [RULING_DECISION] : []),
          LINK_ASK,
          CLEAN_ASK,
        ],
      }),
  );
  await context.route(
    (url) => url.pathname === "/ask-policy",
    (route) => {
      if (route.request().method() === "PUT") {
        const body = route.request().postDataJSON();
        requests.put.push(body);
        if (state.putStatus) {
          const status = state.putStatus;
          state.putStatus = 0;
          return json(
            route,
            { error: { code: "conflict", message: "stale base version" } },
            status,
          );
        }
        state.active = {
          ...ACTIVE,
          version:
            Math.max(
              state.active.version,
              ...state.versions.map((row) => row.version),
            ) + 1,
          base_version: body.base_version,
          rules: body.rules,
          notes_md: body.notes_md,
          change_note: body.change_note ?? "",
        };
        state.versions = [
          state.active,
          ...state.versions.map((row) =>
            row.status === "active" ? { ...row, status: "superseded" } : row,
          ),
        ];
        return json(route, state.active);
      }
      return json(route, {
        active: state.active,
        proposed: state.proposed,
        effective: { mode: "warn", enforce_in_effect: true },
      });
    },
  );
  await context.route(
    (url) => url.pathname === "/ask-policy/versions",
    (route) =>
      json(route, {
        versions: state.active.version ? state.versions : [],
        next_before: state.nextBefore,
      }),
  );
  await context.route(
    (url) => /^\/ask-policy\/\d+\/(confirm|reject)$/.test(url.pathname),
    (route) => {
      const [, version, verb] = new URL(route.request().url()).pathname.match(
        /^\/ask-policy\/(\d+)\/(confirm|reject)$/,
      );
      requests[verb].push(Number(version));
      state.proposed = [];
      const decided = {
        ...PROPOSED,
        status: verb === "confirm" ? "active" : "rejected",
      };
      if (verb === "confirm") state.active = decided;
      return json(route, decided);
    },
  );
  await context.route(
    (url) =>
      url.pathname === "/rulings" || url.pathname === "/rulings/projection",
    (route) => json(route, { rulings: state.rulings, source_revision: "1" }),
  );
  await context.route(
    (url) => /^\/rulings\/[^/]+\/confirm$/.test(url.pathname),
    (route) => {
      const body = route.request().postDataJSON();
      requests.rulingConfirm.push(body);
      const id = new URL(route.request().url()).pathname.split("/")[2];
      const ruling =
        state.rulings.find((row) => row.ruling_id === id) ?? state.ruling;
      const result = {
        ...ruling,
        status: "active",
        active: true,
        matcher: { ...ruling.matcher, mode: body.mode ?? "shadow" },
      };
      if (id === state.ruling.ruling_id) state.ruling = result;
      state.rulings = [
        result,
        ...state.rulings.filter((row) => row.ruling_id !== id),
      ];
      return json(route, { ruling: result });
    },
  );
  return { requests, state };
}

const VIEWPORTS = [
  { name: "390", width: 390, height: 844 },
  { name: "1280", width: 1280, height: 900 },
];
const SCHEMES = ["dark"];

for (const viewport of VIEWPORTS) {
  for (const scheme of SCHEMES) {
    test(`ask policy screenshots at ${viewport.name}px ${scheme}`, async ({
      page,
      context,
    }, testInfo) => {
      test.setTimeout(120_000);
      if (SHOTS) mkdirSync(SHOTS, { recursive: true });
      await page.emulateMedia({ colorScheme: scheme });
      await page.setViewportSize(viewport);
      await mockWorkspace(context);
      const shot = async (name, locator = null) => {
        const filename = `${name}-${viewport.name}-${scheme}.png`;
        const path = SHOTS
          ? `${SHOTS}/${filename}`
          : testInfo.outputPath(filename);
        const target =
          locator && (await locator.count()) ? locator.first() : null;
        const body = target
          ? await target.screenshot({ path, animations: "disabled" })
          : await page.screenshot({
              path,
              fullPage: true,
              animations: "disabled",
            });
        await testInfo.attach(name, { body, contentType: "image/png" });
      };
      const wide = viewport.width >= 1024;
      const card = (ref) =>
        page.locator(`[data-decision-ref="${ref}"]:visible`);

      await page.goto(LIST);
      const firstAsk = wide
        ? page.locator(`[data-decide-row="${FINDINGS_ASK.inbox_item_id}"]`)
        : card(FINDINGS_ASK.ref).first();
      await expect(firstAsk).toBeVisible();
      if (!BEFORE) {
        await expect(page.locator("html")).toHaveCSS("color-scheme", scheme);
        await expect(page.locator("[data-policy-proposal]")).toBeVisible();
      }
      await shot("decide-list");

      if (wide) await page.goto(`${LIST}?item=${FINDINGS_ASK.inbox_item_id}`);
      const findings = card(FINDINGS_ASK.ref);
      await expect(findings.first()).toBeVisible();
      const toggle = findings.locator("[data-ask-lint-toggle]");
      if (!BEFORE) {
        await expect(toggle).toHaveText(/3 policy warnings/);
        await toggle.click();
        await expect(
          findings.getByText("Filer says what changed"),
        ).toBeVisible();
      }
      await shot("ask-findings", findings);

      const linkAsk = card(LINK_ASK.ref);
      if (wide) await page.goto(`${LIST}?item=${LINK_ASK.inbox_item_id}`);
      if (!BEFORE) {
        await linkAsk.locator("[data-ask-lint-toggle]").click();
        await expect(
          linkAsk.getByText(/You recently skipped a similar ask/),
        ).toBeVisible();
      }
      await shot("ask-skipped", linkAsk);

      if (wide)
        await page.goto(
          `${LIST}?item=${encodeURIComponent(RULING_DECISION.inbox_item_id)}`,
        );
      const ruling = card(RULING_DECISION.ref);
      await expect(ruling.first()).toBeVisible();
      if (!BEFORE)
        await expect(ruling.first()).toContainText(
          "When codex or hermes asks about workflow-edit in a BasedHardware/* repo",
        );
      await shot("ruling-proposal", ruling);

      await page.goto(LIST);
      const proposal = page.locator("[data-policy-proposal]");
      if (!BEFORE) {
        await expect(proposal).toBeVisible();
        await expect(proposal).toContainText("Loosens");
      }
      await shot("policy-proposal", proposal);

      const rulingsToggle = page.locator("[data-standing-rulings-toggle]");
      await rulingsToggle.scrollIntoViewIfNeeded();
      await rulingsToggle.click();
      await expect(page.getByText(RULINGS[0].question)).toBeVisible();
      if (!BEFORE)
        await expect(
          page.locator(`[data-standing-ruling="${RULINGS[1].id}"]`),
        ).toContainText("Shadow");
      await shot("rulings", page.locator("[data-standing-rulings]"));

      await page.goto(`${LIST}/preferences`);
      if (!BEFORE)
        await expect(
          page.getByRole("heading", { name: "How I like to be asked" }),
        ).toBeVisible();
      if (!BEFORE) {
        await expect(page.getByLabel("Notes for agents")).toHaveValue(NOTES_V3);
        await expect(page.getByText("History", { exact: true })).toBeVisible();
        expect(
          await page.evaluate(() => document.documentElement.scrollWidth),
        ).toBeLessThanOrEqual(viewport.width);
      }
      await shot("preferences");

      if (!BEFORE) {
        await page.locator("summary", { hasText: "Advanced" }).click();
        await shot("preferences-advanced");
      }
    });
  }
}

test.describe("ask policy writes", () => {
  test.skip(BEFORE, "The before run only captures screenshots.");
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
  });

  test("saves notes and controls from the version it was edited from", async ({
    page,
    context,
  }, testInfo) => {
    const { requests } = await mockWorkspace(context);
    await page.goto(`${LIST}/preferences`);
    const notes = page.locator("[data-ask-policy-notes]");
    await expect(notes).toHaveValue(NOTES_V3);
    await notes.fill(`${NOTES_V3}\nSkip the pleasantries.`);
    await page.getByText("Enforce", { exact: true }).click();
    await page.locator("[data-ask-policy-words]").fill("180");
    // The draft survives a reload before it is sent.
    await page.reload();
    await expect(notes).toHaveValue(/Skip the pleasantries\.$/);
    await page.locator("[data-ask-policy-save]").click();
    await expect.poll(() => requests.put.length).toBe(1);
    expect(requests.put[0]).toMatchObject({
      base_version: 3,
      notes_md: `${NOTES_V3}\nSkip the pleasantries.`,
      rules: { lint: { mode: "enforce" }, ask: { max_words: 180 } },
    });
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
    await testInfo.attach("put", {
      body: JSON.stringify(requests.put[0], null, 2),
      contentType: "application/json",
    });
  });

  test("a newer version keeps the reader's text and saves from the latest", async ({
    page,
    context,
  }) => {
    const { requests, state } = await mockWorkspace(context);
    await page.goto(`${LIST}/preferences`);
    const notes = page.locator("[data-ask-policy-notes]");
    await expect(notes).toHaveValue(NOTES_V3);
    await notes.fill("Only ask me about money and access.");
    state.putStatus = 409;
    state.active = {
      ...ACTIVE,
      version: 5,
      base_version: 3,
      notes_md: "Someone else's notes.",
    };
    await page.locator("[data-ask-policy-save]").click();
    await expect(
      page.getByText("Someone saved these preferences"),
    ).toBeVisible();
    await expect(notes).toHaveValue("Only ask me about money and access.");
    await page.locator("[data-ask-policy-review]").click();
    await expect(page.locator("[data-ask-policy-conflict]")).toContainText(
      "Version 5 is in use now",
    );
    await expect(notes).toHaveValue("Only ask me about money and access.");
    await page.locator("[data-ask-policy-save]").click();
    await expect.poll(() => requests.put.length).toBe(2);
    expect(requests.put[1]).toMatchObject({
      base_version: 5,
      notes_md: "Only ask me about money and access.",
    });
  });

  test("starts from the solo-founder preset in one click", async ({
    page,
    context,
  }) => {
    const { requests } = await mockWorkspace(context, {
      active: {
        version: 0,
        status: "active",
        rules: { schema: 1, lint: { mode: "off" } },
        notes_md: "",
        digest: "0",
      },
      proposed: [],
    });
    await page.goto(`${LIST}/preferences`);
    await page.locator("[data-ask-policy-preset]").click();
    await expect.poll(() => requests.put.length).toBe(1);
    expect(requests.put[0]).toMatchObject({
      base_version: 0,
      change_note: "Start from the solo-founder preset",
      rules: {
        lint: { mode: "warn", rules: { review_link_required: "enforce" } },
        ask: { max_words: 250 },
      },
    });
  });

  test("confirms a policy proposal, a shadow ruling and a go-live", async ({
    page,
    context,
  }) => {
    const { requests } = await mockWorkspace(context);
    await page.goto(LIST);
    await page.locator("[data-policy-confirm]").click();
    await expect.poll(() => requests.confirm).toEqual([4]);
    await expect(page.locator("[data-policy-proposal]")).toHaveCount(0);

    await page.goto(
      `${LIST}?item=${encodeURIComponent(RULING_DECISION.inbox_item_id)}`,
    );
    await page.getByRole("button", { name: "Confirm as shadow only" }).click();
    await expect.poll(() => requests.rulingConfirm.length).toBe(1);
    expect(requests.rulingConfirm[0]).toMatchObject({
      mode: "shadow",
      expected_content_digest: MATCHER_RULING.content_digest,
      expected_status: "proposed",
    });

    await page.locator("[data-standing-rulings-toggle]").click();
    const shadow = page.locator(`[data-standing-ruling="${RULINGS[1].id}"]`);
    await shadow.locator("[data-standing-ruling-live]").click();
    await expect.poll(() => requests.rulingConfirm.length).toBe(2);
    expect(requests.rulingConfirm[1]).toMatchObject({
      mode: "live",
      expected_content_digest: RULINGS[1].content_digest,
      expected_status: "active",
    });
    await expect(shadow).toHaveAttribute("data-ruling-mode", "live");
  });

  test("confirms a proposal directly in live mode", async ({
    page,
    context,
  }) => {
    const { requests } = await mockWorkspace(context);
    await page.goto(
      `${LIST}?item=${encodeURIComponent(RULING_DECISION.inbox_item_id)}`,
    );
    await page.getByRole("button", { name: "Confirm", exact: true }).click();
    await expect
      .poll(() => requests.rulingConfirm)
      .toMatchObject([
        {
          mode: "live",
          expected_content_digest: MATCHER_RULING.content_digest,
          expected_status: "proposed",
        },
      ]);
    await page.locator("[data-standing-rulings-toggle]").click();
    await expect(
      page.locator(`[data-standing-ruling="${MATCHER_RULING.id}"]`),
    ).toHaveAttribute("data-ruling-mode", "live");
  });

  test("names the saver when the workspace can resolve them", async ({
    page,
    context,
  }) => {
    const { state } = await mockWorkspace(context);
    await page.goto(`${LIST}/preferences`);
    const summary = page.locator("[data-ask-policy-summary]");
    await expect(summary).toContainText("by Reader");
    state.active = { ...ACTIVE, decided_by: "unresolved-actor-id" };
    await page.reload();
    await expect(summary).toContainText("by someone");
  });

  test("reviews a stale restore against current preferences before sending again", async ({
    page,
    context,
  }) => {
    const { requests, state } = await mockWorkspace(context);
    await page.goto(`${LIST}/preferences`);
    await page.locator('[data-policy-restore="2"]').click();
    const review = page.getByRole("group", { name: "Restore version 2" });
    await expect(review).toContainText("over version 3");
    state.putStatus = 409;
    state.active = {
      ...ACTIVE,
      version: 5,
      base_version: 3,
      rules: { ...ACTIVE.rules, lint: { mode: "enforce" } },
      notes_md: "New notes from someone else.",
    };
    await review.getByRole("button", { name: "Restore", exact: true }).click();
    const history = page.getByRole("region", { name: "History" });
    await expect(
      history.getByRole("button", { name: "Review the latest" }),
    ).toBeVisible();
    await expect(
      history.getByRole("button", { name: "Retry send" }),
    ).toHaveCount(0);
    await page.reload();
    await history.getByRole("button", { name: "Review the latest" }).click();
    await expect(review).toContainText("over version 5");
    await expect(review).toContainText(
      "This restore loosens your preferences.",
    );
    await expect(review).toContainText("New notes from someone else.");
    expect(requests.put).toHaveLength(1);
    await review.getByRole("button", { name: "Restore", exact: true }).click();
    await expect.poll(() => requests.put.length).toBe(2);
    expect(requests.put[1]).toMatchObject({
      base_version: 5,
      change_note: "Restore v2",
    });
    await expect(page.locator("[data-ask-policy-summary]")).toContainText(
      "Version 6",
    );
  });

  test("keeps the new policy controls at least 44 pixels tall on mobile", async ({
    page,
    context,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockWorkspace(context, { nextBefore: 1 });
    await page.goto(LIST);
    const link = page.getByRole("link", {
      name: "How I like to be asked",
      exact: true,
    });
    const atLeast44 = async (locator) => {
      await expect(locator).toBeVisible();
      expect((await locator.boundingBox()).height).toBeGreaterThanOrEqual(44);
    };
    await atLeast44(link);
    await link.click();
    for (const label of ["Off", "Warn", "Enforce"]) {
      await atLeast44(
        page.locator("label").filter({
          has: page.getByRole("radio", { name: label, exact: true }),
        }),
      );
    }
    await atLeast44(page.locator('input[type="date"]'));
    await atLeast44(page.getByRole("spinbutton"));
    await atLeast44(page.getByRole("button", { name: "Show older versions" }));
  });

  test("keeps invalid rules inline and restores history as a new version", async ({
    page,
    context,
  }) => {
    const { requests } = await mockWorkspace(context);
    await page.goto(`${LIST}/preferences`);
    await page.getByText("Advanced", { exact: true }).click();
    const rules = page.getByLabel("Rules as JSON");
    await expect(rules).toHaveValue(JSON.stringify(RULES_V3, null, 2));
    await rules.fill('{"schema":1,"lint":null}');
    await expect(page.locator("#ask-policy-rules-error")).toHaveText(
      "lint must be an object.",
    );
    await expect(page.locator("[data-ask-policy-save]")).toBeDisabled();
    await page.getByRole("button", { name: "Discard changes" }).click();

    await page.locator('[data-policy-restore="2"]').click();
    await page
      .getByRole("group", { name: "Restore version 2" })
      .getByRole("button", { name: "Restore", exact: true })
      .click();
    await expect.poll(() => requests.put.length).toBe(1);
    expect(requests.put[0]).toMatchObject({
      base_version: 3,
      change_note: "Restore v2",
    });
    await expect(page.locator("[data-ask-policy-summary]")).toContainText(
      "Version 5",
    );
  });
});
