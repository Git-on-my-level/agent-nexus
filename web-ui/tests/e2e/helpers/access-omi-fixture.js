/**
 * An omi-scale Access workspace, mocked at the HTTP boundary.
 *
 * Seven hosts, about 800 agent rows: 91 active, about 485 idle, 219 archived
 * and a few revoked, a handful holding grants, three pending agent requests
 * and one pending machine. Names, ages and grants are generated from a fixed
 * seed so two runs (before and after a change) photograph the same workspace.
 *
 * Every field the current Access page or core returns is present, including
 * the roster `grants`, `last_used_at` and archive fields, so a screenshot
 * compares designs rather than missing data.
 */

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

function mulberry32(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const STEMS = [
  "codex-spk",
  "claude-task",
  "grok-review",
  "omi-ingest",
  "ck-audit",
  "release-check",
  "triage-bot",
  "docs-sync",
  "eval-run",
  "pr-review",
  "omi-labeler",
  "bench-runner",
];

/** host slug, os user, hostname, active, idle, archived, revoked, named rows */
const HOSTS = [
  {
    slug: "omi-control-01",
    os: "omi",
    hostname: "omi-control-01.internal",
    adapters: ["codex", "claude"],
    active: 25,
    idle: 90,
    archived: 40,
    revoked: 1,
    named: [
      { name: "omi", grants: ["asks.triage"], used: 25 * MINUTE },
      { name: "ck-omi-audit", grants: [], used: 18 * MINUTE },
      { name: "omi-release-bot", grants: [], used: 2 * HOUR },
      { name: "codex", grants: [], used: 40 * MINUTE },
    ],
  },
  {
    slug: "grok-bot-vm-52282403",
    os: "grok",
    hostname: "grok-bot-vm-52282403.c.omi-prod.internal",
    adapters: ["codex"],
    active: 18,
    idle: 70,
    archived: 30,
    revoked: 1,
    named: [
      { name: "grok-bot-pm", grants: [], used: 6 * MINUTE },
      { name: "grok-bot-dev", grants: [], used: 3 * HOUR },
      { name: "codex", grants: [], used: 9 * HOUR },
    ],
  },
  {
    slug: "davids-macbook-pro-local",
    os: "david",
    hostname: "Davids-MacBook-Pro.local",
    adapters: ["claude", "codex", "cursor"],
    active: 22,
    idle: 150,
    archived: 60,
    revoked: 1,
    named: [
      { name: "claude", grants: ["access.admin"], used: 3 * HOUR },
      { name: "codex", grants: [], used: 5 * HOUR },
      { name: "cursor", grants: [], used: 2 * DAY },
    ],
  },
  {
    slug: "m4-air",
    os: "david",
    hostname: "m4-air.local",
    adapters: ["claude", "codex"],
    active: 4,
    idle: 45,
    archived: 20,
    revoked: 0,
    named: [
      { name: "claude", grants: ["access.admin"], used: 12 * DAY },
      { name: "codex", grants: [], used: 4 * DAY },
    ],
  },
  {
    slug: "davids-mac-mini-m4",
    os: "david",
    hostname: "Davids-Mac-mini.local",
    adapters: ["claude"],
    active: 3,
    idle: 40,
    archived: 20,
    revoked: 0,
    named: [
      {
        name: "duty-officer",
        grants: ["access.admin"],
        used: 21 * DAY,
      },
      { name: "claude", grants: [], used: 3 * DAY },
    ],
  },
  {
    slug: "ci-runner-03",
    os: "runner",
    hostname: "ip-10-0-3-17.eu-west-1.compute.internal",
    adapters: ["generic"],
    active: 9,
    idle: 30,
    archived: 20,
    revoked: 1,
    named: [{ name: "generic", grants: [], used: 30 * MINUTE }],
  },
  {
    slug: "omi-staging-02",
    os: "omi",
    hostname: "omi-staging-02.internal",
    adapters: ["codex"],
    active: 10,
    idle: 60,
    archived: 29,
    revoked: 0,
    named: [
      {
        name: "omi-nightly-eval-and-regression-sweeper-long",
        grants: ["asks.answer_under_ruling"],
        used: 50 * MINUTE,
      },
    ],
  },
];

function summary(host, name, overrides = {}) {
  const id = `agent-${host.slug}-${name}`;
  return {
    grants: [],
    id,
    ref: `actor:actor-${host.slug}-${name}`,
    actor_id: `actor-${host.slug}-${name}`,
    host_id: `host-${host.slug}`,
    host_slug: host.slug,
    name,
    handle: `${name}.${host.slug}`,
    display_name: `${name} on ${host.slug}`,
    identity_kind: "derived",
    state: "idle",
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
    ...overrides,
  };
}

/**
 * @param {{ now?: number }} [options]
 */
export function buildOmiAccessFixture({ now = Date.now() } = {}) {
  const random = mulberry32(52282403);
  const ago = (ms) => new Date(now - ms).toISOString();
  const pick = (list) => list[Math.floor(random() * list.length)];
  const hosts = [];
  for (const [index, spec] of HOSTS.entries()) {
    const used = new Set();
    const agents = [];
    const add = (name, overrides) => {
      used.add(name);
      agents.push(summary(spec, name, overrides));
    };
    for (const named of spec.named) {
      const recent = named.used <= 7 * DAY;
      add(named.name, {
        grants: [...named.grants],
        last_used_at: ago(named.used),
        state: named.used < HOUR ? "working" : recent ? "idle" : "stale",
        bridge_online: named.used < HOUR,
      });
    }
    const fresh = () => {
      let name = "";
      do {
        const suffix = pick(["-r", "-v", "-"]);
        name = `${pick(STEMS)}${suffix}${1 + Math.floor(random() * 4800)}`;
      } while (used.has(name));
      return name;
    };
    const activeLeft =
      spec.active - spec.named.filter((n) => n.used <= 7 * DAY).length;
    for (let i = 0; i < activeLeft; i += 1) {
      const minutes = 2 + Math.floor(random() * 6 * 24 * 60);
      add(fresh(), {
        last_used_at: ago(minutes * MINUTE),
        state: minutes < 30 ? "working" : "idle",
        bridge_online: minutes < 30,
        open_asks_count: random() < 0.08 ? 1 : 0,
      });
    }
    const idleLeft =
      spec.idle - spec.named.filter((n) => n.used > 7 * DAY).length;
    for (let i = 0; i < idleLeft; i += 1) {
      const never = random() < 0.12;
      add(fresh(), {
        last_used_at: never ? null : ago((8 + random() * 52) * DAY),
        state: "stale",
      });
    }
    for (let i = 0; i < spec.archived; i += 1) {
      const manual = random() < 0.15;
      add(fresh(), {
        last_used_at: ago((31 + random() * 60) * DAY),
        archived_at: ago((1 + random() * 40) * DAY),
        archived_reason: manual ? "manual" : "inactive",
        state: "inactive",
      });
    }
    for (let i = 0; i < spec.revoked; i += 1) {
      add(fresh(), {
        last_used_at: ago((20 + random() * 30) * DAY),
        revoked_at: ago((2 + random() * 10) * DAY),
        state: "offline",
      });
    }
    agents.sort((a, b) => a.name.localeCompare(b.name));
    hosts.push({
      id: `host-${spec.slug}`,
      ref: `host:host-${spec.slug}`,
      handle: spec.slug,
      slug: spec.slug,
      display_name: spec.slug,
      os_user: spec.os,
      hostname: spec.hostname,
      discovered_adapters: spec.adapters,
      key_id: `hkey_${(index + 1).toString(16).padStart(4, "0")}6ecc6649-91e8-46cf-9e5b`,
      excluded_names: index === 1 ? ["cursor"] : [],
      agents,
      created_at: ago((90 - index * 9) * DAY),
      revoked_at: null,
    });
  }

  const agentByHandle = new Map(
    hosts.flatMap((host) => host.agents.map((agent) => [agent.handle, agent])),
  );
  const request = (id, handle, grants, reason, age) => {
    const agent = agentByHandle.get(handle);
    return {
      id,
      principal_id: agent.id,
      actor_id: agent.actor_id,
      username: agent.handle,
      grant: grants[0],
      grants,
      reason,
      status: "pending",
      created_at: ago(age),
      expires_at: new Date(now - age + 14 * DAY).toISOString(),
      request_event_ref: `event:evt-${id}`,
      inbox_item_id: `inbox:review:thread-${id}:${id}:evt-${id}`,
    };
  };
  const requests = [
    request(
      "areq-grok-bot-pm",
      "grok-bot-pm.grok-bot-vm-52282403",
      ["asks.triage"],
      "I run the nightly backlog sweep for omi. I need to merge duplicate asks and fix their titles before David's morning review.",
      38 * MINUTE,
    ),
    request(
      "areq-ck-omi-audit",
      "ck-omi-audit.omi-control-01",
      ["asks.triage", "asks.answer_under_ruling"],
      "Audit follow-ups keep waiting on questions the standing rulings already answer.",
      3 * HOUR,
    ),
    request(
      "areq-omi-release-bot",
      "omi-release-bot.omi-control-01",
      ["access.admin"],
      "Approve CI hosts that the release pipeline enrolls.",
      26 * HOUR,
    ),
  ];

  const enrollments = [
    {
      id: "henr_omi_build",
      user_code: "J6FA-N4XI",
      requested_slug: "omi-build-04",
      os_user: "builder",
      hostname: "omi-build-04.internal",
      discovered_adapters: ["codex", "generic"],
      adoption_names: [],
      requesting_ip: "203.0.113.17",
      status: "pending",
      expires_at: new Date(now + 8 * MINUTE).toISOString(),
      created_at: ago(2 * MINUTE),
    },
  ];

  const humans = [
    {
      agent_id: "agent-human-david",
      actor_id: "actor-human-david",
      username: "david@omi.example",
      principal_kind: "human",
      auth_method: "passkey",
      created_at: ago(120 * DAY),
      last_seen_at: ago(2 * MINUTE),
      updated_at: ago(2 * MINUTE),
      revoked: false,
      grants: ["access.admin", "asks.triage", "asks.answer_under_ruling"],
      auth_admin: false,
    },
    {
      agent_id: "agent-human-maya",
      actor_id: "actor-human-maya",
      username: "maya@omi.example",
      principal_kind: "human",
      auth_method: "passkey",
      created_at: ago(60 * DAY),
      last_seen_at: ago(3 * DAY),
      updated_at: ago(3 * DAY),
      revoked: false,
      grants: ["access.admin", "asks.triage", "asks.answer_under_ruling"],
      auth_admin: false,
    },
  ];
  const agentPrincipals = hosts.flatMap((host) =>
    host.agents.map((agent, i) => ({
      agent_id: agent.id,
      actor_id: agent.actor_id,
      username: agent.handle,
      principal_kind: "agent",
      auth_method: "host_assertion",
      created_at: ago((100 - i * 0.1) * DAY),
      last_seen_at: agent.last_used_at ?? "",
      updated_at: agent.last_used_at ?? ago(100 * DAY),
      revoked: Boolean(agent.revoked_at),
      grants: [...agent.grants],
      auth_admin: agent.grants.includes("access.admin"),
    })),
  );
  // Newest first, as core lists them.
  const principals = [
    ...humans,
    ...agentPrincipals
      .slice()
      .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)),
    {
      agent_id: "agent-legacy-hermes",
      actor_id: "actor-legacy-hermes",
      username: "legacy-hermes",
      principal_kind: "agent",
      auth_method: "public_key",
      created_at: ago(200 * DAY),
      last_seen_at: ago(40 * DAY),
      updated_at: ago(40 * DAY),
      revoked: false,
      grants: [],
      auth_admin: false,
    },
  ];

  const audit = [
    [
      "access_request_submitted",
      "grok-bot-pm.grok-bot-vm-52282403",
      38 * MINUTE,
    ],
    ["host_enroll_started", "", 2 * MINUTE],
    ["agent_grants_changed", "omi.omi-control-01", 2 * DAY],
    ["host_agent_archived", "", 3 * DAY],
    ["derived_agent_created", "", 4 * DAY],
  ].map(([event_type, handle, age], i) => {
    const agent = handle ? agentByHandle.get(handle) : null;
    return {
      event_id: `authevt_omi_${i}`,
      event_type,
      occurred_at: ago(age),
      actor_agent_id:
        event_type === "agent_grants_changed" ? "agent-human-david" : agent?.id,
      actor_actor_id:
        event_type === "agent_grants_changed"
          ? "actor-human-david"
          : agent?.actor_id,
      subject_agent_id: agent?.id,
      subject_actor_id: agent?.actor_id,
      metadata: {
        host_id: "host-omi-control-01",
        name: "codex-spk-r12",
        grants: ["asks.triage"],
        previous_grants: [],
        request_id: "areq-grok-bot-pm",
      },
    };
  });

  return { hosts, requests, enrollments, principals, audit, now };
}

const json = (route, status, body) =>
  route.fulfill({
    status,
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body),
  });

/**
 * Install the fixture behind every route the Access page and shell read.
 * Returns the mutable state so a test can inspect calls or change it.
 *
 * @param {import("@playwright/test").Page} page
 * @param {ReturnType<typeof buildOmiAccessFixture>} fixture
 */
export async function installOmiAccessApi(page, fixture) {
  const state = { ...fixture, calls: [], principalPageSize: 200 };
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
  await page.route("**/auth/session", (route) =>
    json(route, 200, {
      authenticated: true,
      agent: {
        agent_id: "agent-human-david",
        actor_id: "actor-human-david",
        username: "david@omi.example",
        principal_kind: "human",
        auth_method: "passkey",
      },
    }),
  );
  await page.route(/\/auth\/principals(\?.*)?$/, (route) => {
    const url = new URL(route.request().url());
    const limit = Number(
      url.searchParams.get("limit") || state.principalPageSize,
    );
    const offset = Number(url.searchParams.get("cursor") || 0);
    state.calls.push(`principals:${offset}`);
    const page = state.principals.slice(offset, offset + limit);
    const next =
      offset + limit < state.principals.length ? String(offset + limit) : "";
    return json(route, 200, {
      principals: page,
      next_cursor: next,
      active_human_principal_count: 2,
    });
  });
  await page.route(/\/auth\/principals\/[^/]+\/grants$/, (route) => {
    const id = decodeURIComponent(
      route.request().url().split("/principals/")[1].split("/")[0],
    );
    const body = route.request().postDataJSON() ?? {};
    state.calls.push(`grants:${id}:${(body.grants ?? []).join(",")}`);
    let current = [];
    for (const host of state.hosts) {
      for (const agent of host.agents) {
        if (agent.id === id) current = agent.grants;
      }
    }
    if (
      Array.isArray(body.expected_grants) &&
      [...body.expected_grants].sort().join(",") !==
        [...current].sort().join(",")
    ) {
      return json(route, 409, {
        error: {
          code: "grants_conflict",
          message: "grants changed since they were read",
          details: { current_grants: current },
        },
      });
    }
    for (const host of state.hosts) {
      for (const agent of host.agents) {
        if (agent.id === id) agent.grants = [...body.grants];
      }
    }
    return json(route, 200, { principal_id: id, grants: body.grants });
  });
  await page.route(/\/auth\/invites$/, (route) =>
    json(route, 200, { invites: [] }),
  );
  await page.route(/\/auth\/audit(\?.*)?$/, (route) =>
    json(route, 200, { events: state.audit, next_cursor: "" }),
  );
  await page.route(/\/auth\/admins(\?.*)?$/, (route) =>
    json(route, 200, { admins: [], next_cursor: "", has_more: false }),
  );
  await page.route(/\/auth\/access\/summary$/, (route) =>
    json(route, 200, {
      pending_count: state.requests.length + state.enrollments.length,
      pending_access_request_count: state.requests.length,
      pending_host_enrollment_count: state.enrollments.length,
    }),
  );
  await page.route(/\/auth\/access-requests$/, (route) =>
    json(route, 200, { requests: state.requests }),
  );
  await page.route(
    /\/auth\/access-requests\/[^/]+\/(approve|deny)$/,
    (route) => {
      const [, id, action] = route
        .request()
        .url()
        .match(/access-requests\/([^/]+)\/(approve|deny)$/);
      state.calls.push(`${action}:${id}`);
      const request = state.requests.find((entry) => entry.id === id);
      state.requests = state.requests.filter((entry) => entry.id !== id);
      if (request && action === "approve") {
        for (const host of state.hosts) {
          for (const agent of host.agents) {
            if (agent.id === request.principal_id) {
              agent.grants = [...new Set([...agent.grants, ...request.grants])];
            }
          }
        }
      }
      return json(route, 200, {
        request: {
          ...request,
          status: action === "approve" ? "approved" : "denied",
        },
      });
    },
  );
  await page.route(/\/auth\/hosts\/enrollments\/pending$/, (route) =>
    json(route, 200, { enrollments: state.enrollments }),
  );
  await page.route(/\/auth\/hosts\/enrollment-tokens$/, (route) =>
    json(route, 200, { enrollment_tokens: [] }),
  );
  await page.route(/(?<!\/auth)\/hosts(\?.*)?$/, (route) => {
    state.calls.push("hosts");
    return json(route, 200, { hosts: state.hosts });
  });
  await page.route(/(?<!\/auth)\/hosts\/bridge-status$/, (route) =>
    json(route, 200, {
      as_of: new Date().toISOString(),
      hosts: state.hosts.map((host) => ({
        host_id: host.id,
        revoked_at: null,
        bridge: null,
        agents: [],
        agents_truncated: false,
      })),
    }),
  );
  await page.route(/\/agents(\?.*)?$/, (route) =>
    json(route, 200, {
      agents: state.hosts.flatMap((host) =>
        host.agents.filter((agent) => !agent.archived_at),
      ),
    }),
  );
  return state;
}
