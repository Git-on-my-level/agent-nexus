import { describe, expect, it } from "vitest";

import {
  coverageSummary,
  planWalk,
  reachableStates,
  validateView,
} from "../ui-states/matrix.js";

const noop = async () => {};

function view(overrides = {}) {
  return {
    id: "demo",
    title: "Demo",
    initial: "a",
    setup: noop,
    states: { a: { label: "A" }, b: { label: "B" }, c: { label: "C" } },
    transitions: [
      { id: "a-b", from: "a", to: "b", run: noop },
      { id: "b-a", from: "b", to: "a", run: noop },
      { id: "b-c", from: "b", to: "c", run: noop },
      { id: "c-a", from: "c", to: "a", run: noop },
    ],
    ...overrides,
  };
}

/** Replays a plan and returns the transition ids it covers, checking edges. */
function replay(v, plan) {
  const covered = [];
  for (const segment of plan.segments) {
    let at = v.initial;
    for (const step of segment) {
      const from = [step.transition.from].flat();
      expect(from).toContain(at);
      expect(step.from).toBe(at);
      if (step.covers) covered.push(step.transition.id);
      at = step.transition.to;
    }
  }
  return covered;
}

describe("validateView", () => {
  it("accepts a well-formed view", () => {
    expect(validateView(view())).toEqual([]);
  });

  it("reports unknown states, duplicate ids and missing callbacks", () => {
    const problems = validateView(
      view({
        transitions: [
          { id: "a-b", from: "a", to: "b", run: noop },
          { id: "a-b", from: "a", to: "nowhere", run: noop },
          { id: "bad-from", from: ["a", "ghost"], to: "b" },
        ],
      }),
    );
    expect(problems.join("\n")).toMatch(/duplicate id/);
    expect(problems.join("\n")).toMatch(/unknown to state "nowhere"/);
    expect(problems.join("\n")).toMatch(/unknown from state "ghost"/);
    expect(problems.join("\n")).toMatch(/run must be a function/);
  });

  it("reports states no transition can reach", () => {
    const problems = validateView(
      view({ transitions: [{ id: "a-b", from: "a", to: "b", run: noop }] }),
    );
    expect(problems).toContain(
      'view "demo": state "c" is unreachable from initial',
    );
  });

  it("requires a declared initial state and labels", () => {
    const problems = validateView(
      view({ initial: "zzz", states: { a: {} }, transitions: [] }),
    );
    expect(problems.join("\n")).toMatch(/initial state "zzz" is not declared/);
    expect(problems.join("\n")).toMatch(/state "a" needs a label/);
  });
});

describe("planWalk", () => {
  it("covers every transition exactly once as a covering step", () => {
    const v = view();
    const plan = planWalk(v);
    const covered = replay(v, plan);
    expect(covered.sort()).toEqual(v.transitions.map((t) => t.id).sort());
  });

  it("routes through covered edges to reach uncovered ones", () => {
    const v = view({
      transitions: [
        { id: "a-b", from: "a", to: "b", run: noop },
        { id: "b-c", from: "b", to: "c", run: noop },
        { id: "c-a", from: "c", to: "a", run: noop },
        { id: "a-b-again", from: "a", to: "b", run: noop },
      ],
    });
    const plan = planWalk(v);
    expect(replay(v, plan)).toHaveLength(4);
  });

  it("honours multi-source transitions once", () => {
    const v = view({
      transitions: [
        { id: "a-b", from: "a", to: "b", run: noop },
        { id: "b-c", from: "b", to: "c", run: noop },
        { id: "home", from: ["b", "c"], to: "a", run: noop },
      ],
    });
    const covered = replay(v, planWalk(v));
    expect(covered.filter((id) => id === "home")).toHaveLength(1);
  });

  it("caps covered transitions per segment and restarts from initial", () => {
    const states = { a: { label: "A" } };
    const transitions = Array.from({ length: 7 }, (_, i) => ({
      id: `self-${i}`,
      from: "a",
      to: "a",
      run: noop,
    }));
    const v = view({ states, transitions });
    const plan = planWalk(v, { maxCovered: 3 });
    expect(plan.segments.map((s) => s.length)).toEqual([3, 3, 1]);
    expect(coverageSummary(v, { maxCovered: 3 })).toEqual({
      states: 1,
      transitions: 7,
      segments: 3,
      steps: 7,
    });
  });

  it("refuses an invalid view", () => {
    expect(() => planWalk(view({ initial: "nope" }))).toThrow(/Invalid view/);
  });

  it("finds reachable states through multi-source edges", () => {
    expect([...reachableStates(view())].sort()).toEqual(["a", "b", "c"]);
  });
});

// The real catalogs must stay structurally valid even when no browser runs.
// They import Playwright's `expect` only inside callbacks, so loading them
// here is cheap.
describe("UI state catalogs", () => {
  const modules = import.meta.glob("../ui-states/catalog/*.js", {
    eager: true,
  });
  const files = Object.keys(modules).map((p) => p.split("/").pop());
  const views = Object.values(modules).map((m) => m.default);

  it("includes the core app areas", () => {
    expect(views.map((v) => v.id)).toContain("inbox");
  });

  for (const [i, v] of views.entries()) {
    it(`${files[i]} is valid and fully plannable`, () => {
      expect(validateView(v)).toEqual([]);
      const plan = planWalk(v);
      expect(replay(v, plan).sort()).toEqual(
        v.transitions.map((t) => t.id).sort(),
      );
    });
  }

  it("has unique view ids", () => {
    const ids = views.map((v) => v.id);
    expect(new Set(ids).size).toBe(ids.length);
  });
});
