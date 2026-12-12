/**
 * Keyboard grammar for the threaded Inbox. Buttons carry no <kbd> hints;
 * the `?` cheat sheet lists these instead. Cmd and Ctrl are equivalent.
 *
 * `inboxShortcut(event, context)` returns an action name (plus an option
 * index for number keys) or null. The shell performs it.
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
      ["1 – 9", "Pick a proposal option"],
      ["E", "Resolve"],
      ["S", "Snooze"],
    ],
  },
  {
    title: "Write",
    items: [
      ["R", "Reply"],
      ["Mod / Enter", "Send"],
      ["C", "New thread"],
    ],
  },
  {
    title: "Go",
    items: [
      ["W", "Open Watch"],
      ["?", "Show or hide this list"],
    ],
  },
]);

/** Every documented shortcut as `[combo, what]`, in sheet order. */
export const SHORTCUT_SHEET = SHORTCUT_GROUPS.flatMap((group) => group.items);

/** The keys to draw for one combo (`Mod` becomes ⌘ or Ctrl). */
export function shortcutKeys(combo, mod = "Ctrl") {
  if (combo === "/" || combo === "1 – 9") return [combo];
  return combo.split(" / ").map((k) => (k === "Mod" ? mod : k));
}

/**
 * @param {{ key: string, metaKey?: boolean, ctrlKey?: boolean, altKey?: boolean, shiftKey?: boolean, target?: any }} event
 * @param {{ overlayOpen?: boolean, hasThread?: boolean, optionCount?: number, decisionVisible?: boolean, inComposer?: boolean }} [ctx]
 * @returns {{ action: string, index?: number } | null}
 */
export function inboxShortcut(event, ctx = {}) {
  const key = event?.key ?? "";
  const tag = String(event?.target?.tagName ?? "").toLowerCase();
  const typing =
    tag === "input" ||
    tag === "textarea" ||
    tag === "select" ||
    Boolean(event?.target?.isContentEditable);
  const mod = Boolean(event?.metaKey || event?.ctrlKey);

  if (key === "Escape") return { action: "escape" };
  if (mod && key === "Enter") {
    if (ctx.overlayOpen) return { action: "submit-modal" };
    if (ctx.inComposer) return { action: "send" };
    return null;
  }
  if (typing || mod || event?.altKey || ctx.overlayOpen) return null;

  if (key === "?") return { action: "shortcuts" };
  if (key === "/") return { action: "search" };
  if (key === "c") return { action: "compose" };
  if (key === "w") return { action: "watch" };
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
