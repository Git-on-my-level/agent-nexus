/**
 * Keyboard grammar for the Inbox. The `?` cheat sheet lists it, and
 * `inboxShortcut(event, context)` returns an action name (plus an index for
 * moves and number keys) or null; DeskInbox performs it. The composer owns
 * Mod+Enter itself. Cmd and Ctrl are equivalent.
 */
export const SHORTCUT_GROUPS = Object.freeze([
  {
    title: "Move",
    items: [
      ["J / K", "Next and previous thread"],
      ["/", "Search"],
      ["Esc", "Close or go back"],
    ],
  },
  {
    title: "Decide",
    items: [
      ["1 – 9", "Pick a decision option"],
      ["E", "Resolve"],
      ["S", "Snooze"],
    ],
  },
  {
    title: "Write",
    items: [
      ["R", "Reply"],
      ["Mod / Enter", "Send"],
    ],
  },
  {
    title: "Go",
    items: [["?", "Show or hide this list"]],
  },
]);

/** The keys to draw for one combo (`Mod` becomes ⌘ or Ctrl). */
export function shortcutKeys(combo, mod = "Ctrl") {
  if (combo === "/" || combo === "1 – 9") return [combo];
  return combo.split(" / ").map((k) => (k === "Mod" ? mod : k));
}

/**
 * @param {{ key: string, metaKey?: boolean, ctrlKey?: boolean, altKey?: boolean, target?: any }} event
 * @param {{ overlayOpen?: boolean, hasThread?: boolean, optionCount?: number, decisionVisible?: boolean }} [ctx]
 * @returns {{ action: string, index?: number } | null}
 */
export function inboxShortcut(event, ctx = {}) {
  const { key, target } = event;
  if (key === "Escape") return { action: "escape" };
  const typing =
    /^(input|textarea|select)$/i.test(target?.tagName ?? "") ||
    Boolean(target?.isContentEditable);
  if (
    typing ||
    event.metaKey ||
    event.ctrlKey ||
    event.altKey ||
    ctx.overlayOpen
  )
    return null;

  if (key === "?") return { action: "shortcuts" };
  if (key === "/") return { action: "search" };
  if (key === "j" || key === "ArrowDown") return { action: "move", index: 1 };
  if (key === "k" || key === "ArrowUp") return { action: "move", index: -1 };
  if (!ctx.hasThread) return null;
  if (key === "e") return { action: "resolve" };
  if (key === "s") return { action: "snooze" };
  if (key === "r") return { action: "reply" };
  if (/^[1-9]$/.test(key)) {
    const index = Number(key) - 1;
    if (index >= (ctx.optionCount ?? 0)) return null;
    // Never pick an option the reader cannot see: bring it into view first.
    return ctx.decisionVisible
      ? { action: "pick", index }
      : { action: "jump-decision" };
  }
  return null;
}
