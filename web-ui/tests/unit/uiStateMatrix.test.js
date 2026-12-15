import { describe, expect, it } from "vitest";

import { MATRIX_VIEWPORTS, UI_STATE_CATALOG } from "../ui-states/catalog.js";
import {
  describeWalk,
  planWalks,
  reachableStates,
  shortestPath,
  transitionKey,
  transitionPairs,
  validateCatalog,
  validateView,
} from "../ui-states/matrix.js";
import { listViewState } from "../../src/lib/inboxListView.js";
import { rankCommands } from "../../src/lib/commandPaletteModel.js";
import { pickerGroups } from "../../src/lib/agentPickerModel.js";

/**
 * The pure half of `pnpm test:ui-states`: the catalog is a sound state
 * machine, the planner covers it deterministically, and the catalog's
 * states agree with the pure models the components render from.
 */

const views = Object.entries(UI_STATE_CATALOG);

describe("UI state catalog", () => {
  it("covers every top-level view and both matrix viewports", () => {
    expect(Object.keys(UI_STATE_CATALOG).sort()).toEqual(
      ["agents", "chrome", "docs", "inbox", "initiatives", "watch"].sort(),
    );
    expect(MATRIX_VIEWPORTS.map((v) => `${v.width}x${v.height}`)).toEqual([
      "1440x900",
      "1024x700",
    ]);
  });

  it("is a sound machine: reachable, no dead ends, no stuck states", () => {
    expect(validateCatalog(UI_STATE_CATALOG)).toEqual([]);
  });

  it.each(views)("%s: every state is reachable from an entry", (_, view) => {
    expect([...reachableStates(view)].sort()).toEqual(
      Object.keys(view.states).sort(),
    );
  });

  it.each(views)(
    "%s: every overlay closes back to a non-overlay with Escape",
    (_, view) => {
      for (const [id, spec] of Object.entries(view.states)) {
        if (spec.kind !== "overlay") continue;
        const path = Object.entries(view.states)
          .filter(([, s]) => s.kind !== "overlay")
          .map(([to]) => shortestPath(view, id, to))
          .filter(Boolean);
        expect(path.length, `${id} never leaves the overlay`).toBeGreaterThan(
          0,
        );
      }
      const closers = view.transitions.filter((t) => t.closes);
      for (const t of closers)
        expect(view.states[t.to].kind, transitionKey(t)).not.toBe("overlay");
    },
  );
});

describe("validator", () => {
  const base = () => ({
    route: "/x",
    states: {
      a: { kind: "loading", entry: true },
      b: { kind: "ready" },
    },
    transitions: [
      { from: "a", to: "b", via: "load" },
      { from: "b", to: "a", via: "reload" },
    ],
  });

  it("accepts a sound view", () => {
    expect(validateView("x", base())).toEqual([]);
  });

  it("rejects a dead-end error state", () => {
    const view = base();
    view.states.c = { kind: "error" };
    view.transitions.push({ from: "b", to: "c", via: "fail" });
    view.transitions.push({ from: "c", to: "c2", via: "loop" });
    view.states.c2 = { kind: "error" };
    view.transitions.push({ from: "c2", to: "c", via: "loop" });
    expect(validateView("x", view)).toEqual([
      "x: error state c has no way out of error",
      "x: error state c2 has no way out of error",
    ]);
  });

  it("rejects a spinner that only leads to another spinner", () => {
    const view = base();
    view.states.b.kind = "loading";
    expect(validateView("x", view)).toContain(
      "x: loading state a has no way out of loading",
    );
  });

  it("rejects unknown states, unreachable states and duplicates", () => {
    const view = base();
    view.states.island = { kind: "ready" };
    view.transitions.push({ from: "island", to: "a", via: "x" });
    view.transitions.push({ from: "a", to: "b", via: "again" });
    view.transitions.push({ from: "b", to: "ghost", via: "boo" });
    expect(validateView("x", view)).toEqual([
      "x: duplicate transition a>b",
      "x: b>ghost names unknown state ghost",
      "x: island is unreachable from an entry state",
    ]);
  });

  it("rejects closing a state that is not an overlay", () => {
    const view = base();
    view.transitions[1].closes = true;
    expect(validateView("x", view)).toEqual([
      "x: b>a closes a non-overlay state",
    ]);
  });
});

describe("walk planner", () => {
  it.each(views)("%s: walks take every transition", (_, view) => {
    const taken = new Set(
      planWalks(view).flatMap((w) => w.steps.map(transitionKey)),
    );
    expect([...taken].sort()).toEqual(
      view.transitions.map(transitionKey).sort(),
    );
  });

  it.each(views)(
    "%s: each walk is a connected path from an entry",
    (_, view) => {
      for (const walk of planWalks(view)) {
        expect(view.states[walk.entry].entry).toBe(true);
        let at = walk.entry;
        for (const step of walk.steps) {
          expect(step.from, describeWalk(walk)).toBe(at);
          at = step.to;
        }
      }
    },
  );

  it.each(views)("%s: plan is deterministic and bounded", (_, view) => {
    const plan = planWalks(view, { maxSteps: 8 });
    expect(planWalks(view, { maxSteps: 8 })).toEqual(plan);
    for (const walk of plan) expect(walk.steps.length).toBeLessThanOrEqual(8);
    // Bounded on the other side too: no more walks than transitions.
    expect(plan.length).toBeLessThanOrEqual(view.transitions.length);
  });

  it("lists back-to-back transition pairs", () => {
    const pairs = transitionPairs(UI_STATE_CATALOG.agents).map(([a, b]) =>
      [transitionKey(a), transitionKey(b)].join(" ; "),
    );
    expect(pairs).toContain("roster>filtered ; filtered>no-match");
    expect(pairs).toContain("no-match>roster ; roster>detail");
    expect(pairs).not.toContain("roster>detail ; roster>filtered");
  });
});

/**
 * The Inbox list states in the catalog are exactly what `listViewState`
 * renders. Each catalog state maps to a store snapshot; every transition
 * pair is replayed through the pure function.
 */
describe("inbox list machine agrees with listViewState", () => {
  const SNAPSHOT = {
    "list.loading": { loaded: false, loading: true },
    "list.error": { loaded: true, loading: false, error: "boom" },
    "list.empty": { loaded: true, loading: false },
    "list.rows": { loaded: true, rowCount: 3 },
    "list.no-match": { loaded: true, hasFilters: true },
  };
  const EXPECTED = {
    "list.loading": "skeleton",
    "list.error": "error",
    "list.empty": "empty",
    "list.rows": "rows",
    "list.no-match": "no-match",
  };
  const inbox = UI_STATE_CATALOG.inbox;
  const listPairs = transitionPairs(inbox).filter(
    ([a, b]) => SNAPSHOT[a.from] && SNAPSHOT[a.to] && SNAPSHOT[b.to],
  );

  it("has list pairs to replay", () => {
    expect(listPairs.length).toBeGreaterThan(2);
  });

  it.each(
    listPairs.map(([a, b]) => [transitionKey(a), transitionKey(b), a, b]),
  )("%s then %s", (_k1, _k2, a, b) => {
    for (const state of [a.from, a.to, b.to])
      expect(listViewState(SNAPSHOT[state])).toBe(EXPECTED[state]);
  });

  it("a refresh that fails while rows are shown keeps the rows", () => {
    // Stale-while-error: rows never flash to an error panel.
    expect(listViewState({ loaded: true, rowCount: 2, error: "x" })).toBe(
      "rows",
    );
    // A retry in flight shows the skeleton, never a stuck error.
    expect(listViewState({ loaded: true, loading: true, error: "x" })).toBe(
      "skeleton",
    );
  });
});

describe("palette and picker machines", () => {
  const commands = [
    { id: "go:inbox", group: "Go to", label: "Inbox" },
    { id: "go:docs", group: "Go to", label: "Docs", keywords: ["documents"] },
    { id: "go:agents", group: "Go to", label: "Agents" },
  ];

  it("palette.open → palette.filtered → palette.empty → palette.open", () => {
    expect(rankCommands(commands, "")).toHaveLength(3);
    expect(rankCommands(commands, "doc").map((c) => c.id)).toEqual(["go:docs"]);
    expect(rankCommands(commands, "zzzq")).toEqual([]);
    expect(rankCommands(commands, "  ")).toHaveLength(3);
  });

  const roster = [
    {
      id: "a1",
      display: "builder",
      host: "build-node-01",
      wake_state: "online",
    },
    {
      id: "a2",
      display: "builder",
      host: "build-node-02",
      wake_state: "online",
    },
    ...Array.from({ length: 7 }, (_, i) => ({
      id: `o${i}`,
      display: `sleeper-${i}`,
      host: "alex-notebook-pro",
      wake_state: "offline",
    })),
  ];

  it("picker.open → picker.filtered keeps same-name agents distinct", () => {
    const open = pickerGroups(roster);
    expect(open.showFilter).toBe(true);
    expect(open.groups.find((g) => g.id === "offline")?.collapsed).toBe(true);
    const filtered = pickerGroups(roster, { q: "builder" });
    expect(filtered.visible.map((r) => r.id)).toEqual(["a1", "a2"]);
    expect(new Set(filtered.visible.map((r) => r.host)).size).toBe(2);
  });

  it("picker.open → picker.offline expands the folded group", () => {
    const expanded = pickerGroups(roster, { showOffline: true });
    expect(expanded.groups.find((g) => g.id === "offline")?.collapsed).toBe(
      false,
    );
    expect(expanded.visible).toHaveLength(roster.length);
  });

  it("a pinned recipient stays first when the owner changes", () => {
    const pinned = pickerGroups(roster, { pinnedId: "a2", ownerId: "a1" });
    expect(pinned.groups[0].id).toBe("lead");
    expect(pinned.groups[0].rows.map((r) => r.id)).toEqual(
      expect.arrayContaining(["a1", "a2"]),
    );
  });
});
