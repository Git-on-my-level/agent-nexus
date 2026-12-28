import { expect, it } from "vitest";
import {
  SHORTCUT_GROUPS,
  inboxShortcut,
  shortcutKeys,
} from "$lib/inboxThreadShortcuts.js";

const thread = { hasThread: true, optionCount: 2, decisionVisible: true };
const press = (key, ctx = thread, event = {}) =>
  inboxShortcut({ key, ...event }, ctx);

it("maps every Desk triage key", () => {
  expect(press("j")).toEqual({ action: "move", index: 1 });
  expect(press("ArrowDown")).toEqual({ action: "move", index: 1 });
  expect(press("k")).toEqual({ action: "move", index: -1 });
  expect(press("ArrowUp")).toEqual({ action: "move", index: -1 });
  expect(press("/")).toEqual({ action: "search" });
  expect(press("?")).toEqual({ action: "shortcuts" });
  expect(press("e")).toEqual({ action: "resolve" });
  expect(press("s")).toEqual({ action: "snooze" });
  expect(press("r")).toEqual({ action: "reply" });
});

it("picks only an option that exists and is on screen", () => {
  expect(press("2")).toEqual({ action: "pick", index: 1 });
  expect(press("3")).toBeNull();
  expect(press("1", { ...thread, decisionVisible: false })).toEqual({
    action: "jump-decision",
  });
});

it("stays out of the way of typing, browser shortcuts and open menus", () => {
  for (const tagName of ["INPUT", "TEXTAREA", "SELECT"])
    expect(press("e", thread, { target: { tagName } })).toBeNull();
  expect(press("e", thread, { target: { isContentEditable: true } })).toBeNull();
  for (const mod of ["metaKey", "ctrlKey", "altKey"])
    expect(press("r", thread, { [mod]: true })).toBeNull();
  expect(press("j", { ...thread, overlayOpen: true })).toBeNull();
  expect(press("Escape", { overlayOpen: true })).toEqual({ action: "escape" });
  expect(press("e", {})).toBeNull();
});

it("lists only what the Desk can do", () => {
  const combos = SHORTCUT_GROUPS.flatMap((group) =>
    group.items.map(([combo]) => combo),
  );
  expect(combos).toEqual(
    ["J / K", "/", "Esc", "1 – 9", "E", "S", "R", "Mod / Enter", "?"],
  );
  expect(press("c")).toBeNull();
  expect(press("w")).toBeNull();
  expect(shortcutKeys("Mod / Enter", "⌘")).toEqual(["⌘", "Enter"]);
});
