// @vitest-environment jsdom
import { cleanup, fireEvent, render } from "@testing-library/svelte";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  buildAccessDirectory,
  directoryGroups,
  directorySummary,
  entryMatches,
  grantDiff,
  hostNeighbours,
  isNotable,
  orderedGrants,
  pendingRequestsByPrincipal,
  tabCounts,
} from "../../src/lib/accessDirectory.js";
import { isPersonaActive } from "../../src/lib/accessPersonas.js";
import { listPrincipalsBounded } from "../../src/lib/authPrincipals.js";
import AgentDirectory from "../../src/lib/components/access/AgentDirectory.svelte";

const NOW = Date.parse("2026-11-05T12:00:00Z");
const MINUTE = 60 * 1000;
const DAY = 24 * 60 * MINUTE;
const ago = (ms) => new Date(NOW - ms).toISOString();

function agent(name, extra = {}) {
  return {
    id: `agent-${name}`,
    name,
    handle: `${name}.studio`,
    identity_kind: "derived",
    state: "",
    last_used_at: null,
    last_progress_at: null,
    active_run: null,
    revoked_at: null,
    archived_at: null,
    grants: [],
    ...extra,
  };
}

function host(agents, extra = {}) {
  return {
    id: "host-1",
    slug: "studio",
    display_name: "studio",
    os_user: "david",
    hostname: "studio",
    created_at: ago(30 * DAY),
    key_id: "hkey-1",
    discovered_adapters: ["codex"],
    excluded_names: [],
    revoked_at: null,
    agents,
    ...extra,
  };
}

const roster = [
  agent("codex", { last_used_at: ago(3 * DAY) }),
  agent("claude", { last_used_at: ago(2 * DAY), grants: ["access.admin"] }),
  agent("config-judge", { last_used_at: ago(12 * MINUTE) }),
  agent("triager", {
    last_used_at: ago(20 * DAY),
    grants: ["asks.triage"],
  }),
  agent("codex-spkfinal", { last_used_at: ago(9 * DAY) }),
  agent("codex-spkfinal-r2", { last_used_at: ago(20 * DAY) }),
  agent("never-used"),
  agent("waiting", { state: "waiting_on_human", last_used_at: ago(3 * DAY) }),
  agent("old-run", {
    archived_at: ago(3 * DAY),
    archived_reason: "manual",
    last_used_at: ago(40 * DAY),
  }),
  agent("gone", { revoked_at: ago(5 * DAY), last_used_at: ago(30 * DAY) }),
];

const other = host(
  [
    agent("grok-bot-pm", {
      id: "agent-grok-bot-pm",
      handle: "grok-bot-pm.grok-vm",
      last_used_at: ago(6 * MINUTE),
    }),
  ],
  { id: "host-2", slug: "grok-vm" },
);

function directory(extra = {}) {
  return buildAccessDirectory({
    hosts: [host(roster), other],
    now: NOW,
    ...extra,
  });
}

const names = (entries) => entries.map((entry) => entry.name);

/** An agent as an older core (or a withheld roster) returns it: no grants. */
function withoutGrants(row) {
  const copy = { ...row };
  delete copy.grants;
  return copy;
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("persona activity", () => {
  it("is per persona and never inferred from the host bridge", () => {
    // bridge_online and last_signal_at describe the host, not this persona.
    const bridged = agent("quiet", {
      bridge_online: true,
      last_signal_at: ago(60 * 1000),
    });
    expect(isPersonaActive(bridged, NOW)).toBe(false);
    expect(
      isPersonaActive(agent("x", { last_used_at: ago(6 * DAY) }), NOW),
    ).toBe(true);
    expect(
      isPersonaActive(agent("x", { last_used_at: ago(8 * DAY) }), NOW),
    ).toBe(false);
    expect(isPersonaActive(agent("x", { state: "working" }), NOW)).toBe(true);
  });
});

describe("access directory model", () => {
  it("takes grants from the roster, then the principal list, else unknown", () => {
    const older = withoutGrants(agent("older"));
    const entries = buildAccessDirectory({
      hosts: [
        host([older, agent("fresh"), { ...older, id: "agent-x", name: "x" }]),
      ],
      principals: [{ agent_id: "agent-older", grants: ["asks.triage"] }],
      now: NOW,
    });
    const byName = Object.fromEntries(entries.map((e) => [e.name, e]));
    expect(byName.older.grants).toEqual(["asks.triage"]);
    expect(byName.fresh.grants).toEqual([]);
    // Neither source says: unknown, never "holds nothing".
    expect(byName.x.grants).toBeNull();
  });

  it("classifies state, adapters and archive per agent", () => {
    const byName = Object.fromEntries(directory().map((e) => [e.name, e]));
    expect(byName.codex.adapter).toBe(true);
    expect(byName.claude.adapter).toBe(true);
    expect(byName["config-judge"].status).toBe("active");
    expect(byName["codex-spkfinal"].status).toBe("idle");
    expect(byName.waiting.status).toBe("waiting");
    expect(byName["old-run"].status).toBe("archived");
    expect(byName.gone.status).toBe("revoked");
    expect(byName.gone.archived).toBe(true);
  });

  it("puts power holders first in Overview, then what is busy today", () => {
    const entries = directory();
    const groups = directoryGroups(entries, "overview", {}, NOW);
    expect(groups.map((g) => g.key)).toEqual(["holding", "recent"]);
    // Highest risk first, then recency.
    expect(names(groups[0].entries)).toEqual(["claude", "triager"]);
    expect(names(groups[1].entries)).toEqual([
      "waiting",
      "grok-bot-pm",
      "config-judge",
    ]);
    expect(
      isNotable(
        entries.find((e) => e.name === "codex"),
        NOW,
      ),
    ).toBe(false);
  });

  it("counts every tab under the same search and filters", () => {
    const entries = directory();
    expect(tabCounts(entries, {}, NOW)).toEqual({
      overview: 5,
      active: 5,
      idle: 4,
      archived: 2,
    });
    expect(tabCounts(entries, { hostId: "host-2" }, NOW)).toEqual({
      overview: 1,
      active: 1,
      idle: 0,
      archived: 0,
    });
    expect(tabCounts(entries, { permission: "asks.triage" }, NOW).idle).toBe(1);
    expect(tabCounts(entries, { permission: "none" }, NOW).overview).toBe(3);
  });

  it("searches names, handles, hosts and permission words", () => {
    const [claude] = directory().filter((e) => e.name === "claude");
    expect(entryMatches(claude, "manage agent")).toBe(true);
    expect(entryMatches(claude, "manage access")).toBe(true);
    expect(entryMatches(claude, "access.admin")).toBe(true);
    expect(entryMatches(claude, "STUDIO")).toBe(true);
    expect(entryMatches(claude, "grok")).toBe(false);
  });

  it("includes a standalone agent so its grants can be edited", () => {
    const entries = buildAccessDirectory({
      hosts: [host(roster)],
      principals: [
        {
          agent_id: "agent-legacy-admin",
          username: "legacy-admin",
          principal_kind: "agent",
          grants: ["access.admin"],
        },
      ],
      now: NOW,
    });
    const legacy = entries.find((entry) => entry.id === "agent-legacy-admin");
    expect(legacy).toMatchObject({
      name: "legacy-admin",
      kind: "standalone",
      grants: ["access.admin"],
      hostSlug: "",
    });
    expect(entryMatches(legacy, "manage access")).toBe(true);
  });

  it("marks a pending, unexpired request on the agent that asked", () => {
    const requests = [
      {
        id: "r1",
        principal_id: "agent-grok-bot-pm",
        grants: ["asks.triage"],
        status: "pending",
        expires_at: ago(-DAY),
      },
      {
        id: "r2",
        principal_id: "agent-codex",
        grants: ["asks.triage"],
        status: "pending",
        expires_at: ago(MINUTE),
      },
    ];
    expect([...pendingRequestsByPrincipal(requests, NOW).keys()]).toEqual([
      "agent-grok-bot-pm",
    ]);
    const entries = directory({ requests });
    expect(entries.find((e) => e.name === "grok-bot-pm").request.id).toBe("r1");
    expect(entries.find((e) => e.name === "codex").request).toBeNull();
  });

  it("names the other agents that share a host key", () => {
    const entries = directory();
    const target = entries.find((e) => e.name === "config-judge");
    const near = hostNeighbours(entries, target, 2);
    expect(near.total).toBe(7);
    // Most recently used first: any of them could claim this name.
    expect(near.names).toEqual(["claude", "codex"]);
    expect(near.more).toBe(5);
    expect(near.names).not.toContain("config-judge");
  });

  it("diffs a selection and orders grants by risk", () => {
    expect(orderedGrants(["asks.triage", "access.admin", "x.custom"])).toEqual([
      "access.admin",
      "asks.triage",
      "x.custom",
    ]);
    expect(
      grantDiff(["asks.triage"], ["access.admin", "asks.answer_under_ruling"]),
    ).toEqual({
      added: ["access.admin", "asks.answer_under_ruling"],
      removed: ["asks.triage"],
    });
    expect(directorySummary(directory(), 2)).toBe(
      "2 hosts · 9 agents · 5 active this week · 2 hold permissions",
    );
  });
});

describe("bounded principal paging", () => {
  it("follows next_cursor to the end", async () => {
    const pages = {
      "": { principals: [{ agent_id: "a" }], next_cursor: "1" },
      1: { principals: [{ agent_id: "b" }], next_cursor: "2" },
      2: {
        principals: [{ agent_id: "c" }],
        active_human_principal_count: 3,
      },
    };
    const client = {
      listPrincipals: vi.fn(async ({ cursor = "" }) => pages[cursor]),
    };
    const result = await listPrincipalsBounded(client, { limit: 1 });
    expect(result.principals.map((p) => p.agent_id)).toEqual(["a", "b", "c"]);
    expect(result).toMatchObject({ complete: true, activeHumanCount: 3 });
  });

  it("stops at the page cap and says it is incomplete", async () => {
    let n = 0;
    const client = {
      listPrincipals: vi.fn(async () => ({
        principals: [{ agent_id: `p${n}` }],
        next_cursor: String(++n),
      })),
    };
    const result = await listPrincipalsBounded(client, { maxPages: 3 });
    expect(client.listPrincipals).toHaveBeenCalledTimes(3);
    expect(result.complete).toBe(false);
  });

  it("treats a repeated cursor as the end rather than looping", async () => {
    const client = {
      listPrincipals: vi.fn(async () => ({ principals: [], next_cursor: "x" })),
    };
    const result = await listPrincipalsBounded(client);
    expect(client.listPrincipals).toHaveBeenCalledTimes(2);
    expect(result.complete).toBe(true);
  });
});

describe("AgentDirectory", () => {
  function shown(container) {
    return [...container.querySelectorAll("[data-directory-agent]")].map(
      (row) => row.getAttribute("data-directory-agent"),
    );
  }

  it("opens on Overview and moves the long tail behind counted tabs", async () => {
    const onopen = vi.fn();
    const { container, getByRole } = render(AgentDirectory, {
      entries: directory(),
      hosts: [host(roster), other],
      now: NOW,
      onopen,
    });
    expect(shown(container)).toEqual([
      "claude.studio",
      "triager.studio",
      "waiting.studio",
      "grok-bot-pm.grok-vm",
      "config-judge.studio",
    ]);
    const idle = container.querySelector('[data-directory-tab="idle"]');
    expect(idle.textContent).toContain("4");
    await fireEvent.click(idle);
    expect(shown(container)).toContain("never-used.studio");
    expect(shown(container)).not.toContain("claude.studio");

    // One way in per row, naming the agent and its host.
    await fireEvent.click(
      getByRole("button", { name: "Edit access for never-used on studio" }),
    );
    expect(onopen).toHaveBeenCalledTimes(1);
    expect(onopen.mock.calls[0][0].id).toBe("agent-never-used");
  });

  it("searches every tab and says where a miss would match", async () => {
    const { container, getByPlaceholderText, getByText } = render(
      AgentDirectory,
      { entries: directory(), hosts: [host(roster), other], now: NOW },
    );
    await fireEvent.input(
      getByPlaceholderText("Search by agent, host or permission"),
      { target: { value: "spkfinal" } },
    );
    expect(shown(container)).toEqual([]);
    expect(
      container.querySelector("[data-directory-empty]").textContent,
    ).toContain("2 in Idle");
    await fireEvent.click(getByText("2 in Idle"));
    expect(shown(container)).toEqual([
      "codex-spkfinal.studio",
      "codex-spkfinal-r2.studio",
    ]);
  });

  it("lists archived agents with Restore for people only", async () => {
    const onrestore = vi.fn();
    const props = {
      entries: directory(),
      hosts: [host(roster), other],
      now: NOW,
      filters: { tab: "archived", query: "", hostId: "", permission: "" },
      onrestore,
    };
    const first = render(AgentDirectory, { ...props, canRestore: true });
    await fireEvent.click(
      first.getByRole("button", { name: "Restore old-run on studio" }),
    );
    expect(onrestore.mock.calls[0][0].name).toBe("old-run");
    // Revoked is permanent: no restore, no edit.
    const gone = first.container.querySelector(
      '[data-directory-agent="gone.studio"]',
    );
    expect(gone.querySelector("button")).toBeNull();
    first.unmount();
    const agentReader = render(AgentDirectory, { ...props, canRestore: false });
    expect(
      agentReader.container.querySelector("[data-persona-restore]"),
    ).toBeNull();
  });

  it("pages a long list instead of rendering every row", async () => {
    const many = Array.from({ length: 95 }, (_, i) =>
      agent(`idle-${String(i).padStart(3, "0")}`, {
        last_used_at: ago((10 + i) * DAY),
      }),
    );
    const { container } = render(AgentDirectory, {
      entries: buildAccessDirectory({ hosts: [host(many)], now: NOW }),
      hosts: [host(many)],
      now: NOW,
      filters: { tab: "idle", query: "", hostId: "", permission: "" },
    });
    expect(shown(container)).toHaveLength(40);
    const more = container.querySelector("[data-directory-more]");
    expect(more.textContent).toContain("55 not shown");
    await fireEvent.click(more);
    expect(shown(container)).toHaveLength(80);
  });

  it("keeps every holder in Overview but only ten busy agents", async () => {
    const busy = Array.from({ length: 15 }, (_, i) =>
      agent(`busy-${String(i).padStart(2, "0")}`, {
        last_used_at: ago((i + 1) * MINUTE),
      }),
    );
    const holders = Array.from({ length: 12 }, (_, i) =>
      agent(`holder-${String(i).padStart(2, "0")}`, {
        last_used_at: ago((20 + i) * DAY),
        grants: ["asks.triage"],
      }),
    );
    const roster = host([...busy, ...holders]);
    const { container } = render(AgentDirectory, {
      entries: buildAccessDirectory({ hosts: [roster], now: NOW }),
      hosts: [roster],
      now: NOW,
    });
    // 12 holders (all of them) + the first 10 busy agents.
    expect(shown(container)).toHaveLength(22);
    const more = container.querySelector('[data-directory-more="recent"]');
    expect(more.textContent.replace(/\s+/g, " ")).toContain(
      "Show 5 more · 5 not shown",
    );
    expect(
      container.querySelector('[data-directory-more="holding"]'),
    ).toBeNull();
    await fireEvent.click(more);
    expect(shown(container)).toHaveLength(27);
  });

  it("says when permissions could not be loaded instead of showing none", () => {
    const mystery = withoutGrants(
      agent("mystery", { last_used_at: ago(MINUTE) }),
    );
    const { container } = render(AgentDirectory, {
      entries: buildAccessDirectory({ hosts: [host([mystery])], now: NOW }),
      hosts: [host([mystery])],
      now: NOW,
    });
    expect(
      container.querySelector("[data-grants-load-error]").textContent,
    ).toContain("Couldn’t load permissions for 1 agent");
    expect(container.querySelector("[data-grants-unknown]")).not.toBeNull();
  });
});
