/**
 * Pure model for the UI state & transition matrix.
 *
 * A view is a small state machine described as data:
 *
 *   {
 *     id: "inbox",
 *     title: "Inbox",
 *     initial: "list",
 *     states: { list: { label }, reader: { label }, ... },
 *     transitions: [
 *       { id: "open-thread", from: "list", to: "reader", run, check? },
 *     ],
 *   }
 *
 * `run` / `check` / `setup` are browser-driving callbacks and live in the
 * catalog files; nothing here touches a browser, so the planner and the
 * catalog's structural rules are unit-tested with Vitest
 * (`tests/unit/uiStatesMatrix.test.js`).
 *
 * The runner walks every transition at least once. `planWalk` turns the graph
 * into segments: each segment starts from a fresh `setup()` in `initial` and
 * follows transitions, routing through already-covered edges when that is the
 * only way to reach an uncovered one. A transition whose `from` lists several
 * states is exercised once, from whichever listed state the walk reaches
 * first.
 */

/** @param {string | string[]} from */
export function fromStates(from) {
  return Array.isArray(from) ? from : [from];
}

/**
 * Structural problems in one view, as human-readable strings (empty = valid).
 *
 * @param {any} view
 * @returns {string[]}
 */
export function validateView(view) {
  const problems = [];
  const where = `view "${view?.id ?? "?"}"`;
  if (!view || typeof view !== "object") return ["view must be an object"];
  if (!view.id || !/^[a-z][a-z0-9-]*$/.test(view.id))
    problems.push(`${where}: id must be kebab-case`);
  if (!view.title) problems.push(`${where}: missing title`);
  if (typeof view.setup !== "function")
    problems.push(`${where}: setup must be a function`);
  const states = view.states ?? {};
  const stateIds = Object.keys(states);
  if (!stateIds.length) problems.push(`${where}: has no states`);
  if (!states[view.initial])
    problems.push(`${where}: initial state "${view.initial}" is not declared`);
  for (const id of stateIds) {
    if (!states[id]?.label)
      problems.push(`${where}: state "${id}" needs a label`);
  }

  const seen = new Set();
  for (const t of view.transitions ?? []) {
    const tw = `${where} transition "${t?.id ?? "?"}"`;
    if (!t?.id) {
      problems.push(`${where}: a transition is missing its id`);
      continue;
    }
    if (seen.has(t.id)) problems.push(`${tw}: duplicate id`);
    seen.add(t.id);
    const from = fromStates(t.from);
    if (!from.length) problems.push(`${tw}: needs a from state`);
    for (const f of from) {
      if (!states[f]) problems.push(`${tw}: unknown from state "${f}"`);
    }
    if (!states[t.to]) problems.push(`${tw}: unknown to state "${t.to}"`);
    if (typeof t.run !== "function")
      problems.push(`${tw}: run must be a function`);
    if (t.check !== undefined && typeof t.check !== "function")
      problems.push(`${tw}: check must be a function when present`);
  }

  if (states[view.initial]) {
    const reached = reachableStates(view);
    for (const id of stateIds) {
      if (!reached.has(id))
        problems.push(`${where}: state "${id}" is unreachable from initial`);
    }
  }
  return problems;
}

/** @returns {Set<string>} */
export function reachableStates(view) {
  const reached = new Set([view.initial]);
  const queue = [view.initial];
  while (queue.length) {
    const at = queue.shift();
    for (const t of view.transitions ?? []) {
      if (fromStates(t.from).includes(at) && !reached.has(t.to)) {
        reached.add(t.to);
        queue.push(t.to);
      }
    }
  }
  return reached;
}

/**
 * Shortest transition path from `start` to any state that satisfies `goal`.
 *
 * @returns {any[] | null} transitions to take (empty if start satisfies goal)
 */
function shortestPath(view, start, goal) {
  if (goal(start)) return [];
  const prev = new Map([[start, null]]);
  const queue = [start];
  while (queue.length) {
    const at = queue.shift();
    for (const t of view.transitions) {
      if (!fromStates(t.from).includes(at) || prev.has(t.to)) continue;
      prev.set(t.to, { via: t, from: at });
      if (goal(t.to)) {
        const path = [];
        for (let s = t.to; prev.get(s); s = prev.get(s).from)
          path.unshift(prev.get(s).via);
        return path;
      }
      queue.push(t.to);
    }
  }
  return null;
}

/**
 * Plans walks that exercise every transition at least once.
 *
 * Each segment newly covers at most `maxCovered` transitions.
 * Each step is `{ transition, from, covers }`: `covers` is false when the
 * step only routes through an edge already exercised earlier in the plan.
 *
 * @returns {{ segments: Array<Array<{ transition: any, from: string, covers: boolean }>> }}
 */
export function planWalk(view, { maxCovered = 10 } = {}) {
  const problems = validateView(view);
  if (problems.length)
    throw new Error(`Invalid view:\n  ${problems.join("\n  ")}`);
  const uncovered = new Set(view.transitions.map((t) => t.id));
  const segments = [];

  while (uncovered.size) {
    const segment = [];
    let at = view.initial;
    let covered = 0;
    // Cap each segment so one Playwright test stays short and a failure
    // only hides the rest of its own segment; the next segment restarts
    // from a fresh setup and routes back to the nearest uncovered edge.
    while (covered < maxCovered) {
      const path = shortestPath(view, at, (state) =>
        view.transitions.some(
          (t) => uncovered.has(t.id) && fromStates(t.from).includes(state),
        ),
      );
      if (!path) break;
      for (const t of path) {
        segment.push({ transition: t, from: at, covers: false });
        at = t.to;
      }
      const next = view.transitions.find(
        (t) => uncovered.has(t.id) && fromStates(t.from).includes(at),
      );
      segment.push({ transition: next, from: at, covers: true });
      uncovered.delete(next.id);
      covered += 1;
      at = next.to;
    }
    if (!segment.length) {
      // Validation guarantees reachability, so this is unreachable; guard
      // against an infinite loop anyway.
      throw new Error(
        `view "${view.id}": cannot reach ${[...uncovered].join(", ")}`,
      );
    }
    segments.push(segment);
  }
  return { segments };
}

/**
 * Summary used by the unit test and the runner's report annotation.
 *
 * @returns {{ states: number, transitions: number, segments: number, steps: number }}
 */
export function coverageSummary(view, options) {
  const { segments } = planWalk(view, options);
  return {
    states: Object.keys(view.states).length,
    transitions: view.transitions.length,
    segments: segments.length,
    steps: segments.reduce((n, s) => n + s.length, 0),
  };
}
