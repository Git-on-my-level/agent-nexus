/**
 * The UI state & transition catalog: every top-level view as a small state
 * machine. Pure data — no Playwright, no DOM — so Vitest can prove the
 * machine is well formed and the Playwright matrix can walk it.
 *
 * State kinds and the rules `matrix.js` enforces on them:
 *   - `loading`   must leave to a non-loading state (no stuck spinner)
 *   - `error`     must recover to a non-error state (retry is never a dead end)
 *   - `overlay`   must close back to a non-overlay state (Escape / Cancel)
 *   - `ready`, `empty`, `in-flight` are ordinary states
 * Every state is reachable from an `entry` state and has a way out.
 *
 * A transition is `{ from, to, via }`; its key is `from>to`, and the
 * Playwright drivers (`tests/e2e/ui-states-*.spec.js`) implement each key.
 * `stale: true` marks a transition that races a late response against the
 * newly selected item; `closes: true` marks an overlay dismissal that must
 * restore focus to its opener.
 */

/** @typedef {"loading" | "ready" | "empty" | "error" | "overlay" | "in-flight"} StateKind */
/** @typedef {{ kind: StateKind, entry?: boolean, note?: string }} StateSpec */
/** @typedef {{ from: string, to: string, via: string, stale?: boolean, closes?: boolean }} TransitionSpec */
/** @typedef {{ route: string, states: Record<string, StateSpec>, transitions: TransitionSpec[] }} ViewSpec */

/** Viewports every Playwright walk runs at. */
export const MATRIX_VIEWPORTS = Object.freeze([
  { name: "desktop", width: 1440, height: 900 },
  { name: "small-desktop", width: 1024, height: 700 },
]);

/** @type {Record<string, ViewSpec>} */
export const UI_STATE_CATALOG = {
  inbox: {
    route: "/inbox",
    states: {
      "list.loading": { kind: "loading", entry: true },
      "list.error": { kind: "error", entry: true },
      "list.empty": { kind: "empty", entry: true },
      "list.rows": { kind: "ready" },
      "list.no-match": { kind: "empty" },
      "box.waiting": { kind: "ready" },
      "box.snoozed": { kind: "ready" },
      "box.done": { kind: "empty" },
      "thread.reader": { kind: "ready" },
      "thread.detail-error": { kind: "error" },
      "thread.decided": { kind: "in-flight", note: "pick + note sent once" },
      "thread.replied": { kind: "in-flight", note: "held for Undo, then sent" },
      "thread.snooze-menu": { kind: "overlay" },
      "thread.snoozed": { kind: "ready" },
      "thread.resolved": { kind: "ready" },
      "thread.other": { kind: "ready", note: "second thread after a race" },
      "picker.open": { kind: "overlay" },
      "picker.filtered": { kind: "overlay" },
      "picker.offline": { kind: "overlay" },
      "compose.open": { kind: "overlay" },
      "compose.sent": { kind: "ready" },
      "filter.menu": { kind: "overlay" },
    },
    transitions: [
      { from: "list.loading", to: "list.rows", via: "threads arrive" },
      { from: "list.error", to: "list.rows", via: "Try again" },
      { from: "list.empty", to: "box.waiting", via: "Waiting tab" },
      { from: "list.rows", to: "box.waiting", via: "Waiting tab" },
      { from: "box.waiting", to: "box.snoozed", via: "Snoozed tab" },
      { from: "box.snoozed", to: "box.done", via: "Done tab" },
      { from: "box.done", to: "list.rows", via: "Inbox tab" },
      { from: "list.rows", to: "list.no-match", via: "search misses" },
      { from: "list.no-match", to: "list.rows", via: "Clear search" },
      { from: "list.rows", to: "filter.menu", via: "Filter threads" },
      {
        from: "filter.menu",
        to: "list.rows",
        via: "Escape",
        closes: true,
      },
      { from: "list.rows", to: "thread.reader", via: "open row" },
      {
        from: "thread.reader",
        to: "thread.other",
        via: "open another row while the first is in flight",
        stale: true,
      },
      { from: "thread.other", to: "thread.reader", via: "back to first row" },
      { from: "list.rows", to: "thread.detail-error", via: "open failing row" },
      { from: "thread.detail-error", to: "thread.reader", via: "Retry" },
      {
        from: "thread.reader",
        to: "thread.decided",
        via: "note + pick, double click",
      },
      { from: "thread.decided", to: "thread.resolved", via: "Resolve" },
      { from: "thread.reader", to: "thread.replied", via: "reply + Send" },
      { from: "thread.replied", to: "thread.reader", via: "Inbox tab, reopen" },
      { from: "thread.reader", to: "picker.open", via: "Recipient button" },
      { from: "picker.open", to: "picker.filtered", via: "type a filter" },
      { from: "picker.filtered", to: "picker.open", via: "clear filter" },
      {
        from: "picker.filtered",
        to: "thread.reader",
        via: "Escape",
        closes: true,
      },
      { from: "picker.open", to: "picker.offline", via: "expand Offline" },
      {
        from: "picker.offline",
        to: "thread.reader",
        via: "pick same-name agent on other host",
      },
      {
        from: "picker.open",
        to: "thread.reader",
        via: "Escape",
        closes: true,
      },
      { from: "thread.reader", to: "thread.snooze-menu", via: "Snooze" },
      {
        from: "thread.snooze-menu",
        to: "thread.reader",
        via: "Escape",
        closes: true,
      },
      { from: "thread.snooze-menu", to: "thread.snoozed", via: "pick preset" },
      { from: "thread.snoozed", to: "thread.reader", via: "Move to Inbox" },
      { from: "thread.resolved", to: "thread.reader", via: "Reopen" },
      { from: "list.rows", to: "compose.open", via: "New thread" },
      { from: "compose.open", to: "list.rows", via: "Escape", closes: true },
      { from: "compose.open", to: "compose.sent", via: "fill + Send" },
      { from: "compose.sent", to: "list.rows", via: "Inbox tab" },
    ],
  },

  watch: {
    route: "/watch",
    states: {
      loading: { kind: "loading", entry: true },
      error: { kind: "error", entry: true },
      empty: { kind: "empty", entry: true },
      list: { kind: "ready" },
      "row.expanded": { kind: "ready" },
      lanes: { kind: "ready" },
      loops: { kind: "ready" },
      initiative: { kind: "ready", note: "linked initiative page" },
    },
    transitions: [
      { from: "loading", to: "list", via: "brief arrives" },
      { from: "error", to: "list", via: "Retry" },
      { from: "empty", to: "lanes", via: "Lanes tab" },
      { from: "list", to: "row.expanded", via: "expand row" },
      { from: "row.expanded", to: "list", via: "collapse row" },
      { from: "row.expanded", to: "initiative", via: "open initiative" },
      { from: "initiative", to: "list", via: "browser back" },
      { from: "list", to: "lanes", via: "Lanes tab" },
      { from: "lanes", to: "loops", via: "Loops tab" },
      { from: "loops", to: "list", via: "Initiatives tab" },
    ],
  },

  initiatives: {
    route: "/initiatives",
    states: {
      loading: { kind: "loading", entry: true },
      error: { kind: "error", entry: true },
      empty: { kind: "empty", entry: true },
      table: { kind: "ready" },
      "no-match": { kind: "empty" },
      board: { kind: "ready" },
      detail: { kind: "ready" },
      "detail.missing": { kind: "error" },
    },
    transitions: [
      { from: "loading", to: "table", via: "work arrives" },
      { from: "error", to: "table", via: "Retry" },
      { from: "empty", to: "table", via: "work appears, reload" },
      { from: "table", to: "no-match", via: "search misses" },
      { from: "no-match", to: "table", via: "clear search" },
      { from: "table", to: "board", via: "By placement" },
      { from: "board", to: "table", via: "Table" },
      { from: "table", to: "detail", via: "open initiative" },
      { from: "detail", to: "table", via: "back to list" },
      { from: "table", to: "detail.missing", via: "open a missing id" },
      { from: "detail.missing", to: "table", via: "Back to initiatives" },
    ],
  },

  docs: {
    route: "/docs",
    states: {
      loading: { kind: "loading", entry: true },
      error: { kind: "error", entry: true },
      empty: { kind: "empty", entry: true },
      list: { kind: "ready" },
      "search.results": { kind: "ready" },
      "search.none": { kind: "empty" },
      reader: { kind: "ready" },
      "reader.history": { kind: "ready" },
      "reader.old-revision": { kind: "ready" },
      "reader.other": { kind: "ready", note: "second doc after a race" },
      edit: { kind: "ready" },
    },
    transitions: [
      { from: "loading", to: "list", via: "documents arrive" },
      { from: "error", to: "list", via: "Retry" },
      { from: "empty", to: "list", via: "docs appear, reload" },
      { from: "list", to: "search.results", via: "search hits" },
      { from: "search.results", to: "search.none", via: "search misses" },
      { from: "search.none", to: "list", via: "clear search" },
      { from: "list", to: "reader", via: "open doc" },
      { from: "reader", to: "reader.history", via: "More → Version history" },
      {
        from: "reader.history",
        to: "reader.old-revision",
        via: "open revision 1",
      },
      { from: "reader.old-revision", to: "reader", via: "Return to current" },
      {
        from: "reader",
        to: "reader.other",
        via: "open another doc while the first is in flight",
        stale: true,
      },
      { from: "reader.other", to: "list", via: "Docs link" },
      { from: "reader", to: "edit", via: "Edit" },
      { from: "edit", to: "reader", via: "Cancel" },
    ],
  },

  agents: {
    route: "/agents",
    states: {
      empty: { kind: "empty", entry: true },
      roster: { kind: "ready", entry: true },
      filtered: { kind: "ready" },
      "no-match": { kind: "empty" },
      detail: { kind: "ready" },
    },
    transitions: [
      { from: "empty", to: "roster", via: "agents enroll, reload" },
      { from: "roster", to: "filtered", via: "filter by name" },
      { from: "filtered", to: "no-match", via: "filter misses" },
      { from: "no-match", to: "roster", via: "clear filter" },
      { from: "roster", to: "detail", via: "open agent" },
      { from: "detail", to: "roster", via: "back to Agents" },
    ],
  },

  chrome: {
    route: "/watch",
    states: {
      shell: { kind: "ready", entry: true },
      "nav.initiatives": { kind: "ready" },
      "nav.docs": { kind: "ready" },
      "nav.agents": { kind: "ready" },
      "nav.inbox": { kind: "ready" },
      "palette.open": { kind: "overlay" },
      "palette.filtered": { kind: "overlay" },
      "palette.empty": { kind: "overlay" },
      "account.menu": { kind: "overlay" },
    },
    transitions: [
      { from: "shell", to: "nav.initiatives", via: "sidebar Initiatives" },
      { from: "nav.initiatives", to: "nav.docs", via: "sidebar Docs" },
      { from: "nav.docs", to: "nav.agents", via: "sidebar Agents" },
      { from: "nav.agents", to: "shell", via: "sidebar Watch" },
      { from: "shell", to: "palette.open", via: "Mod+K" },
      { from: "palette.open", to: "palette.filtered", via: "type 'doc'" },
      { from: "palette.filtered", to: "palette.empty", via: "type a miss" },
      { from: "palette.empty", to: "palette.open", via: "clear query" },
      { from: "palette.empty", to: "shell", via: "Escape", closes: true },
      {
        from: "palette.open",
        to: "shell",
        via: "Escape",
        closes: true,
      },
      {
        from: "palette.filtered",
        to: "nav.docs",
        via: "ArrowDown/ArrowUp + Enter",
      },
      { from: "shell", to: "account.menu", via: "account button" },
      {
        from: "account.menu",
        to: "shell",
        via: "Escape",
        closes: true,
      },
      { from: "shell", to: "nav.inbox", via: "sidebar Inbox" },
      { from: "nav.inbox", to: "nav.agents", via: "G then A" },
    ],
  },
};
