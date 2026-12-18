/**
 * The reader's Watch tabs: pinned dashboards and opt-in built-in views.
 *
 * Dashboard pins live in core (ordered, per person, on every device).
 * Core only pins documents, so the built-in Loops and Trends views are
 * pinned on this device, each remembered with the place it holds among the
 * tabs. Both kinds read as one row the reader can reorder; the first tab is
 * where Watch lands.
 */

/** Built-in views a reader can pin beside dashboards. */
export const BUILTIN_VIEWS = Object.freeze([
  Object.freeze({
    key: "loops",
    label: "Loops",
    text: "Recurring work and how each run went",
  }),
  Object.freeze({
    key: "trends",
    label: "Trends",
    text: "What changed over the last weeks",
  }),
]);

const BUILTIN_KEYS = BUILTIN_VIEWS.map((view) => view.key);
export const builtinLabel = (key) =>
  BUILTIN_VIEWS.find((view) => view.key === key)?.label ?? key;

export const WATCH_BUILTIN_PINS_PREFIX = "anx:watch-builtin-pins:";
export const builtinPinsKey = (scope) =>
  `${WATCH_BUILTIN_PINS_PREFIX}${String(scope || "") || "anonymous"}`;

const storageOrNull = () => {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
};

/** Only known views with a whole-number place; anything else is dropped. */
function cleanPins(value) {
  if (!value || typeof value !== "object" || Array.isArray(value)) return {};
  return Object.fromEntries(
    Object.entries(value).filter(
      ([key, at]) => BUILTIN_KEYS.includes(key) && Number.isInteger(at),
    ),
  );
}

/** `{ loops?: number, trends?: number }`: each pinned view and its place. */
export function readBuiltinPins(scope, storage = storageOrNull()) {
  try {
    return cleanPins(JSON.parse(storage?.getItem(builtinPinsKey(scope)) ?? ""));
  } catch {
    return {};
  }
}

/** Best effort: blocked storage keeps the pins for this visit only. */
export function writeBuiltinPins(scope, pins, storage = storageOrNull()) {
  const clean = cleanPins(pins);
  try {
    if (Object.keys(clean).length)
      storage?.setItem(builtinPinsKey(scope), JSON.stringify(clean));
    else storage?.removeItem(builtinPinsKey(scope));
  } catch {
    /* Storage unavailable. */
  }
  return clean;
}

/**
 * Every pinned tab in reading order: core's dashboards in core's order,
 * each built-in view placed at its remembered index.
 *
 * @returns {Array<{ id: string, kind: "dashboard", ref: string } | { id: string, kind: "builtin", key: string }>}
 */
export function pinnedTabs(dashboardRefs = [], builtins = {}) {
  const tabs = dashboardRefs.map((ref) => ({
    id: ref,
    kind: "dashboard",
    ref,
  }));
  Object.entries(cleanPins(builtins))
    .sort((a, b) => a[1] - b[1])
    .forEach(([key, at]) =>
      tabs.splice(Math.min(Math.max(0, at), tabs.length), 0, {
        id: key,
        kind: "builtin",
        key,
      }),
    );
  return tabs;
}

export function builtinsAfterRemoval(tabs, removedId) {
  const remaining = tabs.filter((tab) => tab.id !== removedId);
  return Object.fromEntries(
    remaining.flatMap((tab, i) =>
      tab.kind === "builtin" ? [[tab.key, i]] : [],
    ),
  );
}

/**
 * Move one pinned tab to index `to`. Returns the built-in places to store
 * and, when a dashboard moved, the core edit that moves it among the
 * dashboards; `null` when nothing changes.
 *
 * @returns {{ builtins: Record<string, number>, move: { ref: string, to: number } | null } | null}
 */
export function reorderTabs(tabs, id, to) {
  const from = tabs.findIndex((tab) => tab.id === id);
  const at = Math.max(0, Math.min(tabs.length - 1, to));
  if (from < 0 || from === at) return null;
  const next = tabs.filter((tab) => tab.id !== id);
  next.splice(at, 0, tabs[from]);
  const builtins = Object.fromEntries(
    next.flatMap((tab, i) => (tab.kind === "builtin" ? [[tab.key, i]] : [])),
  );
  const moved = tabs[from];
  const was = tabs.filter((tab) => tab.kind === "dashboard").indexOf(moved);
  const now = next.filter((tab) => tab.kind === "dashboard").indexOf(moved);
  return {
    builtins,
    move:
      moved.kind === "dashboard" && was !== now
        ? { ref: moved.ref, to: now }
        : null,
  };
}
