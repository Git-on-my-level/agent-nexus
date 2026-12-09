import { describe, expect, it } from "vitest";

import {
  agentActivity,
  agentCountsByHost,
  agentPath,
  agentPresentationState,
  agentRowModel,
  agentRuntimeLabel,
  groupAgentsByState,
  inboxAskPath,
  isActiveAgentState,
  listedAgents,
  matchesAgentFilter,
  pageGroups,
  quietAgentsByMachine,
  rosterSummary,
  runDuration,
  runLabel,
  titleFromCardRef,
  workingAgentCount,
} from "../../src/lib/agentPresence.js";

const NOW = Date.parse("2026-09-27T12:00:00Z");
const ago = (minutes) => new Date(NOW - minutes * 60_000).toISOString();

function agent(name, state, overrides = {}) {
  return {
    id: `agent-${name}`,
    actor_id: `actor-${name}`,
    host_id: "host-1",
    host_slug: "workstation-a",
    name,
    handle: `${name}.workstation-a`,
    display_name: `${name} on workstation-a`,
    identity_kind: "derived",
    state,
    bridge_online: false,
    current_card_ref: null,
    current_card_title: null,
    last_progress_note: null,
    last_progress_at: null,
    active_run: null,
    open_asks_count: 0,
    last_signal_at: ago(5),
    revoked_at: null,
    ...overrides,
  };
}

describe("agent roster model", () => {
  it("groups by state in core precedence and drops revoked agents", () => {
    const groups = groupAgentsByState([
      agent("a", "stale"),
      agent("b", "working"),
      agent("c", "waiting_on_human"),
      agent("d", "idle", { revoked_at: ago(1) }),
    ]);
    // An agent with no recent signal and nothing riding on it is offline,
    // not stale: see the split in `agentPresence.js`.
    expect(groups.map((group) => group.key)).toEqual([
      "waiting_on_human",
      "working",
      "offline",
    ]);
    expect(groups[0].label).toBe("Waiting on you");
  });

  it("orders working agents by run time, then waiting agents by ask age", () => {
    const [working] = groupAgentsByState([
      agent("short", "working", {
        active_run: { run_id: "1", adapter: "codex", duration_seconds: 60 },
      }),
      agent("long", "working", {
        active_run: { run_id: "2", adapter: "codex", duration_seconds: 900 },
      }),
    ]);
    expect(working.agents.map((a) => a.name)).toEqual(["long", "short"]);

    const ask = (minutes) => ({
      id: `evt-${minutes}`,
      inbox_item_id: `inbox:ask:t:evt-${minutes}`,
      title: "Ask",
      severity: null,
      created_at: ago(minutes),
    });
    const [waiting] = groupAgentsByState([
      agent("new", "waiting_on_human", { waiting_ask: ask(5) }),
      agent("old", "waiting_on_human", { waiting_ask: ask(90) }),
    ]);
    expect(waiting.agents.map((a) => a.name)).toEqual(["old", "new"]);
  });

  it("describes a waiting agent by its oldest open ask and links to the Inbox", () => {
    const model = agentRowModel(
      agent("omar", "waiting_on_human", {
        open_asks_count: 2,
        waiting_ask: {
          id: "e1",
          inbox_item_id: "inbox:ask:t:e1",
          title: "Confirm 20-minute quest path",
          kind: "ask",
          severity: "high",
          subject_title: "Lock hub quest path",
          created_at: ago(192),
        },
      }),
      { now: NOW },
    );
    expect(model.ask.title).toBe("Confirm 20-minute quest path");
    expect(model.ask.severity).toBe("high");
    expect(model.ask.subjectTitle).toBe("Lock hub quest path");
    expect(model.ask.href).toBe("/inbox/inbox%3Aask%3At%3Ae1");
    expect(model.duration).toBe("3h 12m");
    expect(model.moreAsks).toBe(1);
  });

  it("links to Decide while the inbox projection catches up", () => {
    expect(inboxAskPath({ id: "e1", inbox_item_id: null })).toBe("/inbox");
  });

  it("describes a working agent by task, quoted note and run time", () => {
    const model = agentRowModel(
      agent("leo", "working", {
        current_card_ref: "card:tune-combat",
        current_card_title: "Tune core combat loop",
        last_progress_note: "Parry window at 120 ms",
        last_progress_at: ago(6),
        active_run: {
          run_id: "r1",
          adapter: "codex",
          model: "sol",
          duration_seconds: 840,
        },
      }),
      // Read two minutes ago: run time counts forward from core's value.
      { now: NOW, loadedAt: NOW - 120_000 },
    );
    expect(model.task).toEqual({
      title: "Tune core combat loop",
      ref: "card:tune-combat",
    });
    expect(model.note).toMatchObject({
      text: "Parry window at 120 ms",
      age: "6m",
    });
    expect(model.duration).toBe("16m");
    expect(model.durationTitle).toBe("Run time");
  });

  it("tells an identity that never checked in from one that is simply off", () => {
    expect(
      agentRowModel(agent("pm", "stale", { last_signal_at: null }), {
        now: NOW,
      }).headline,
    ).toBe("Never checked in");
    // Silent for two days, but holding nothing: not running is the whole fact.
    expect(
      agentRowModel(agent("pm", "stale", { last_signal_at: ago(60 * 50) }), {
        now: NOW,
      }).headline,
    ).toBe("Not running");
  });

  it("splits the silence whether core names it or leaves it empty", () => {
    // `commandcenter/roster.go` seeds every row with "stale"; an older or
    // partial response can leave it empty. Both are the same fact.
    for (const reported of ["stale", ""]) {
      expect(
        agentPresentationState(
          agent("pm", reported, { last_signal_at: ago(60 * 50) }),
        ),
      ).toBe("offline");
    }
  });

  it("calls a silence stale only when work is riding on it", () => {
    const silent = { state: "stale", last_signal_at: ago(60 * 50) };
    expect(agentPresentationState(agent("pm", "stale", silent))).toBe(
      "offline",
    );
    expect(
      agentPresentationState(
        agent("pm", "stale", {
          ...silent,
          current_card_ref: "card:tune-combat",
          current_card_title: "Tune core combat loop",
        }),
      ),
    ).toBe("stale");
    expect(
      agentPresentationState(
        agent("pm", "stale", {
          ...silent,
          active_run: { adapter: "codex", model: null, duration_seconds: 60 },
        }),
      ),
    ).toBe("stale");
    // A silence with a card under it says what is at stake.
    expect(
      agentRowModel(
        agent("pm", "stale", {
          ...silent,
          current_card_ref: "card:tune-combat",
          current_card_title: "Tune core combat loop",
        }),
        { now: NOW },
      ).headline,
    ).toBe("No signal for 2d 2h on this initiative");
  });

  it("counts never-checked-in identities apart from the agents that exist", () => {
    const summary = rosterSummary([
      agent("a", "working"),
      agent("b", "stale", { last_signal_at: ago(60 * 50) }),
      agent("c", "stale", { last_signal_at: null }),
      agent("d", "stale", { last_signal_at: null }),
    ]);
    expect(summary).toMatchObject({
      total: 2,
      working: 1,
      offline: 1,
      inactiveTotal: 2,
      inactive: 2,
    });
  });

  it("folds never-checked-in identities into one collapsed group", () => {
    const groups = groupAgentsByState([
      agent("a", "working"),
      agent("b", "stale", { last_signal_at: null }),
    ]);
    const folded = groups.find((group) => group.key === "inactive");
    expect(folded?.collapsed).toBe(true);
    expect(folded?.label).toBe("Inactive identities");
    expect(folded?.agents).toHaveLength(1);
  });

  it("names the runtime from the active run or an adapter name only", () => {
    expect(
      agentRuntimeLabel(
        agent("leo", "working", {
          active_run: { adapter: "codex", model: "sol", duration_seconds: 1 },
        }),
      ),
    ).toBe("codex sol");
    expect(agentRuntimeLabel(agent("claude", "idle"))).toBe("claude");
    expect(agentRuntimeLabel(agent("reviewer", "idle"))).toBe("");
  });

  it("counts working agents for the nav badge", () => {
    const agents = [
      agent("a", "working"),
      agent("b", "working", { revoked_at: ago(1) }),
      agent("c", "waiting_on_human"),
    ];
    expect(workingAgentCount(agents)).toBe(1);
    expect(rosterSummary(agents)).toMatchObject({
      total: 2,
      working: 1,
      waiting_on_human: 1,
    });
  });

  it("links agents by handle and runs by launcher id", () => {
    expect(agentPath(agent("codex", "idle"))).toBe(
      "/agents/codex.workstation-a",
    );
    expect(runLabel({ id: "uuid", external_id: "exec-42" })).toBe("exec-42");
    expect(runDuration({ started_at: ago(71), ended_at: null }, NOW)).toBe(
      "1h 11m",
    );
  });

  it("merges notes and messages newest first with card titles", () => {
    const entries = agentActivity({
      notes: [{ text: "note", at: ago(10), card_ref: "card:a" }],
      messages: [
        {
          id: "e1",
          ts: ago(2),
          payload: { text: "message", subject_ref: "card:fix-the-thing" },
          run_attribution: { run_id: "r1" },
        },
        { id: "e2", ts: ago(1), payload: { text: "  " } },
      ],
    });
    expect(entries.map((entry) => entry.kind)).toEqual(["message", "note"]);
    expect(entries[0].runAttribution).toEqual({ run_id: "r1" });
    expect(titleFromCardRef("card:fix-the-thing")).toBe("Fix the thing");
    expect(
      titleFromCardRef("card:a", new Map([["card:a", "Known title"]])),
    ).toBe("Known title");
  });
});

describe("agents page filters", () => {
  const roster = [
    agent("claude", "working"),
    agent("hermes", "idle", {
      host_id: "host-2",
      host_slug: "omi-control-01",
      handle: "hermes.omi-control-01",
      display_name: "hermes on omi-control-01",
      current_card_title: "Settings issue",
    }),
    agent("old", "", { last_signal_at: ago(3000) }),
    agent("never", "", { last_signal_at: null }),
    agent("held", "", {
      last_signal_at: ago(3000),
      current_card_ref: "card:x",
    }),
    agent("solo", "", {
      host_id: null,
      host_slug: null,
      last_signal_at: ago(10),
    }),
    agent("gone", "idle", { revoked_at: ago(1) }),
  ];

  it("leads with waiting, working and idle", () => {
    expect(isActiveAgentState("idle")).toBe(true);
    expect(isActiveAgentState("stale")).toBe(false);
    expect(listedAgents(roster).map((a) => a.name)).not.toContain("gone");
  });

  it("matches the parsed name, host, initiative and machine", () => {
    const names = (filter) =>
      roster.filter((a) => matchesAgentFilter(a, filter)).map((a) => a.name);
    expect(names({ q: "@herm" })).toEqual(["hermes"]);
    expect(names({ q: "omi-control" })).toEqual(["hermes"]);
    expect(names({ q: "settings" })).toEqual(["hermes"]);
    expect(names({ host: "host-2" })).toEqual(["hermes"]);
    expect(names({ host: "omi-control-01", q: "claude" })).toEqual([]);
  });

  it("folds the quiet tail by machine, stale first, standalone last", () => {
    const groups = quietAgentsByMachine(listedAgents(roster));
    expect(groups.map((g) => g.host)).toEqual(["workstation-a", ""]);
    expect(groups[0].agents.map((a) => a.name)).toEqual([
      "held",
      "old",
      "never",
    ]);
    expect(groups[1].agents.map((a) => a.name)).toEqual(["solo"]);
  });

  it("pages grouped rows without empty groups", () => {
    const groups = quietAgentsByMachine(listedAgents(roster));
    const page = pageGroups(groups, 2);
    expect(page.total).toBe(4);
    expect(page.shown).toBe(2);
    expect(page.groups).toHaveLength(1);
    expect(page.groups[0].agents.map((a) => a.name)).toEqual(["held", "old"]);
    expect(pageGroups(groups, 50).groups).toHaveLength(2);
  });

  it("counts agents per machine", () => {
    const counts = agentCountsByHost(roster);
    expect(counts.get("host-1")).toBe(4);
    expect(counts.get("host-2")).toBe(1);
  });
});
