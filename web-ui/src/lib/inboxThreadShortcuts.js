export const SHORTCUT_GROUPS = Object.freeze([
  {
    title: "Move",
    items: [
      ["Esc", "Close or go back"],
    ],
  },
  {
    title: "Write",
    items: [
      ["Mod / Enter", "Send"],
    ],
  },
  {
    title: "Go",
    items: [
      ["?", "Show or hide this list"],
    ],
  },
]);
/** The keys to draw for one combo (`Mod` becomes ⌘ or Ctrl). */
export function shortcutKeys(combo, mod = "Ctrl") {
  if (combo === "/" || combo === "1 – 9") return [combo];
  return combo.split(" / ").map((k) => (k === "Mod" ? mod : k));
}
