/**
 * Pure helpers over the UI state catalog (`catalog.js`): validation, the
 * transition-pair table, and a deterministic walk planner that covers every
 * transition with as few fresh page loads as possible. No Playwright here, so
 * Vitest checks the planner and the Playwright matrix only executes its plan.
 */

/** @typedef {import("./catalog.js").ViewSpec} ViewSpec */
/** @typedef {import("./catalog.js").TransitionSpec} TransitionSpec */

export const STATE_KINDS = Object.freeze([
  "loading",
  "ready",
  "empty",
  "error",
  "overlay",
  "in-flight",
]);

/** Kinds a state of that kind must be able to leave to. */
const ESCAPES = {
  loading: (kind) => kind !== "loading",
  error: (kind) => kind !== "error",
  overlay: (kind) => kind !== "overlay",
};

/** @param {TransitionSpec} t */
export function transitionKey(t) {
  return `${t.from}>${t.to}`;
}

/** @param {ViewSpec} view */
export function entryStates(view) {
  return Object.entries(view.states)
    .filter(([, spec]) => spec.entry)
    .map(([id]) => id);
}

/** @param {ViewSpec} view @param {string} state */
export function outgoing(view, state) {
  return view.transitions.filter((t) => t.from === state);
}

/**
 * Breadth-first path (list of transitions) from `start` to `goal`; ties
 * break on catalog order, so the result is deterministic.
 *
 * @param {ViewSpec} view
 * @returns {TransitionSpec[] | null}
 */
export function shortestPath(view, start, goal) {
  if (start === goal) return [];
  const seen = new Set([start]);
  const queue = [[start, []]];
  while (queue.length) {
    const [state, path] = queue.shift();
    for (const t of outgoing(view, state)) {
      if (seen.has(t.to)) continue;
      const next = [...path, t];
      if (t.to === goal) return next;
      seen.add(t.to);
      queue.push([t.to, next]);
    }
  }
  return null;
}

/** States reachable from any entry state. @param {ViewSpec} view */
export function reachableStates(view) {
  const seen = new Set(entryStates(view));
  const queue = [...seen];
  while (queue.length) {
    const state = queue.shift();
    for (const t of outgoing(view, state))
      if (!seen.has(t.to)) {
        seen.add(t.to);
        queue.push(t.to);
      }
  }
  return seen;
}

/**
 * Every structural problem in one view, as readable lines (empty when sound).
 *
 * @param {string} name
 * @param {ViewSpec} view
 * @returns {string[]}
 */
export function validateView(name, view) {
  const problems = [];
  const states = view.states ?? {};
  const ids = Object.keys(states);
  if (!String(view.route ?? "").startsWith("/"))
    problems.push(`${name}: route must start with "/"`);
  if (!entryStates(view).length) problems.push(`${name}: no entry state`);
  for (const [id, spec] of Object.entries(states))
    if (!STATE_KINDS.includes(spec.kind))
      problems.push(`${name}: ${id} has unknown kind "${spec.kind}"`);

  const keys = new Set();
  for (const t of view.transitions ?? []) {
    const key = transitionKey(t);
    if (keys.has(key)) problems.push(`${name}: duplicate transition ${key}`);
    keys.add(key);
    for (const end of [t.from, t.to])
      if (!states[end])
        problems.push(`${name}: ${key} names unknown state ${end}`);
    if (!String(t.via ?? "").trim())
      problems.push(`${name}: ${key} has no "via"`);
    if (t.closes && states[t.from]?.kind !== "overlay")
      problems.push(`${name}: ${key} closes a non-overlay state`);
  }

  const reachable = reachableStates(view);
  for (const id of ids) {
    if (!reachable.has(id))
      problems.push(`${name}: ${id} is unreachable from an entry state`);
    const exits = outgoing(view, id);
    if (!exits.length) problems.push(`${name}: ${id} is a dead end`);
    const kind = states[id].kind;
    const escapes = ESCAPES[kind];
    if (escapes && !exits.some((t) => escapes(states[t.to]?.kind)))
      problems.push(`${name}: ${kind} state ${id} has no way out of ${kind}`);
  }
  return problems;
}

/** @param {Record<string, ViewSpec>} catalog */
export function validateCatalog(catalog) {
  return Object.entries(catalog).flatMap(([name, view]) =>
    validateView(name, view),
  );
}

/**
 * Every ordered pair of transitions that can happen back to back (the
 * second starts where the first ends).
 *
 * @param {ViewSpec} view
 * @returns {[TransitionSpec, TransitionSpec][]}
 */
export function transitionPairs(view) {
  return view.transitions.flatMap((a) =>
    outgoing(view, a.to).map((b) => /** @type {[any, any]} */ ([a, b])),
  );
}

/**
 * Walks that together take every transition at least once. Each walk starts
 * from an entry state on a fresh page. A walk extends greedily — the first
 * untaken transition out of the current state, else the shortest detour to
 * the nearest state that has one — and is cut at `maxSteps` so one failure
 * does not hide the rest of the view.
 *
 * @param {ViewSpec} view
 * @param {{ maxSteps?: number }} [options]
 * @returns {{ entry: string, steps: TransitionSpec[] }[]}
 */
export function planWalks(view, { maxSteps = 12 } = {}) {
  const pending = new Set(view.transitions.map(transitionKey));
  const entries = entryStates(view);
  const walks = [];

  const nearestPending = (from) => {
    let best = null;
    for (const t of view.transitions) {
      if (!pending.has(transitionKey(t))) continue;
      const path = shortestPath(view, from, t.from);
      if (path && (!best || path.length < best.length - 1)) best = [...path, t];
    }
    return best;
  };

  while (pending.size) {
    // Start from the entry with the cheapest route to untaken work.
    let entry = null;
    let route = null;
    for (const candidate of entries) {
      const found = nearestPending(candidate);
      if (found && (!route || found.length < route.length)) {
        entry = candidate;
        route = found;
      }
    }
    if (!route) break; // unreachable leftovers; validateView reports them
    const steps = [];
    let at = entry;
    while (route && steps.length + route.length <= maxSteps) {
      for (const t of route) {
        steps.push(t);
        pending.delete(transitionKey(t));
      }
      at = steps.at(-1).to;
      route = nearestPending(at);
    }
    if (!steps.length) {
      // A single route longer than maxSteps still has to run once.
      for (const t of route) {
        steps.push(t);
        pending.delete(transitionKey(t));
      }
    }
    walks.push({ entry, steps });
  }
  return walks;
}

/** One line per walk, for test titles and logs. */
export function describeWalk(walk) {
  return [walk.entry, ...walk.steps.map((t) => t.to)].join(" → ");
}
