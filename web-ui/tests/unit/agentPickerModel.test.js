import { describe, expect, it } from "vitest";
import {
  matchesAgent,
  mentionMatches,
  mergeSearchHits,
  pickerGroups,
  rankAgents,
  searchNote,
  truncationNote,
} from "../../src/lib/agentPickerModel.js";

const agent = (id, name, host, wake_state, extra = {}) => ({
  id,
  display: `${name} on ${host}`,
  host,
  wake_state,
  ...extra,
});

const roster = [
  agent("a1", "a1", "dev-laptop", "offline"),
  agent("a2", "a2", "dev-laptop", "offline"),
  agent("cl1", "claude", "omi-control-01", "online"),
  agent("cl2", "claude", "dev-laptop", "answer_only"),
  agent("he", "hermes", "omi-control-01", "online", {
    last_signal_at: "2026-12-08T10:00:00Z",
  }),
  agent("ck", "ck-omi-audit", "omi-control-01", "online", {
    active_run: { started_at: "2026-12-08T09:00:00Z" },
  }),
];

describe("rankAgents", () => {
  it("puts the recipient, then the owner, then online before offline", () => {
    const ids = rankAgents(roster, { pinnedId: "a2", ownerId: "cl2" }).map(
      (a) => a.id,
    );
    expect(ids).toEqual(["a2", "cl2", "he", "ck", "cl1", "a1"]);
  });
});

describe("pickerGroups", () => {
  it("folds offline agents into one collapsed group", () => {
    const m = pickerGroups(roster);
    expect(m.groups.map((g) => [g.id, g.rows.length, g.collapsed])).toEqual([
      ["online", 3, false],
      ["later", 1, false],
      ["offline", 2, true],
    ]);
    expect(m.visible.map((r) => r.id)).toEqual(["he", "ck", "cl1", "cl2"]);
    expect(m.offlineCount).toBe(2);
    expect(m.showFilter).toBe(false);
  });

  it("opens offline agents when asked or while filtering", () => {
    expect(
      pickerGroups(roster, { showOffline: true }).visible.map((r) => r.id),
    ).toContain("a1");
    const filtered = pickerGroups(roster, { q: "a1" });
    expect(filtered.visible.map((r) => r.id)).toEqual(["a1"]);
  });

  it("leads with the current recipient without a header", () => {
    const m = pickerGroups(roster, { pinnedId: "a1" });
    expect(m.groups[0]).toMatchObject({ id: "lead", label: "" });
    expect(m.groups[0].rows.map((r) => r.id)).toEqual(["a1"]);
  });

  it("renders every picker host tag at full contrast", () => {
    const rows = pickerGroups(roster).visible;
    expect(rows.find((r) => r.id === "cl1")).toMatchObject({
      name: "claude",
      host: "omi-control-01",
      strong: true,
    });
    expect(rows.find((r) => r.id === "he").strong).toBe(true);
  });

  it("shows the filter box only for a long roster", () => {
    const many = Array.from({ length: 9 }, (_, i) =>
      agent(`x${i}`, `x${i}`, "h", "online"),
    );
    expect(pickerGroups(many).showFilter).toBe(true);
  });
});

describe("filter and mentions", () => {
  it("matches name, host and short host", () => {
    expect(matchesAgent(roster[2], "omi-con")).toBe(true);
    expect(matchesAgent(roster[2], "@cla")).toBe(true);
    expect(matchesAgent(roster[2], "zzz")).toBe(false);
  });

  it("offers every host's claude for @cl, online first", () => {
    expect(mentionMatches(roster, "cl").map((a) => a.id)).toEqual([
      "cl1",
      "cl2",
    ]);
    expect(mentionMatches(roster, "claude.dev").map((a) => a.id)).toEqual([
      "cl2",
    ]);
  });

  it("is honest when the server capped the roster", () => {
    expect(truncationNote(42)).toBe("");
    expect(truncationNote(100)).toBe("Type to narrow · first 100 agents shown");
  });

  it("states the exact total when the server sends one", () => {
    expect(truncationNote(100, 825)).toBe("Type to search all 825 agents");
    expect(truncationNote(42, 42)).toBe("");
    expect(truncationNote(100, 100)).toBe("");
  });

  it("describes a pending or partial server search", () => {
    expect(searchNote({ pending: true, rosterTotal: 825 })).toBe(
      "Searching all 825 agents…",
    );
    expect(searchNote({ pending: true })).toBe("Searching all agents…");
    expect(searchNote({ count: 100, total: 240, truncated: true })).toBe(
      "Showing 100 of 240 matches · keep typing",
    );
    expect(searchNote({ count: 3, total: 3 })).toBe("");
  });

  it("adds server search hits the cached roster lacks", () => {
    const cached = [agent("a", "codex", "m5", "online")];
    const hits = [
      agent("a", "codex", "m5", "online"),
      agent("z", "zeta", "m1", "offline"),
    ];
    expect(mergeSearchHits(cached, hits).map((a) => a.id)).toEqual(["a", "z"]);
    expect(
      pickerGroups(mergeSearchHits(cached, hits), { q: "zeta" }).visible.map(
        (r) => r.id,
      ),
    ).toEqual(["z"]);
  });

  it("matches and labels a host by its friendly display name", () => {
    const renamed = agent("r", "codex", "workstation-pro-local", "online", {
      host_display: "build-box",
    });
    expect(matchesAgent(renamed, "build-box")).toBe(true);
    expect(pickerGroups([renamed]).visible[0].hostLabel).toBe("build-box");
  });
});

describe("machine clusters and the Checks in later fold", () => {
  const at = (minute) => `2026-12-08T10:${String(minute).padStart(2, "0")}:00Z`;
  // Ranked by most recent signal: s1 (box-a), s2 (box-b), s3 (box-a), s4 (box-b).
  const online = [
    agent("s1", "alpha", "box-a", "online", { last_signal_at: at(59) }),
    agent("s2", "beta", "box-b", "online", { last_signal_at: at(58) }),
    agent("s3", "gamma", "box-a", "online", { last_signal_at: at(57) }),
    agent("s4", "delta", "box-b", "online", { last_signal_at: at(56) }),
  ];

  it("keeps one machine's agents together in first-seen machine order", () => {
    const { groups, visible } = pickerGroups(online);
    const ids = groups.find((g) => g.id === "online").rows.map((r) => r.id);
    expect(ids).toEqual(["s1", "s3", "s2", "s4"]);
    // Enter picks visible[0], so visible is exactly the rendered order.
    expect(visible.map((r) => r.id)).toEqual(ids);
  });

  it("counts every group header and folds Checks in later after five", () => {
    const later = Array.from({ length: 8 }, (_, i) =>
      agent(`l${i}`, `later${i}`, "box-c", "answer_only", {
        last_signal_at: at(50 - i),
      }),
    );
    const model = pickerGroups([...online, ...later]);
    const group = model.groups.find((g) => g.id === "later");
    expect(group).toMatchObject({
      count: 8,
      more: 3,
      label: "Checks in later",
    });
    expect(group.rows).toHaveLength(5);
    expect(model.groups.find((g) => g.id === "online").count).toBe(4);
    expect(model.visible.map((r) => r.id)).not.toContain("l5");

    const open = pickerGroups([...online, ...later], { showLater: true });
    expect(open.groups.find((g) => g.id === "later")).toMatchObject({
      more: 0,
    });
    expect(open.visible.map((r) => r.id)).toContain("l7");

    // Typing a filter opens the fold.
    const typed = pickerGroups([...online, ...later], { q: "later" });
    expect(typed.groups.find((g) => g.id === "later").rows).toHaveLength(8);
  });

  it("matches the compact host label, so `air` and `studio` filter", () => {
    const fleet = [
      agent("m1", "claude", "davids-macbook-air", "online"),
      agent("m2", "claude", "davidmacsudiom1s-mac-studio", "online"),
      agent("m3", "codex", "omi-control-01", "online"),
    ];
    const ids = (q) => pickerGroups(fleet, { q }).visible.map((r) => r.id);
    expect(ids("air")).toEqual(["m1"]);
    expect(ids("studio")).toEqual(["m2"]);
    const { peers } = pickerGroups(fleet);
    expect(peers.get("davids-macbook-air")).toBe("macbook-air");
    expect(peers.get("davidmacsudiom1s-mac-studio")).toBe("mac-studio");
  });
});
